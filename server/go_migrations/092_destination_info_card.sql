-- Each destination chooses what its messages show about a title: a poster,
-- a summary, and links to the title's public page and to MUM. The link to
-- MUM starts off because it shows MUM's address to everyone in the channel.
ALTER TABLE notification_destinations ADD COLUMN poster TEXT NOT NULL DEFAULT 'small' CHECK(poster IN ('off','small','large'));
ALTER TABLE notification_destinations ADD COLUMN summary INTEGER NOT NULL DEFAULT 0 CHECK(summary IN (0,1));
ALTER TABLE notification_destinations ADD COLUMN title_link TEXT NOT NULL DEFAULT 'info' CHECK(title_link IN ('none','info'));
ALTER TABLE notification_destinations ADD COLUMN link_to_mum INTEGER NOT NULL DEFAULT 0 CHECK(link_to_mum IN (0,1));

-- What a waiting message still needs from TMDB, filled in just before it is sent.
ALTER TABLE notification_deliveries ADD COLUMN card_lookup TEXT CHECK(card_lookup IS NULL OR (json_valid(card_lookup) AND length(card_lookup)<=512));

-- An album's MusicBrainz release group or release, as reported by its server.
ALTER TABLE media_items ADD COLUMN musicbrainz_ref TEXT CHECK(musicbrainz_ref IS NULL OR
 (musicbrainz_ref GLOB 'release-group/[0-9a-f]*' AND length(musicbrainz_ref)=50 AND substr(musicbrainz_ref,15) NOT GLOB '*[^0-9a-f-]*') OR
 (musicbrainz_ref GLOB 'release/[0-9a-f]*' AND length(musicbrainz_ref)=44 AND substr(musicbrainz_ref,9) NOT GLOB '*[^0-9a-f-]*'));
