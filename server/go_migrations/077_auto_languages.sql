-- Auto Languages keeps each person's audio and subtitle choice across the
-- episodes of a show on a Plex server. One row per server; a server without
-- a row has it turned off.
CREATE TABLE plex_auto_languages (
  server_id INTEGER PRIMARY KEY REFERENCES media_servers(id) ON DELETE CASCADE,
  enabled INTEGER NOT NULL DEFAULT 0 CHECK(enabled IN (0,1)),
  update_level TEXT NOT NULL DEFAULT 'show' CHECK(update_level IN ('show','season')),
  update_strategy TEXT NOT NULL DEFAULT 'next' CHECK(update_strategy IN ('next','all')),
  on_play INTEGER NOT NULL DEFAULT 1 CHECK(on_play IN (0,1)),
  on_new_episodes INTEGER NOT NULL DEFAULT 1 CHECK(on_new_episodes IN (0,1)),
  nightly INTEGER NOT NULL DEFAULT 1 CHECK(nightly IN (0,1)),
  nightly_time TEXT NOT NULL DEFAULT '02:00' CHECK(length(nightly_time)=5 AND nightly_time GLOB '[0-2][0-9]:[0-5][0-9]' AND substr(nightly_time,1,2)<'24'),
  skip_label TEXT NOT NULL DEFAULT 'AL_IGNORE' CHECK(length(skip_label)<=100),
  revision INTEGER NOT NULL DEFAULT 1 CHECK(revision>=1),
  run_state TEXT NOT NULL DEFAULT 'idle' CHECK(run_state IN ('idle','running')),
  runner_id TEXT,
  next_run_at TEXT,
  last_started_at TEXT,
  last_finished_at TEXT,
  last_code TEXT NOT NULL DEFAULT '' CHECK(length(last_code)<=40),
  updated_at TEXT NOT NULL
);

-- Recent changes, kept to the newest few per server.
CREATE TABLE plex_auto_language_changes (
  id INTEGER PRIMARY KEY,
  server_id INTEGER NOT NULL REFERENCES media_servers(id) ON DELETE CASCADE,
  occurred_at TEXT NOT NULL,
  trigger TEXT NOT NULL CHECK(trigger IN ('play','new_episode','nightly')),
  show_title TEXT NOT NULL CHECK(length(show_title)<=300),
  user_name TEXT NOT NULL CHECK(length(user_name)<=200),
  audio TEXT NOT NULL CHECK(length(audio)<=200),
  subtitles TEXT NOT NULL CHECK(length(subtitles)<=200),
  updated INTEGER NOT NULL CHECK(updated>=0)
);
CREATE INDEX plex_auto_language_changes_server ON plex_auto_language_changes(server_id,id);
