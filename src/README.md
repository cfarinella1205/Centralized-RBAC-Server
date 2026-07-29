# Centralized RBAC and Identity Management Server

This repository contains the multi-container decoupled monorepo architecture for our production-grade Centralized Role-Based Access Control (RBAC) and Identity Management engine. This system enforces cryptographic security (RS256 tokens), strict network isolation, and database-level data partitioning.

## 🚨 Critical Peer Review Rules (Zero-Tolerance Policy)

To satisfy security compliance audits and prevent secrets leakage, the following rule is absolute:

> **HARDCODING ANY NETWORK PORT, DATABASE CREDENTIAL, OR CRYPTOGRAPHIC SECRET WITHIN APPLICATION CODE VIOLATES THE ARCHITECTURE RULES AND WILL RESULT IN AN AUTOMATIC PEER REVIEW FAILURE.**

*   All endpoints, ports, drivers, and keys must be ingested at runtime via environment variables mapped through the global `.env` file.
*   No keys or local environments should ever be staged. Validate your changes against `.gitignore` before submitting a Pull Request.

---

## ▶️ Running Locally

1. Copy the env template and fill in real values:
   ```
   cp .env.example .env
   ```
2. Bring up the stack:
   ```
   docker compose up --build
   ```
   The auth server signs tokens with an RS256 key. If no key pair is present it
   generates an ephemeral one at startup so the stack always boots — no manual
   step required. To provision a **persistent** key (so issued tokens survive a
   container restart), run this once before starting, then bring the stack up:
   ```
   python3 security-tools/generate_keys.py
   ```
3. The Postgres migrations in `database/migrations/` run automatically on
   first boot via `docker-entrypoint-initdb.d`, including two demo seed users:
   * `admin` / `ChangeMe123!` — role `cluster_security_admin`, has `identity:write`
   * `viewer` / `ViewOnly456!` — role `read_only_viewer`, has only `identity:read`

   (Demo credentials for local testing only — do not reuse these in any real deployment.)

4. For a live demo without typing curl commands, open `showcase/demo.html`
   directly in a browser (no server needed — it's a plain static file with
   CORS-enabled requests to the two running services). Log in as `admin` to
   show a granted request, then as `viewer` to show a real 403 denial —
   this proves the RBAC is actually enforcing something, not just that
   login works. Watch `docker compose logs -f auth-server mock-downstream`
   alongside it to show the `[AUDIT]` lines for each decision live.

## 🔑 API

**`POST /v1/login`** (auth-server, default port 8080)
```
curl -X POST http://localhost:8080/v1/login \
  -d '{"username":"admin","password":"ChangeMe123!"}'
```
Returns a signed RS256 JWT containing the user's roles and permissions, pulled
live from the `users` / `user_role_bindings` / `role_permission_bindings` tables.

**`GET /v1/validate`** (auth-server)
```
curl http://localhost:8080/v1/validate -H "Authorization: Bearer <token>"
```
Verifies the token's signature and expiry against the RS256 public key and
echoes back the claims as JSON.

**`GET /resource`** (mock-downstream, default port 8081)
```
curl http://localhost:8081/resource -H "Authorization: Bearer <token>"
```
Forwards the caller's bearer token to the auth-server's `/v1/validate`
endpoint, then checks the returned permissions against `REQUIRED_PERMISSION`
before granting or denying access (403 if the token is valid but lacks the
permission, 401 if the token is missing/invalid/expired).

## 🗄️ Schema

`target_roles` and `system_permissions` are linked by `role_permission_bindings`.
`users` are linked to `target_roles` by `user_role_bindings` — this table is
what makes the RBAC lookup possible: given a logged-in user, the auth server
joins through it to determine which roles (and therefore which permissions)
that user actually has.
