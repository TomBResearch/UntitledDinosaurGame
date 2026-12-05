// Package pgpersist is the world server's Postgres store (persist.Store), using pgx. The world logs
// in as the udg_world role, which can only read and write what's used here (server/migrations, ADR
// 0017).
package pgpersist

import (
	"context"
	"maps"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/persist"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
)

// Store implements persist.Store.
type Store struct {
	pool *pgxpool.Pool
}

// New wraps a pool. The API applies the migrations; the world never does.
func New(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

var _ persist.Store = (*Store)(nil)

// WorldExists reports whether the worlds table has this id. A world checks it when it starts.
func (s *Store) WorldExists(ctx context.Context, world int) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM worlds WHERE id = $1)", world).Scan(&ok)
	return ok, err
}

func (s *Store) Claim(ctx context.Context, c persist.Claim) (persist.Character, error) {
	var out persist.Character
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// Locking every row of the account (in id order, so two claims can't deadlock) makes claims
		// for one account take turns: only one can find no lease and take one. The API's renames and
		// deletes lock the character's row too.
		rows, err := tx.Query(ctx, `SELECT id::text, deleted_at IS NOT NULL, coalesce(region, ''), pos_x, pos_y, pos_z, hp,
				items, bank, coalesce(stance, ''), auto_retaliate,
				coalesce(hunt_creature, ''), coalesce(hunt_kills_left, 0), hunt_points, coalesce(hunt_streak, 0),
				online_world_id IS NOT NULL AND lease_until > $2
			FROM characters WHERE account_id = $1 ORDER BY id FOR UPDATE`, c.AccountID, c.Now)
		if err != nil {
			return err
		}
		found, online := false, false
		for rows.Next() {
			var (
				id, region      string
				stance          string
				retaliate       *bool
				deleted, leased bool
				x, y, z, hp     *int32
				items, bank     []byte
				hunt            persist.Hunting
				huntPoints      *int32
			)
			if err := rows.Scan(&id, &deleted, &region, &x, &y, &z, &hp, &items, &bank, &stance, &retaliate,
				&hunt.Creature, &hunt.KillsLeft, &huntPoints, &hunt.Streak, &leased); err != nil {
				rows.Close()
				return err
			}
			online = online || leased
			if id == c.CharacterID && !deleted {
				found = true
				out = persist.Character{ID: id, AccountID: c.AccountID, Region: region, HP: persist.HPFull, Items: items, Bank: bank, Stance: stance,
					AutoRetaliate: retaliate}
				if x != nil && y != nil && z != nil {
					out.Pos = &proto.Pos{X: *x, Y: *y, Z: *z}
				}
				if hp != nil {
					out.HP = *hp
				}
				if huntPoints != nil { // saved at least once since the Hunting migration
					hunt.Points = *huntPoints
					out.Hunting = &hunt
				}
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		switch {
		case !found:
			return persist.ErrNotFound
		case online:
			return persist.ErrOnline
		}
		if out.XP, err = loadXP(ctx, tx, c.CharacterID); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "UPDATE characters SET online_world_id = $2, lease_until = $3, lease_id = $4 WHERE id = $1",
			c.CharacterID, c.World, c.Until, c.Lease)
		return err
	})
	if err != nil {
		return persist.Character{}, err
	}
	return out, nil
}

// loadXP reads a character's XP by skill id (nil if it has none).
func loadXP(ctx context.Context, tx pgx.Tx, characterID string) (map[string]int64, error) {
	rows, err := tx.Query(ctx, "SELECT skill, xp FROM character_skills WHERE character_id = $1", characterID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var xp map[string]int64
	for rows.Next() {
		var skill string
		var v int64
		if err := rows.Scan(&skill, &v); err != nil {
			return nil, err
		}
		if xp == nil {
			xp = map[string]int64{}
		}
		xp[skill] = v
	}
	return xp, rows.Err()
}

// hp is HP for the database: null for full.
func hp(v int32) *int32 {
	if v == persist.HPFull {
		return nil
	}
	return &v
}

// jsonb is saved JSON for a jsonb parameter: nil stays SQL null.
func jsonb(b []byte) *string {
	if b == nil {
		return nil
	}
	v := string(b)
	return &v
}

func (s *Store) Write(ctx context.Context, world int, saves []persist.Save, now, until time.Time) ([]string, error) {
	var lost []string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		lost = lost[:0]
		b := &pgx.Batch{}
		xpQueued := make([]bool, len(saves))
		for i, sv := range saves {
			// XP first: the character update below may release the lease this checks. A save for a
			// lease the world doesn't hold writes no XP either.
			if sv.XP != nil && !sv.LeaseOnly {
				skills, xp := xpColumns(sv.XP)
				b.Queue(`INSERT INTO character_skills (character_id, skill, xp)
					SELECT c.id, s.skill, s.xp FROM characters c, unnest($4::text[], $5::bigint[]) AS s (skill, xp)
					WHERE c.id = $1 AND c.lease_id = $2 AND c.online_world_id = $3
					ON CONFLICT (character_id, skill) DO UPDATE SET xp = excluded.xp`,
					sv.CharacterID, sv.Lease, world, skills, xp)
				xpQueued[i] = true
			}
			var leaseUntil *time.Time
			if !sv.Release {
				leaseUntil = &until
			}
			if sv.LeaseOnly {
				b.Queue(`UPDATE characters SET
						online_world_id = CASE WHEN $4 THEN NULL ELSE online_world_id END,
						lease_id = CASE WHEN $4 THEN NULL ELSE lease_id END,
						lease_until = $5
					WHERE id = $1 AND lease_id = $2 AND online_world_id = $3`,
					sv.CharacterID, sv.Lease, world, sv.Release, leaseUntil)
				continue
			}
			hasHunt, hunt := sv.Hunting != nil, persist.Hunting{}
			if hasHunt {
				hunt = *sv.Hunting
				if hunt.Creature == "" || hunt.KillsLeft <= 0 {
					hunt.Creature, hunt.KillsLeft = "", 0 // no task: both null
				}
			}
			b.Queue(`UPDATE characters SET
					region = $6, pos_x = $7, pos_y = $8, pos_z = $9, hp = $10, last_played_at = $11,
					items = coalesce($12::jsonb, items),
					bank = coalesce($13::jsonb, bank),
					stance = coalesce(nullif($14, ''), stance),
					auto_retaliate = $15,
					hunt_creature = CASE WHEN $16 THEN nullif($17, '') ELSE hunt_creature END,
					hunt_kills_left = CASE WHEN $16 THEN nullif($18, 0) ELSE hunt_kills_left END,
					hunt_points = CASE WHEN $16 THEN $19 ELSE hunt_points END,
					hunt_streak = CASE WHEN $16 THEN $20 ELSE hunt_streak END,
					online_world_id = CASE WHEN $4 THEN NULL ELSE online_world_id END,
					lease_id = CASE WHEN $4 THEN NULL ELSE lease_id END,
					lease_until = $5
				WHERE id = $1 AND lease_id = $2 AND online_world_id = $3`,
				sv.CharacterID, sv.Lease, world, sv.Release, leaseUntil,
				sv.Region, sv.Pos.X, sv.Pos.Y, sv.Pos.Z, hp(sv.HP), now, jsonb(sv.Items), jsonb(sv.Bank), sv.Stance, sv.AutoRetaliate,
				hasHunt, hunt.Creature, hunt.KillsLeft, hunt.Points, hunt.Streak)
		}
		res := tx.SendBatch(ctx, b)
		for i, sv := range saves {
			if xpQueued[i] {
				if _, err := res.Exec(); err != nil {
					_ = res.Close()
					return err
				}
			}
			tag, err := res.Exec()
			if err != nil {
				_ = res.Close()
				return err
			}
			if tag.RowsAffected() == 0 {
				lost = append(lost, sv.CharacterID)
			}
		}
		return res.Close()
	})
	if err != nil {
		return nil, err
	}
	return lost, nil
}

// xpColumns splits XP by skill into two parallel arrays, sorted by skill so writes lock rows in a
// steady order.
func xpColumns(xp map[string]int64) ([]string, []int64) {
	skills := slices.Sorted(maps.Keys(xp))
	values := make([]int64, len(skills))
	for i, s := range skills {
		values[i] = xp[s]
	}
	return skills, values
}

func (s *Store) Renew(ctx context.Context, world int, leases []string, until time.Time) ([]string, error) {
	rows, err := s.pool.Query(ctx, `UPDATE characters SET lease_until = $3
		WHERE online_world_id = $1 AND lease_id = ANY($2::uuid[]) RETURNING lease_id::text`, world, leases, until)
	if err != nil {
		return nil, err
	}
	kept, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	have := make(map[string]bool, len(kept))
	for _, l := range kept {
		have[l] = true
	}
	var lost []string
	for _, l := range leases {
		if !have[l] {
			lost = append(lost, l)
		}
	}
	return lost, nil
}

func (s *Store) RecordRareDrops(ctx context.Context, world int, drops []persist.RareDrop) error {
	if len(drops) == 0 {
		return nil
	}
	n := len(drops)
	chars, items, creatures, regions := make([]string, n), make([]string, n), make([]string, n), make([]string, n)
	qty, at := make([]int32, n), make([]time.Time, n)
	for i, d := range drops {
		chars[i], items[i], creatures[i], regions[i], qty[i], at[i] = d.CharacterID, d.Item, d.Creature, d.Region, d.Qty, d.At
	}
	// One statement for the batch, skipping characters deleted since (the row would break the foreign
	// key, and fail every retry with it).
	_, err := s.pool.Exec(ctx, `INSERT INTO rare_drops (character_id, item, qty, creature, world_id, region, dropped_at)
		SELECT d.character_id, d.item, d.qty, d.creature, $1, d.region, d.dropped_at
		FROM unnest($2::uuid[], $3::text[], $4::int[], $5::text[], $6::text[], $7::timestamptz[])
			WITH ORDINALITY AS d (character_id, item, qty, creature, region, dropped_at, n)
		WHERE EXISTS (SELECT 1 FROM characters c WHERE c.id = d.character_id)
		ORDER BY d.n`,
		world, chars, items, qty, creatures, regions, at)
	return err
}

func (s *Store) ReleaseWorld(ctx context.Context, world int) (int, error) {
	tag, err := s.pool.Exec(ctx, `UPDATE characters SET online_world_id = NULL, lease_until = NULL, lease_id = NULL
		WHERE online_world_id = $1`, world)
	if err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
}
