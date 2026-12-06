# Backups

The live database (characters, skills, items, banks, quests) is backed up by **`tools/backup.sh`**, which the owner runs by hand on the Mac. Nothing is scheduled and there's no cloud account: that's P3 in [open-questions.md](../open-questions.md), deferred until there are real users (the owner's decision, 2026-12-06).

Accounts, passwords, Premium and bans aren't in this database. They belong to the account platform ([accounts.md](../architecture/accounts.md)), which has its own backups.

## Making a backup

```bash
tools/backup.sh
```

1. It connects to `project-server` over SSH, as [`tools/deploy.sh`](../../tools/deploy.sh) does, and runs `pg_dump` (custom format) inside the `udg` stack's Postgres container. The dump streams straight back over SSH into `~/Backups/udg/udg-YYYYMMDDTHHMMSSZ.dump`, named with the UTC date and time. Nothing is written on the server.
2. It checks the dump before keeping it. The dump must not be empty, its table of contents must list the game's tables, and every data block must read back to the end, so a dump that was cut off is caught. A dump that fails any of these is deleted, and the script stops with an error.
3. It prints the dump's size and path.
4. It deletes dumps in that folder whose date is more than 30 days old. It only ever deletes files named exactly `udg-<date>T<time>Z.dump`. Anything else in the folder is left alone.

A run takes a couple of seconds. The first dump (2026-12-06) was 26 KB.

**It's read-only towards production.**
- `pg_dump` reads one consistent snapshot. It takes only the `ACCESS SHARE` locks every reader takes, and those never block the game's reads or saves.
- It gives up after 10 s rather than wait behind a migration (`--lock-wait-timeout`).
- Nothing on the server is changed or restarted.
- No password or `.env` value is read or printed, because `pg_dump` connects over the container's local socket.

**Options:**

| Setting | What |
|---|---|
| `UDG_BACKUP_DIR=/path` | Another folder (default `~/Backups/udg`). The script makes it, readable by you only. |
| `UDG_HOST=other` | Another SSH host (default `project-server`). It's not `HOST`, because zsh sets `HOST` to the Mac's own name. |

It needs `ssh` access to the server and Docker on the Mac. Docker runs Postgres 17's `pg_restore` for the check, so no Postgres needs installing.

The dumps hold players' character data, so keep the folder private, and don't copy it anywhere shared. Accounts deleted on the platform stay in older dumps until those are 30 days old and deleted.

## Checking a backup restores

```bash
tools/backup.sh --check                                   # the newest dump in the folder
tools/backup.sh --check ~/Backups/udg/udg-20261206T165232Z.dump   # a particular one
```

It restores the dump into a throwaway local Postgres 17 container (no network and no ports), in one transaction that stops at the first error. Then it prints counts and removes the container:

```text
latest migration: 10
characters: 1
characters not deleted: 1
accounts with characters: 1
skill rows: 14
characters with items saved: 1
item stacks (inventory and equipment): 15
item stacks (banks): 7
quest rows: 1
quests completed: 1
rare drops: 0
Restored cleanly. The throwaway Postgres is removed now.
```

That's the first live dump, from 2026-12-06. Run `--check` now and then, and always before restoring.

**Tests:** `tools/test-backup.sh` runs the whole script against a local Postgres 17 that has every migration and some rows, with a stand-in `ssh`. It checks:
- the dump, the printed path, and that only the script's own dumps over 30 days old are deleted;
- the counts `--check` prints;
- that an empty dump, a cut-off dump and a failing `pg_dump` are all refused and leave no file.

It's part of the slow lane (`tools/slow-tests.sh`), because it needs Docker.

## Restoring the live database (emergency)

Only do this when the live data is lost or badly wrong, for example after a bad migration or a bug that corrupted saves. Everything since the dump is lost: progress, new characters and renames. Players keep their accounts, because those are on the platform.

The steps keep the current database, renamed, until you're sure, so every step up to the last can be undone. Run them from the repository on the Mac. `<dump>` is the file to restore, for example `~/Backups/udg/udg-20261206T165232Z.dump`.

1. **Save what's there now**, if the database still answers. Even broken data may be needed later.

   ```bash
   tools/backup.sh
   ```

   It's dated now, so the restore below must name `<dump>` explicitly. The newest file is now this one.

2. **Check the dump you'll restore:**

   ```bash
   tools/backup.sh --check <dump>
   ```

   The counts should look right. Its `latest migration` must not be newer than the API that's deployed; it can be older, and the API brings it up to date in step 7.

3. **Stop the worlds, then the API.** Caddy stays up, so the site and wiki still load, and the world list shows the worlds offline.

   ```bash
   ssh project-server 'cd /opt/udg && docker compose stop world-1 world-2 && docker compose stop api'
   ```

   Stopping a world with players on gives them the 60 s restart warning, then saves everyone ([world-server.md](../architecture/world-server.md#shutdown)). Its grace period is 100 s, so this can take a couple of minutes. Stop the worlds first, so their last saves get through.

4. **Check nothing is connected to the database.** This should print `0`:

   ```bash
   ssh project-server "cd /opt/udg && docker compose exec -T postgres psql -U udg -d postgres -Atc \"SELECT count(*) FROM pg_stat_activity WHERE datname = 'udg'\""
   ```

5. **Move the current database aside and make an empty one.** Use today's date in the name:

   ```bash
   ssh project-server "cd /opt/udg && docker compose exec -T postgres psql -U udg -d postgres -v ON_ERROR_STOP=1 -c 'ALTER DATABASE udg RENAME TO udg_before_restore_20261206' -c 'CREATE DATABASE udg OWNER udg'"
   ```

   The rename fails if anything is still connected (step 4).

6. **Restore the dump.** It streams from the Mac over SSH, in one transaction, so it either all goes in or nothing does:

   ```bash
   ssh project-server 'cd /opt/udg && docker compose exec -T postgres pg_restore -U udg -d udg --exit-on-error --single-transaction' < <dump>
   ```

   The worlds' role `udg_world` belongs to the whole Postgres server, not to the database, so it's still there, and the dump's grants to it restore as they were. If the restore fails, nothing went in: fix the cause and run this step again, or undo (below).

7. **Start the API, then the worlds,** and check them:

   ```bash
   ssh project-server 'cd /opt/udg && docker compose up -d api && sleep 5 && docker compose logs --tail 20 api'
   ssh project-server 'cd /opt/udg && docker compose up -d && docker compose ps'
   curl -s https://dinosaur.untitledgames.co.uk/api/worlds
   ```

   When the API starts, it applies any migrations newer than the dump and sets `udg_world`'s password from `.env`. `/api/worlds` should show both worlds `"online":true`. Then log in and play a character. Characters that were online when the dump was made still have a lease in it, and it runs out within 60 s, so wait a minute if one is refused with "already online".

8. **Accounts deleted since the dump come back,** with their characters, because the dump predates the deletion. Nobody can log in to them, but their data shouldn't be kept. List the ones deleted after the dump's time from the old database, then delete them again in the restored one:

   ```bash
   ssh project-server "cd /opt/udg && docker compose exec -T postgres psql -U udg -d udg_before_restore_20261206 -Atc \"SELECT account_id FROM deleted_accounts WHERE deleted_at > '2026-12-06 16:52:32+00'\""
   # for each id printed:
   ssh project-server "cd /opt/udg && docker compose exec -T postgres psql -U udg -d udg -v ON_ERROR_STOP=1 -c \"BEGIN\" -c \"INSERT INTO deleted_accounts VALUES ('<id>', now()) ON CONFLICT DO NOTHING\" -c \"DELETE FROM characters WHERE account_id = '<id>'\" -c \"COMMIT\""
   ```

   If the old database is gone or unreadable, skip this step. The dumps holding those characters age out within 30 days.

9. **Drop the old database** once you're sure, a day or two later:

   ```bash
   ssh project-server "cd /opt/udg && docker compose exec -T postgres psql -U udg -d postgres -c 'DROP DATABASE udg_before_restore_20261206'"
   ```

**To undo** after step 5 or 6, put the old database back:
1. Stop the worlds and the API as in step 3.
2. Run `DROP DATABASE udg` and `ALTER DATABASE udg_before_restore_20261206 RENAME TO udg` (with `psql -d postgres`, as in step 5).
3. Start everything as in step 7.

**If the whole Postgres volume is lost** (`udg_pgdata`), the steps change:
1. `docker compose up -d postgres` makes a new, empty `udg` database.
2. Don't start the API yet: it would make an empty schema.
3. Make the worlds' role first: `ssh project-server "cd /opt/udg && docker compose exec -T postgres psql -U udg -d udg -c 'CREATE ROLE udg_world NOLOGIN'"`.
4. Carry on from step 6. Skip step 8, because there's no old database to read.
