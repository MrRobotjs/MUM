-- Plex sign-in goes through the Plex server accounts a MUM account owns, like
-- every other media server sign-in, so the separate Plex sign-in records go.

-- Sessions signed in through a removed record end.
DELETE FROM app_sessions WHERE sign_in_origin='plex_connection';
ALTER TABLE app_sessions DROP COLUMN via_plex_connection;

-- Finished Plex invitations no longer name a Plex sign-in record.
CREATE TABLE plex_job_completions_new (
 job_id TEXT PRIMARY KEY REFERENCES provisioning_jobs(id),
 server_id INTEGER NOT NULL,
 user_uuid TEXT NOT NULL REFERENCES user_accounts(uuid),
 service_uuid TEXT NOT NULL REFERENCES service_accounts(uuid),
 job_revision INTEGER NOT NULL,
 checkpoint_revision INTEGER NOT NULL,
 verification_scope TEXT NOT NULL CHECK(verification_scope='accepted_cloud_and_recipient_library_listing'),
 verified_at TEXT NOT NULL,
 completed_at TEXT NOT NULL,
 FOREIGN KEY(job_id,server_id) REFERENCES plex_share_checkpoints(job_id,server_id)
);
INSERT INTO plex_job_completions_new(job_id,server_id,user_uuid,service_uuid,job_revision,checkpoint_revision,verification_scope,verified_at,completed_at)
 SELECT job_id,server_id,user_uuid,service_uuid,job_revision,checkpoint_revision,verification_scope,verified_at,completed_at FROM plex_job_completions;
DROP TABLE plex_job_completions;
ALTER TABLE plex_job_completions_new RENAME TO plex_job_completions;

DROP TABLE plex_connections;
