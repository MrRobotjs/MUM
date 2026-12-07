-- What @everyone can do: permissions every active account holds before its
-- roles add more. Only the request permissions can be given this way;
-- Administrator never can.
CREATE TABLE everyone_permissions (
    permission_id TEXT PRIMARY KEY REFERENCES admin_permissions(id) ON DELETE CASCADE
        CHECK (permission_id IN ('request_movies', 'request_series'))
);
CREATE TRIGGER everyone_permissions_insert_revision AFTER INSERT ON everyone_permissions BEGIN UPDATE admin_role_state SET revision=revision+1; END;
CREATE TRIGGER everyone_permissions_delete_revision AFTER DELETE ON everyone_permissions BEGIN UPDATE admin_role_state SET revision=revision+1; END;
