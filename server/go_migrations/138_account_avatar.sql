ALTER TABLE user_accounts ADD COLUMN avatar_revision INTEGER NOT NULL DEFAULT 1 CHECK(avatar_revision > 0);
ALTER TABLE user_accounts ADD COLUMN avatar_character INTEGER NOT NULL DEFAULT 0 CHECK(avatar_character BETWEEN 0 AND 80);
ALTER TABLE user_accounts ADD COLUMN avatar_color TEXT NOT NULL DEFAULT '' CHECK(
    (avatar_character = 0 AND avatar_color = '') OR
    (avatar_character > 0 AND length(avatar_color) = 7 AND substr(avatar_color,1,1) = '#' AND substr(avatar_color,2) NOT GLOB '*[^0-9A-F]*')
);
