# Maintenance & Administrator's Guide

Centralized RBAC & Identity Management Server — FIU KFSCIS Capstone 2 (Information Technology), Summer 2026

Audience: an administrator operating an already-running instance of this stack — not a first-time installer (see `Installation_Guide.md` for that) and not an end user (see `User_Manual.md` for that).

This document satisfies KPR8 (Students developed a maintenance document) and covers the four operational tasks an administrator of this system is most likely to need: rotating the signing key, backing up and restoring the database, applying a schema change, and troubleshooting a live instance.

## 1. Key rotation

The auth server signs every access token with an RS256 private key mounted read-only at `/etc/identity/keys/private.pem` (host path: `security-tools/secure-storage/`, provisioned by `security-tools/generate_keys.py`).

**Why you'd rotate a key:** the private key is suspected compromised, or as routine hygiene before a new term/demo cycle.

**Procedure:**

1. Stop the stack: `docker compose down` (from `Code/src/`).
2. Regenerate the key pair: `python3 security-tools/generate_keys.py --force`. The `--force` flag is required for an actual rotation — by design, the script refuses to overwrite an existing key pair without it (a safeguard against accidentally invalidating every session), so running it without `--force` when keys already exist just prints `[SKIP]` and does nothing.
3. Restart the stack: `docker compose up --build`.
4. **Consequence:** every token issued under the old key becomes unverifiable immediately — this is the intended effect of rotation, since `auth-server` only holds one private key at a time and `/v1/validate` checks signatures against the current key only. All existing sessions are invalidated; every user must log in again via `/v1/login`.
5. There is no key-versioning or grace-period mechanism in this build — rotation is a hard cutover, not a rolling one. This is a named limitation (see Documents/Project_Documentation.docx §8), consistent with the project's disclosed trade-off of no token revocation before natural expiry.

If no key is provisioned at all, `auth-server` generates an ephemeral key pair in memory at container boot — every restart is implicitly a "rotation" in that mode, which is appropriate for a one-off demo but not for anything you want session continuity across restarts for.

## 2. Backup and restore (PostgreSQL)

The RBAC schema and seed data live in the `postgres_rbac_data` named Docker volume, mounted into the `db` container at `/var/lib/postgresql/data`.

**Backup (while the stack is running):**

```
docker compose exec db pg_dump -U rbac_admin identity_db > backup_$(date +%Y%m%d).sql
```

**Restore onto a fresh stack:**

```
docker compose down -v          # WARNING: -v deletes the existing volume
docker compose up -d db         # start only the db container
# wait for the healthcheck to pass, then:
cat backup_YYYYMMDD.sql | docker compose exec -T db psql -U rbac_admin identity_db
docker compose up -d            # bring up auth-server and mock-downstream
```

**Note on the packaged dump:** `Code/database/rbac_identity_db_dump.zip` (password-protected, see `Code/database/README_DATABASE.txt`) was assembled directly from the two migration files, not via `pg_dump` against a live instance, since no live database was running at packaging time. If you need a literal `pg_dump` artifact, run the backup command above against a booted stack.

**Volume-level backup (alternative, whole-volume snapshot):**

```
docker run --rm -v rbac-server_postgres_rbac_data:/data -v $(pwd):/backup alpine \
  tar czf /backup/postgres_rbac_data_$(date +%Y%m%d).tar.gz -C /data .
```

(Adjust the volume name to whatever `docker volume ls` shows — Compose prefixes it with the project/folder name.)

## 3. Applying a schema change

Schema changes are versioned, numbered SQL files in `Code/src/database/migrations/`, applied automatically and in order by Postgres's `docker-entrypoint-initdb.d` mechanism **on first container boot only** — they do not re-run against an existing volume.

To add a new migration to an already-running system:

1. Add a new file following the existing numbering convention (e.g. `003_add_token_refresh_table.sql` after `001_init_rbac_schema.sql` and `002_seed_demo_user.sql`).
2. Since `docker-entrypoint-initdb.d` only runs against an empty data directory, apply it manually against the running database: `docker compose exec -T db psql -U rbac_admin identity_db < database/migrations/003_add_token_refresh_table.sql`.
3. For a fresh environment (new teammate, new demo machine), the new file will run automatically along with 001 and 002 on that machine's first boot — no manual step needed there.
4. There is currently no migration-tracking table (e.g. a `schema_migrations` table) — the project relies on the ordered filenames and manual discipline, not an automated migration runner like `golang-migrate`. This is a reasonable scope decision for a two-container academic project but is a real limitation if the schema needs to evolve after multiple people are already running instances.

## 4. Troubleshooting a live instance

| Symptom | Likely cause | Fix |
|---|---|---|
| `docker compose ps` shows `auth-server` restarting in a loop | Can't reach `db`, or `db` unhealthy | `docker compose logs db` — most commonly a stale/corrupt volume; as a last resort `docker compose down -v` and re-seed (destroys data). |
| Tokens issued before a restart are suddenly all invalid | No persistent key was provisioned (`security-tools/generate_keys.py` was never run), so `auth-server` generated a fresh ephemeral key at boot | Run `generate_keys.py` once and restart if you need tokens to survive restarts. |
| `/v1/validate` returns 401 for a token that was working a moment ago | Token TTL (`TOKEN_TTL_SECONDS`, default 3600s) expired | Expected behavior — log in again. If unexpectedly short-lived, check `.env`. |
| `/resource` always returns 403 even for the admin account | `REQUIRED_PERMISSION` in `.env` doesn't match any permission actually bound to the admin's role in the database | Check `role_permission_bindings` for the role tied to the account via `user_role_bindings`; confirm `identity:write` (or whatever `REQUIRED_PERMISSION` is set to) is present. |
| Database contents look wrong / seed data missing | Container was started with an already-populated volume from a previous version, so migrations 001/002 never ran | `docker compose down -v` (destroys the volume) then `docker compose up --build` to force a clean re-seed — only do this if you don't need the existing data. |
| Need to confirm the network isolation guarantee still holds | Config drift | From inside `mock-downstream`'s container, confirm `db` is unreachable: `docker compose exec mock-downstream sh -c "nc -zv db 5432"` should fail to connect, since `mock-downstream` is only on `auth-net`, not `db-net`. |

## 5. Routine health check

```
curl http://localhost:8080/healthz
```

Expect `{"status":"ok"}`. Absence of this response with all three containers reported "Up" by `docker compose ps` most often means the `db` healthcheck hasn't passed yet (cold boot measured at 9.4s in testing — see Documents/Project_Documentation.docx §6) — wait a few seconds and retry before assuming a real fault.
