ALTER TABLE media_issues ADD COLUMN progress TEXT NOT NULL DEFAULT 'open' CHECK(progress IN ('open','backlog','todo','in_progress','in_review'));
