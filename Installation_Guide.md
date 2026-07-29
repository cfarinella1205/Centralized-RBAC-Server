# Installation Guide
Centralized RBAC & Identity Management Server — FIU KFSCIS Capstone 2 (Information Technology), Summer 2026

Audience: someone who has never seen this project, starting from a clean machine.

## 1. Prerequisites

| Requirement | Notes |
|---|---|
| Docker Engine | Any recent version supporting Compose v2 |
| Docker Compose v2 | Bundled with Docker Desktop; on Linux, `docker compose version` should print v2.x |
| ~2 GB free disk | For the Postgres 15, Go builder, and Alpine images |
| A terminal | macOS/Linux shell, or Windows PowerShell / WSL2 |

No local installation of Go, Python, or PostgreSQL is required to *run* the
system — the Go services build inside multi-stage Docker images, and
Postgres runs as a container.

Python 3 with `openssl` on PATH is only needed for the **optional** step of
generating a persistent signing key (step 4 below).

## 2. Get the code

This ZIP already contains the source at `Code/src/`. If instead you are
working from the team's GitHub repository directly:

```
git clone https://github.com/cfarinella1205/Centralized-RBAC-Server.git
cd Centralized-RBAC-Server
```

The repository is public and reachable without authentication. It mirrors the
ZIP's layout minus the outer `Code/` wrapper: the source (`auth-server/`,
`mock-downstream/`, `database/migrations/`, `docker-compose.yml`,
`.env.example`, `.gitignore`, `README.md`, `security-tools/`, `showcase/`)
lives under **`src/`**, with the submission documents and the sanitized
database dump at the repository root.

**If you cloned the repo directly (the block above), use `cd src` instead of
`cd Code/src` at the start of step 3** — the clone has no outer `Code/`
folder; that prefix only applies when working from this ZIP.

## 3. Configure environment variables

```
cd Code/src        # use "cd src" if you cloned the GitHub repo directly — see note above
cp .env.example .env
```

`.env.example` ships with working non-production placeholder values (DB
name/user, a placeholder DB password string, service ports, token TTL).
For a local demo run, no edits are required. **Never commit the resulting
`.env` file** — it is already listed in `.gitignore`.

## 4. (Optional) Provision a persistent signing key

```
python3 security-tools/generate_keys.py
```

If you skip this, `auth-server` generates an ephemeral RSA key pair
in-memory at startup so the stack still boots — the only consequence is
that any tokens issued are invalidated if the `auth-server` container
restarts. For a one-off demo this optional step can be skipped entirely.

## 5. Build and start the stack

```
docker compose up --build
```

This starts three containers on two isolated Docker networks:
- `db` (Postgres 15) — reachable only by `auth-server`, not published to the host
- `auth-server` (Go, port 8080) — signs/validates RS256 JWTs
- `mock-downstream` (Go, port 8081) — a protected resource that delegates
  every authorization decision to `auth-server`

Database schema and two demo accounts are seeded automatically on first
boot via `docker-entrypoint-initdb.d` (the files in
`database/migrations/`) — no manual migration step is required.

## 6. Confirm it's running

```
curl http://localhost:8080/healthz
```
Expect `{"status":"ok"}`. If this fails, check `docker compose logs db
auth-server` for a database connection error (most commonly: the `db`
healthcheck hasn't passed yet — wait a few seconds and retry).

## 7. Open the demo

Open `Code/src/showcase/demo.html` directly in a browser (double-click the
file, or `open`/`start` it) — it needs no web server, it's a static page
making CORS-enabled requests to `localhost:8080` and `localhost:8081`.

See **User_Manual.md** for how to use the demo itself.

## Troubleshooting

| Symptom | Likely cause | Fix |
|---|---|---|
| `auth-server` exits immediately | Postgres not ready yet | It shouldn't happen — `depends_on: condition: service_healthy` waits for `db`. If it does, `docker compose logs db` and check the healthcheck. |
| Port 8080/8081 already in use | Another process bound to it | Change `AUTH_SERVER_PORT` / `MOCK_APP_PORT` in `.env`, then `docker compose up --build` again. The services repoint at each other automatically, but the showcase page does not — also update the "Auth server" and "Downstream" boxes at the top of `demo.html` to match. |
| `demo.html` shows 502 / "failed to reach auth server" | Ports were changed in `.env` but the demo page still points at the old ones | The two URL boxes at the top of the showcase page are plain text inputs — edit them to the new ports. They default to `localhost:8080` / `localhost:8081` because the page is a static file and cannot read `.env`. |
| CORS error in the browser console | Opened `demo.html` from a different origin/proxy | Open the file directly from disk (`file://`), not through another dev server — `auth-server` and `mock-downstream` already send `Access-Control-Allow-Origin: *`. |
| `docker compose` command not found | Older Docker install with the standalone `docker-compose` (v1) | Use `docker-compose up --build` (hyphenated) instead, or upgrade Docker. |