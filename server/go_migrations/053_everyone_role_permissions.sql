-- @everyone may hold every role permission except Administrator, which only
-- the owner gives to a role.
CREATE TABLE everyone_permissions_new (
    permission_id TEXT PRIMARY KEY REFERENCES admin_permissions(id) ON DELETE CASCADE
        CHECK (permission_id <> 'admin')
);
INSERT INTO everyone_permissions_new(permission_id) SELECT permission_id FROM everyone_permissions;
DROP TABLE everyone_permissions;
ALTER TABLE everyone_permissions_new RENAME TO everyone_permissions;
CREATE TRIGGER everyone_permissions_insert_revision AFTER INSERT ON everyone_permissions BEGIN UPDATE admin_role_state SET revision=revision+1; END;
CREATE TRIGGER everyone_permissions_delete_revision AFTER DELETE ON everyone_permissions BEGIN UPDATE admin_role_state SET revision=revision+1; END;
UPDATE admin_role_state SET revision=revision+1;
