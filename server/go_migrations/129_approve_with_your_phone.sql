-- A sign-in that waits for a code can also be approved on a phone.

-- Only a session that gave a code itself may approve another sign-in. Turning
-- an authenticator app on signs out every other session, so the sessions such
-- an account has now all gave one.
ALTER TABLE app_sessions ADD COLUMN passed_code INTEGER NOT NULL DEFAULT 0 CHECK(passed_code IN (0,1));
UPDATE app_sessions SET passed_code=1 WHERE user_uuid IN (SELECT user_uuid FROM account_authenticators);

-- wrong_numbers counts wrong numbers picked in a row. After too many, or after
-- Not me, no sign-in can be approved on a phone until approvals_wait_until.
ALTER TABLE account_authenticators ADD COLUMN wrong_numbers INTEGER NOT NULL DEFAULT 0 CHECK(wrong_numbers>=0);
ALTER TABLE account_authenticators ADD COLUMN approvals_wait_until TEXT;

-- What the phone is asked about a held sign-in. The id is no secret: only a
-- session of the same account that gave a code can use it. choices are the
-- numbers to pick from, as JSON; session_id is the session that opened it.
CREATE TABLE sign_in_approvals (
 id TEXT PRIMARY KEY,
 code_check TEXT NOT NULL UNIQUE REFERENCES sign_in_code_checks(token_hash) ON DELETE CASCADE,
 state TEXT NOT NULL CHECK(state IN ('waiting','opened','approved','stopped')),
 number INTEGER NOT NULL CHECK(number BETWEEN 10 AND 99),
 choices TEXT NOT NULL CHECK(json_valid(choices)),
 user_agent TEXT,
 client_ip TEXT,
 session_id TEXT REFERENCES app_sessions(id) ON DELETE SET NULL,
 created_at TEXT NOT NULL,
 expires_at TEXT NOT NULL
) WITHOUT ROWID;
CREATE INDEX sign_in_approvals_session ON sign_in_approvals(session_id);
