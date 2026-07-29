# User Manual
Centralized RBAC & Identity Management Server — FIU KFSCIS Capstone 2 (Information Technology), Summer 2026

This manual is for someone *using* the running demo — not building or
deploying it. For setup, see **Installation_Guide.md**.

## What this system does

It centralizes two questions behind one trusted service instead of letting
every application answer them independently:

1. **Authentication** — who are you? (verified by password)
2. **Authorization** — what are you allowed to do? (resolved from your
   roles, via the database, and carried inside a signed token)

A downstream "protected resource" (`mock-downstream`) never makes its own
access decision — it always asks the central `auth-server` to validate the
caller's token and only grants access if the token carries the required
permission.

## Starting a session

1. Make sure the stack is running (see Installation_Guide.md, step 5).
2. Open `Code/src/showcase/demo.html` in any modern browser.

## Logging in

The demo ships two pre-seeded accounts for local testing:

| Username | Password | Role | Can do |
|---|---|---|---|
| `admin` | `ChangeMe123!` | `cluster_security_admin` | Has `identity:write` — the protected resource grants access |
| `viewer` | `ViewOnly456!` | `read_only_viewer` | Has only `identity:read` — the protected resource **denies** access with a 403 |

These are demo/seed credentials only — see the Installation Guide and the
Project Documentation for why they're safe to ship (not real users, no
real personal data, not reused anywhere real).

1. Enter a username and password in the demo page and submit.
2. On success, the page shows the signed token was issued and stores it
   for the next step (it is not persisted anywhere outside the page).

## Requesting the protected resource

1. With a token from step above, click the "Access Resource" (or
   equivalent) action in the demo page.
2. The page calls `mock-downstream`, which forwards your token to
   `auth-server` for validation, then checks whether your permissions
   include the one the resource requires (`identity:write`).

Expected outcomes:
- **Logged in as `admin`** → `200 GRANTED` — has `identity:write`.
- **Logged in as `viewer`** → `403 DENIED` — valid login, wrong
  permission. This is the core proof point: the same request, decided by
  role, not by whether login succeeded.
- **No token / a tampered or expired token** → `401` — signature or
  expiry check fails before permissions are even considered.

## Watching the audit trail

Every login and every validation decision is logged server-side with an
`[AUDIT]` prefix. To watch it live while using the demo:

```
docker compose logs -f auth-server mock-downstream
```

## Resetting between demo runs

Log out (or simply discard the token / reload `demo.html`) to clear the
current session before logging in as a different user. No server-side
reset is needed — tokens are stateless and simply expire after
`TOKEN_TTL_SECONDS` (default 3600s / 1 hour).

## Limitations (by design, not oversight)

As documented in the team's Project Documentation and showcase materials:
- No token revocation before natural expiry (up to a 1-hour staleness
  window if a permission is revoked mid-session).
- No TLS in the local/demo configuration.
- No rate limiting.
- Two hardcoded roles/permissions — no admin console yet for managing
  roles or permissions beyond what's seeded in the migrations.
