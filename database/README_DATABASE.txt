================================================================================
database/ -- sanitized SQL dump
================================================================================

Contents:
  rbac_identity_db_dump.zip   Password-protected archive containing
                               rbac_identity_db_dump.sql -- full schema
                               (system_permissions, target_roles,
                               role_permission_bindings, users,
                               user_role_bindings) plus seed data.

Password: RBAC-Capstone-2026!

Sanitization: the only rows in this dump are two seed/demo accounts
(admin / viewer) created for local testing and the capstone showcase.
There is no real user data, no production data, and no real PII of any
kind -- see Documents/Project_Documentation.docx Chapter 8 (Ethics, Legal
& Professional Practice) for the team's stated data-handling position.

This should be schema- and
data-equivalent to a real pg_dump of a freshly-booted stack, but if the
rubric specifically wants literal pg_dump output, run:

    docker compose exec db pg_dump -U rbac_admin identity_db > rbac_identity_db_dump.sql

against the running stack and re-zip with a password before final
submission.
