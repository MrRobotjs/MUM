-- Pictures of artists come from Fanart.tv, which has a cache mode and limit of
-- its own. It starts with those of the album covers.
INSERT INTO image_cache_catalogue_limits(catalogue,mode,limit_mb)
 SELECT 'fanart_tv',mode,limit_mb FROM image_cache_catalogue_limits WHERE catalogue='cover_art_archive';
