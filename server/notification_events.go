package main

import (
	"context"
	"database/sql"
)

// playbackNotice is a playback moment found while saving a server's
// activity, sent once the play's record is complete.
type playbackNotice struct {
	Trigger string
	History int64
}

var mediaTypeLabels = map[string]string{
	"movie": "Movie", "episode": "Episode", "track": "Track", "audiobook": "Audiobook", "podcast": "Podcast",
	"book": "Book", "comic": "Comic", "manga": "Manga", "video": "Video", "tv": "TV show", "album": "Album",
}

var playMethodLabels = map[string]string{"direct_play": "Direct play", "direct_stream": "Direct stream", "transcode": "Transcode"}

// queuePlaybackNotice queues a playback moment from the play's saved record.
// The person is their MUM account's name, else their server account's.
func queuePlaybackNotice(ctx context.Context, tx *sql.Tx, n playbackNotice) error {
	var server int64
	var person, account, user, serverName, serviceType, kind, title, show, library, player, platform, method, quality string
	err := tx.QueryRowContext(ctx, `SELECT h.server_id,coalesce(h.owner_uuid,''),h.service_uuid,coalesce(`+humanNameSQL("u")+`,nullif(sa.external_username,''),'Someone'),
	 coalesce(nullif(s.server_nickname,''),s.server_name,''),s.service_type,h.media_type,h.title,coalesce(h.parent_title,''),coalesce(h.library_name,''),coalesce(h.device_name,h.client,''),
	 coalesce(h.platform,''),coalesce(h.play_method,''),coalesce(h.stream_resolution,h.source_resolution,'')
	 FROM media_activity_history h JOIN media_servers s ON s.id=h.server_id LEFT JOIN service_accounts sa ON sa.uuid=h.service_uuid LEFT JOIN user_accounts u ON u.uuid=h.owner_uuid WHERE h.id=?`, n.History).
		Scan(&server, &person, &account, &user, &serverName, &serviceType, &kind, &title, &show, &library, &player, &platform, &method, &quality)
	if err != nil {
		return err
	}
	card, err := playedTitle(ctx, tx, n.History)
	if err != nil {
		return err
	}
	full := title
	if show != "" && kind == "episode" {
		full = show + " – " + title
	}
	return queueNotification(ctx, tx, notificationEvent{
		Trigger: n.Trigger, Person: person, Account: account, ServerID: server, ServiceType: serviceType, MediaType: kind, Library: library, PlayMethod: method, Card: card,
		Values: map[string]string{
			"user": user, "server": serverName, "full_title": full, "title": title, "show": show, "media_type": mediaTypeLabels[kind],
			"library": library, "player": player, "platform": platform, "play_method": playMethodLabels[method], "quality": quality,
		},
	})
}

// Notices administrators can choose to have in MUM and on their devices.
const (
	noticeServerDown     = "SERVER_DOWN"
	noticeServerUp       = "SERVER_UP"
	noticeInvitationUsed = "INVITATION_USED"
)

// notifyServerStatus adds a fresh notice about a server, replacing its earlier
// ones of the same kind. One that is back is no longer down.
func notifyServerStatus(ctx context.Context, tx *sql.Tx, server int64, online bool) error {
	kind := noticeServerDown
	if online {
		kind = noticeServerUp
		if _, err := tx.ExecContext(ctx, "UPDATE admin_notifications SET resolved=1 WHERE server_id=? AND notification_type=? AND resolved=0", server, noticeServerDown); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM admin_notifications WHERE server_id=? AND notification_type=?", server, kind); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, "INSERT INTO admin_notifications(notification_type,audience,server_id) VALUES(?,'administrators',?)", kind, server)
	return err
}

// queueServerNotice announces a server going down or coming back. A server's
// first verdict is not a change and isn't sent.
func queueServerNotice(ctx context.Context, tx *sql.Tx, server int64, online bool) error {
	var name, serviceType string
	if err := tx.QueryRowContext(ctx, "SELECT coalesce(nullif(server_nickname,''),server_name,''),service_type FROM media_servers WHERE id=?", server).Scan(&name, &serviceType); err != nil {
		return err
	}
	if err := notifyServerStatus(ctx, tx, server, online); err != nil {
		return err
	}
	trigger := triggerServerDown
	if online {
		trigger = triggerServerUp
	}
	return queueNotification(ctx, tx, notificationEvent{Trigger: trigger, ServerID: server, ServiceType: serviceType, Values: map[string]string{"server": name}})
}

// queueInvitationNotice announces someone finishing joining through an
// invitation: their name, the invitation and the servers they can now use.
// Invitation codes are only stored as digests, so an invitation without a
// custom path is shown by its number.
func queueInvitationNotice(ctx context.Context, tx *sql.Tx, job string) error {
	var person, user, invitation, servers string
	err := tx.QueryRowContext(ctx, `SELECT coalesce(j.user_uuid,''),coalesce(`+humanNameSQL("u")+`,j.requested_username,'Someone'),coalesce(nullif(i.custom_path,''),'#'||i.id),
	 coalesce((SELECT group_concat(name,', ') FROM (SELECT coalesce(nullif(s.server_nickname,''),s.server_name,'') AS name FROM provisioning_steps p JOIN media_servers s ON s.id=p.server_id WHERE p.job_id=j.id ORDER BY s.id)),'')
	 FROM provisioning_jobs j JOIN invites i ON i.id=j.invite_id LEFT JOIN user_accounts u ON u.uuid=j.user_uuid WHERE j.id=?`, job).Scan(&person, &user, &invitation, &servers)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO admin_notifications(notification_type,audience,job_id) VALUES(?,'administrators',?) ON CONFLICT DO NOTHING", noticeInvitationUsed, job); err != nil {
		return err
	}
	return queueNotification(ctx, tx, notificationEvent{Trigger: triggerInvitationUsed, Person: person,
		Values: map[string]string{"user": user, "invitation": invitation, "servers": servers}})
}
