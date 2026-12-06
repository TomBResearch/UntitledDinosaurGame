// Package pgstaff is the staff Store in Postgres (migration 0011): account_mutes and the
// staff_actions audit. The world uses it as the udg_world role, which may read and write mutes and
// only add audit rows (ADR 0017).
package pgstaff

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/staff"
)

// Store implements staff.Store.
type Store struct {
	pool *pgxpool.Pool
}

// New wraps a pool.
func New(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

var _ staff.Store = (*Store)(nil)

// Mute is the account's mute at now (none if it has ended).
func (s *Store) Mute(ctx context.Context, account string, now time.Time) (staff.MuteState, error) {
	var ends *time.Time
	err := s.pool.QueryRow(ctx, `SELECT ends_at FROM account_mutes WHERE account_id = $1`, account).Scan(&ends)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return staff.MuteState{}, nil
	case err != nil:
		return staff.MuteState{}, err
	case ends == nil:
		return staff.MuteState{Permanent: true}, nil
	case !now.Before(*ends):
		return staff.MuteState{}, nil
	}
	return staff.MuteState{Ends: *ends}, nil
}

// Record adds the audit row and makes the mute change in one transaction.
func (s *Store) Record(ctx context.Context, e staff.Entry, change *staff.MuteChange) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if change != nil {
			var err error
			if change.Lift {
				_, err = tx.Exec(ctx, `DELETE FROM account_mutes WHERE account_id = $1`, change.Account)
			} else {
				_, err = tx.Exec(ctx, `INSERT INTO account_mutes (account_id, ends_at, muted_by, muted_at) VALUES ($1, $2, $3, $4)
					ON CONFLICT (account_id) DO UPDATE SET ends_at = $2, muted_by = $3, muted_at = $4`,
					change.Account, change.Ends, nullable(change.By), change.At)
			}
			if err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, `INSERT INTO staff_actions (at, world_id, actor_account, actor_name, actor_role, action,
				mute_length, target_account, target_name, target_role, result)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
			e.At, e.World, nullable(e.ActorAccount), e.ActorName, nullable(string(e.ActorRole)), e.Action.String(),
			nullable(e.MuteLength), nullable(e.TargetAccount), nullable(e.TargetName), nullable(string(e.TargetRole)), e.Result)
		return err
	})
}

func nullable(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
