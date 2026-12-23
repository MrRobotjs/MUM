-- Which MusicBrainz album (release group) an edition (release) belongs to.
-- Some servers only report an album's edition; this lets Discover tell that
-- the album is already there. A null album is an edition MusicBrainz doesn't
-- know, asked about again later.
CREATE TABLE album_editions(
 release_id TEXT PRIMARY KEY CHECK(length(release_id)=36 AND release_id NOT GLOB '*[^0-9a-f-]*'),
 release_group_id TEXT CHECK(release_group_id IS NULL OR (length(release_group_id)=36 AND release_group_id NOT GLOB '*[^0-9a-f-]*')),
 checked_at TEXT NOT NULL
);
CREATE INDEX album_editions_by_album ON album_editions(release_group_id);
CREATE INDEX media_items_by_musicbrainz ON media_items(musicbrainz_ref) WHERE musicbrainz_ref IS NOT NULL;
