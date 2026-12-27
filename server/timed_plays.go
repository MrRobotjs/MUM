package main

// timedPlays are the plays whose times and player are known, for the graphs:
// MUM's recordings and the plays imported from Tautulli, which never repeat
// one of MUM's. It reads like media_activity_history. An imported play has a
// negative ID, and is seen until its watched and paused time is over, so one
// resumed on another day doesn't count the days between. Plays of accounts
// MUM doesn't know are left out, as in History.
const timedPlays = `(SELECT id,server_id,item_id,media_type,title,first_seen_at,last_seen_at,paused_seconds,position_ticks,duration_ticks,client,device_name,platform,play_method,
  source_resolution,stream_resolution,owner_uuid,service_uuid FROM media_activity_history
 UNION ALL SELECT -i.rowid,i.server_id,coalesce(i.item_id,''),coalesce(i.media_type,''),coalesce(i.title,''),i.started_at,i.playing_until,i.paused_seconds,i.position_seconds*10000000,i.duration_seconds*10000000,
  i.client,i.device_name,i.platform,i.play_method,i.source_resolution,i.stream_resolution,(SELECT l.user_uuid FROM service_links l WHERE l.service_uuid=s.uuid AND l.link_kind='owner'),s.uuid
  FROM history_imports i JOIN service_accounts s ON s.server_id=i.server_id AND s.external_user_id=i.account_id WHERE i.started_at IS NOT NULL)`
