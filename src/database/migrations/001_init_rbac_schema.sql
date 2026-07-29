-- =============================================================================
-- Migration: 001_init_rbac_schema.sql
-- Enforces: Highly normalized relational RBAC topology.
-- =============================================================================

CREATE TABLE IF NOT EXISTS system_permissions (
    id SERIAL PRIMARY KEY,
    slug VARCHAR(64) UNIQUE NOT NULL,
    description TEXT,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS target_roles (
    id SERIAL PRIMARY KEY,
    name VARCHAR(32) UNIQUE NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS role_permission_bindings (
    role_id INT REFERENCES target_roles(id) ON DELETE CASCADE,
    permission_id INT REFERENCES system_permissions(id) ON DELETE CASCADE,
    PRIMARY KEY (role_id, permission_id)
);

-- Identity table: the actual accounts the auth server authenticates.
-- Missing from the previous revision, which meant there was no way to map
-- a logged-in user to a role at all.
CREATE TABLE IF NOT EXISTS users (
    id SERIAL PRIMARY KEY,
    username VARCHAR(64) UNIQUE NOT NULL,
    password_hash TEXT NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- The missing link: which role(s) a given user actually holds.
CREATE TABLE IF NOT EXISTS user_role_bindings (
    user_id INT REFERENCES users(id) ON DELETE CASCADE,
    role_id INT REFERENCES target_roles(id) ON DELETE CASCADE,
    PRIMARY KEY (user_id, role_id)
);

INSERT INTO target_roles (name) VALUES ('cluster_security_admin') ON CONFLICT DO NOTHING;
INSERT INTO target_roles (name) VALUES ('read_only_viewer') ON CONFLICT DO NOTHING;

INSERT INTO system_permissions (slug, description) VALUES
    ('identity:write', 'Full read/write access to identity and role data')
    ON CONFLICT DO NOTHING;
INSERT INTO system_permissions (slug, description) VALUES
    ('identity:read', 'Read-only access to identity and role data')
    ON CONFLICT DO NOTHING;

INSERT INTO role_permission_bindings (role_id, permission_id)
    SELECT r.id, p.id FROM target_roles r, system_permissions p
    WHERE r.name = 'cluster_security_admin' AND p.slug = 'identity:write'
    ON CONFLICT DO NOTHING;
INSERT INTO role_permission_bindings (role_id, permission_id)
    SELECT r.id, p.id FROM target_roles r, system_permissions p
    WHERE r.name = 'read_only_viewer' AND p.slug = 'identity:read'
    ON CONFLICT DO NOTHING;
