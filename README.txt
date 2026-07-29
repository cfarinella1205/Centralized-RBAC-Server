================================================================================
Centralized RBAC & Identity Management Server -- Code/
FIU KFSCIS Capstone 2, Information Technology track, Summer 2026
Team: Carson Farinella, Pablo Murillo, Guilherme Fulco, Noor Almasarweh, Danni Benitez
Instructor: Prof. Masoud Sadjadi
================================================================================

START HERE. This file is written so a stranger can build and run the project
without asking the team anything.

--------------------------------------------------------------------------------
WHAT THIS IS
--------------------------------------------------------------------------------
A three-container system that centralizes authentication and role-based
authorization behind one service, instead of every downstream service
re-implementing its own access checks:

  - auth-server (Go)       Verifies credentials, issues RS256-signed JWTs,
                            validates tokens, returns roles/permissions.
  - mock-downstream (Go)   A stand-in "protected resource" service that
                            delegates every access decision to auth-server.
  - db (PostgreSQL 15)     Normalized RBAC schema: users, target_roles,
                            system_permissions, user_role_bindings,
                            role_permission_bindings.

Full architecture, design rationale, and requirements are in
Documents/Project_Documentation.docx (Chapters 3-4). This README only
covers building and running the code.

--------------------------------------------------------------------------------
FOLDER CONTENTS
--------------------------------------------------------------------------------
src/            Complete source: auth-server/, mock-downstream/, database/
                migrations, docker-compose.yml, showcase/demo.html,
                security-tools/generate_keys.py, .env.example.
deployable/     Notes on the runnable build (this project deploys via
                Docker Compose -- see deployable/DEPLOY_NOTES.txt).
Installation_Guide.md   Step-by-step, clean-machine to running system.
User_Manual.md          How an end user (not a developer) operates the demo.
database/       Sanitized schema + seed dump, password-protected per
                submission requirements. See database/README_DATABASE.txt.

--------------------------------------------------------------------------------
PREREQUISITES
--------------------------------------------------------------------------------
  - Docker Engine + Docker Compose v2  (docker compose version >= 2.x)
  - No local Go, Postgres, or Python install required to RUN the stack --
    everything builds inside containers.
  - Python 3 + OpenSSL on PATH only if you choose to provision a
    persistent signing key (optional, see below).

--------------------------------------------------------------------------------
QUICK START (exact commands, in order)
--------------------------------------------------------------------------------
1. cd src/
2. cp .env.example .env
   (.env.example ships with working non-production placeholder values --
   no secrets to fill in for a local/demo run. Do not commit .env.)
3. (Optional but recommended) Provision a persistent RS256 signing key so
   issued tokens survive a container restart:
       python3 security-tools/generate_keys.py
   If skipped, auth-server generates an ephemeral in-memory key at boot
   so the stack still starts -- tokens just won't survive a restart.
4. docker compose up --build
5. Wait for the healthcheck to pass (a few seconds -- db has a
   pg_isready healthcheck that auth-server waits on).
6. Open src/showcase/demo.html directly in a browser (no server needed;
   it's a static file that makes CORS-enabled requests to the two
   running containers).

DEFAULT TEST ACCOUNTS (demo/local only -- see database/README_DATABASE.txt):
   admin  / ChangeMe123!   -> role cluster_security_admin (identity:write)
   viewer / ViewOnly456!   -> role read_only_viewer      (identity:read)

--------------------------------------------------------------------------------
VERIFYING IT WORKS
--------------------------------------------------------------------------------
   curl -X POST http://localhost:8080/v1/login -d '{"username":"admin","password":"ChangeMe123!"}'
   -> returns a signed JWT

   curl http://localhost:8081/resource -H "Authorization: Bearer <token>"
   -> 200 GRANTED for admin, 403 DENIED for viewer (wrong permission),
      401 for a missing/invalid/expired token

--------------------------------------------------------------------------------
SOURCE HYGIENE / SECURITY NOTES
--------------------------------------------------------------------------------
  - No secrets, API keys, or production credentials are committed anywhere
    in this tree. .env is git-ignored; only .env.example (placeholder
    values) ships in source control and in this ZIP.
  - Signing keys (*.pem) are never committed (see src/.gitignore) and are
    generated locally or ephemerally at boot.
  - Demo database accounts (admin/viewer above) are seed data for local
    testing and showcase only -- not real users, no real PII. Do not
    reuse these credentials in any real deployment.
  - Third-party components and their licenses: see
    Documents/Project_Documentation.docx, Chapter 8 (Ethics, Legal &
    Professional Practice) and the References chapter for the full list
    (Go modules: golang-jwt/jwt, lib/pq, golang.org/x/crypto/bcrypt;
    PostgreSQL 15; Docker/Docker Compose).

