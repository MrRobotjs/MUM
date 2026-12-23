package main

import (
	"cmp"
	"context"
	"database/sql"
	"slices"
)

// A notification destination posts chosen events to one place. Discord is the
// only kind: a channel webhook. The token never leaves the server.

type destinationTrigger struct {
	Trigger string  `json:"trigger"`
	Title   *string `json:"title"`   // nil: the trigger's default
	Message *string `json:"message"` // nil: the trigger's default
}

type destinationCondition struct {
	Field    string `json:"field"`
	Operator string `json:"operator"`
	Value    string `json:"value"`
	// Label names the person or server a saved condition picks, when it
	// still exists. It is shown only; saving ignores it.
	Label *string `json:"label,omitempty"`
}

type notificationDestination struct {
	ID               int64
	Type             string
	Name             string
	Enabled          bool
	MatchAll         bool
	AllServers       bool
	ServiceTypes     []string // service types it hears every server of, unless AllServers
	Servers          []int64  // the servers it posts playback and server events from, unless AllServers
	WebhookID, Token string
	Username         *string
	AvatarURL        *string
	Colour           int
	infoCardSettings
	Revision         int64
	LastDeliveryAt   *string
	LastDeliveryCode *string
	Queued           int
	Triggers         []destinationTrigger // the triggers that are on
	SavedTexts       []destinationTrigger // text kept for triggers that are off
	Conditions       []destinationCondition
}

// notificationDestinationView is what the settings page sees.
type notificationDestinationView struct {
	ID           int64    `json:"id"`
	Type         string   `json:"type"`
	Name         string   `json:"name"`
	Enabled      bool     `json:"enabled"`
	MatchAll     bool     `json:"match_all"`
	AllServers   bool     `json:"all_servers"`
	ServiceTypes []string `json:"service_types"`
	Servers      []int64  `json:"servers"`
	HasWebhook   bool     `json:"has_webhook"`
	Username     *string  `json:"username"`
	AvatarURL    *string  `json:"avatar_url"`
	Colour       int      `json:"colour"`
	infoCardSettings
	Revision         int64                  `json:"revision"`
	LastDeliveryAt   *string                `json:"last_delivery_at"`
	LastDeliveryCode *string                `json:"last_delivery_code"`
	Queued           int                    `json:"queued"`
	Triggers         []destinationTrigger   `json:"triggers"`
	SavedTexts       []destinationTrigger   `json:"saved_texts"`
	Conditions       []destinationCondition `json:"conditions"`
}

func (n notificationDestination) view() notificationDestinationView {
	return notificationDestinationView{ID: n.ID, Type: n.Type, Name: n.Name, Enabled: n.Enabled, MatchAll: n.MatchAll, AllServers: n.AllServers, ServiceTypes: n.ServiceTypes, Servers: n.Servers, HasWebhook: n.WebhookID != "",
		Username: n.Username, AvatarURL: n.AvatarURL, Colour: n.Colour, infoCardSettings: n.infoCardSettings, Revision: n.Revision, LastDeliveryAt: n.LastDeliveryAt,
		LastDeliveryCode: n.LastDeliveryCode, Queued: n.Queued, Triggers: n.Triggers, SavedTexts: n.SavedTexts, Conditions: n.Conditions}
}

// destinationReader is a database pool or transaction.
type destinationReader interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

const destinationColumns = `a.id,a.type,a.name,a.enabled,a.match_all,a.all_servers,a.webhook_id,a.webhook_token,a.username,a.avatar_url,a.colour,a.poster,a.summary,a.title_link,a.revision,a.last_delivery_at,a.last_delivery_code,
 (SELECT count(*) FROM notification_deliveries d WHERE d.destination_id=a.id)`

func scanDestination(row interface{ Scan(...any) error }) (notificationDestination, error) {
	var n notificationDestination
	var id, token sql.NullString
	err := row.Scan(&n.ID, &n.Type, &n.Name, &n.Enabled, &n.MatchAll, &n.AllServers, &id, &token, &n.Username, &n.AvatarURL, &n.Colour, &n.Poster, &n.Summary, &n.TitleLink, &n.Revision, &n.LastDeliveryAt, &n.LastDeliveryCode, &n.Queued)
	n.WebhookID, n.Token = id.String, token.String
	return n, err
}

// readNotificationDestinations reads every destination, oldest first, with its triggers
// in the order the settings list them and its conditions in order.
func readNotificationDestinations(ctx context.Context, q destinationReader) ([]notificationDestination, error) {
	rows, err := q.QueryContext(ctx, "SELECT "+destinationColumns+" FROM notification_destinations a ORDER BY a.id")
	if err != nil {
		return nil, err
	}
	destinations := []notificationDestination{}
	for rows.Next() {
		n, err := scanDestination(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		destinations = append(destinations, n)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range destinations {
		if err := readDestinationRules(ctx, q, &destinations[i]); err != nil {
			return nil, err
		}
	}
	return destinations, nil
}

// readNotificationDestination reads one destination; sql.ErrNoRows when there is none.
func readNotificationDestination(ctx context.Context, q destinationReader, id int64) (notificationDestination, error) {
	n, err := scanDestination(q.QueryRowContext(ctx, "SELECT "+destinationColumns+" FROM notification_destinations a WHERE a.id=?", id))
	if err != nil {
		return n, err
	}
	return n, readDestinationRules(ctx, q, &n)
}

func readDestinationRules(ctx context.Context, q destinationReader, n *notificationDestination) error {
	rows, err := q.QueryContext(ctx, "SELECT trigger,title,message,enabled FROM notification_destination_triggers WHERE destination_id=?", n.ID)
	if err != nil {
		return err
	}
	n.Triggers, n.SavedTexts = []destinationTrigger{}, []destinationTrigger{}
	for rows.Next() {
		var t destinationTrigger
		var on bool
		if err := rows.Scan(&t.Trigger, &t.Title, &t.Message, &on); err != nil {
			rows.Close()
			return err
		}
		if on {
			n.Triggers = append(n.Triggers, t)
		} else {
			n.SavedTexts = append(n.SavedTexts, t)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, list := range [][]destinationTrigger{n.Triggers, n.SavedTexts} {
		slices.SortFunc(list, func(x, y destinationTrigger) int {
			return cmp.Compare(triggerOrder(x.Trigger), triggerOrder(y.Trigger))
		})
	}
	rows, err = q.QueryContext(ctx, `SELECT c.field,c.operator,c.value,CASE c.field
	 WHEN 'user' THEN coalesce((SELECT `+humanNameSQL("u")+` FROM user_accounts u WHERE u.uuid=c.value),(SELECT nullif(external_username,'') FROM service_accounts WHERE uuid=c.value)) END
	 FROM notification_destination_conditions c WHERE c.destination_id=? ORDER BY c.position`, n.ID)
	if err != nil {
		return err
	}
	n.Conditions = []destinationCondition{}
	for rows.Next() {
		var c destinationCondition
		if err := rows.Scan(&c.Field, &c.Operator, &c.Value, &c.Label); err != nil {
			rows.Close()
			return err
		}
		n.Conditions = append(n.Conditions, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	rows, err = q.QueryContext(ctx, "SELECT service_type FROM notification_destination_types WHERE destination_id=? ORDER BY service_type", n.ID)
	if err != nil {
		return err
	}
	n.ServiceTypes = []string{}
	for rows.Next() {
		var kind string
		if err := rows.Scan(&kind); err != nil {
			rows.Close()
			return err
		}
		n.ServiceTypes = append(n.ServiceTypes, kind)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	rows, err = q.QueryContext(ctx, "SELECT server_id FROM notification_destination_servers WHERE destination_id=? ORDER BY server_id", n.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	n.Servers = []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return err
		}
		n.Servers = append(n.Servers, id)
	}
	return rows.Err()
}
