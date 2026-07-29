-- =============================================================================
-- Migration: 002_seed_demo_user.sql
-- Seeds a demo account for local testing / capstone showcase purposes.
--
-- username: admin
-- password: ChangeMe123!
--
-- This is a demo credential for a local dev/showcase environment only.
-- Do not reuse this seed data or hash in any real deployment.
-- =============================================================================

INSERT INTO users (username, password_hash) VALUES
    ('admin', '$2a$10$6F98fxua3LriWhLhHpcZLeY3QtReBK621Al8Yd2mborQP0Md39rdK')
    ON CONFLICT DO NOTHING;

INSERT INTO user_role_bindings (user_id, role_id)
    SELECT u.id, r.id FROM users u, target_roles r
    WHERE u.username = 'admin' AND r.name = 'cluster_security_admin'
    ON CONFLICT DO NOTHING;

-- Second demo account, deliberately lower-privileged. This exists so the
-- demo can show BOTH a successful access grant (admin) and a real access
-- DENIAL (viewer) -- proving the RBAC actually restricts something, not
-- just that login works.
-- username: viewer  password: ViewOnly456!
INSERT INTO users (username, password_hash) VALUES
    ('viewer', '$2a$10$fnJHxybbataZZdBtKWIb0OKmdNfMU5w7vdH0t4nbYbK2ST440lbAm')
    ON CONFLICT DO NOTHING;

INSERT INTO user_role_bindings (user_id, role_id)
    SELECT u.id, r.id FROM users u, target_roles r
    WHERE u.username = 'viewer' AND r.name = 'read_only_viewer'
    ON CONFLICT DO NOTHING;
