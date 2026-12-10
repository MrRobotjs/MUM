package main

import (
	"cmp"
	"context"
	"database/sql"
	"slices"
)

// A notification agent posts chosen events to one place. Discord is the
// only kind: a channel webhook. The token never leaves the server.

type agentTrigger struct {
	Trigger string  `json:"trigger"`
	Title   *string `json:"title"`   // nil: the trigger's default
	Message *string `json:"message"` // nil: the trigger's default
}

type agentCondition struct {
	Field    string `json:"field"`
	Operator string `json:"operator"`
	Value    string `json:"value"`
	// Label names the person or server a saved condition picks, when it
	// still exists. It is shown only; saving ignores it.
	Label *string `json:"label,omitempty"`
}

type notificationAgent struct {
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
	Revision         int64
	LastDeliveryAt   *string
	LastDeliveryCode *string
	Queued           int
	Triggers         []agentTrigger
	Conditions       []agentCondition
}

// notificationAgentView is what the settings page sees.
type notificationAgentView struct {
	ID               int64            `json:"id"`
	Type             string           `json:"type"`
	Name             string           `json:"name"`
	Enabled          bool             `json:"enabled"`
	MatchAll         bool             `json:"match_all"`
	AllServers       bool             `json:"all_servers"`
	ServiceTypes     []string         `json:"service_types"`
	Servers          []int64          `json:"servers"`
	HasWebhook       bool             `json:"has_webhook"`
	Username         *string          `json:"username"`
	AvatarURL        *string          `json:"avatar_url"`
	Colour           int              `json:"colour"`
	Revision         int64            `json:"revision"`
	LastDeliveryAt   *string          `json:"last_delivery_at"`
	LastDeliveryCode *string          `json:"last_delivery_code"`
	Queued           int              `json:"queued"`
	Triggers         []agentTrigger   `json:"triggers"`
	Conditions       []agentCondition `json:"conditions"`
}

func (n notificationAgent) view() notificationAgentView {
	return notificationAgentView{ID: n.ID, Type: n.Type, Name: n.Name, Enabled: n.Enabled, MatchAll: n.MatchAll, AllServers: n.AllServers, ServiceTypes: n.ServiceTypes, Servers: n.Servers, HasWebhook: n.WebhookID != "",
		Username: n.Username, AvatarURL: n.AvatarURL, Colour: n.Colour, Revision: n.Revision, LastDeliveryAt: n.LastDeliveryAt,
		LastDeliveryCode: n.LastDeliveryCode, Queued: n.Queued, Triggers: n.Triggers, Conditions: n.Conditions}
}

// agentReader is a database pool or transaction.
type agentReader interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

const agentColumns = `a.id,a.type,a.name,a.enabled,a.match_all,a.all_servers,a.webhook_id,a.webhook_token,a.username,a.avatar_url,a.colour,a.revision,a.last_delivery_at,a.last_delivery_code,
 (SELECT count(*) FROM notification_deliveries d WHERE d.agent_id=a.id)`

func scanAgent(row interface{ Scan(...any) error }) (notificationAgent, error) {
	var n notificationAgent
	var id, token sql.NullString
	err := row.Scan(&n.ID, &n.Type, &n.Name, &n.Enabled, &n.MatchAll, &n.AllServers, &id, &token, &n.Username, &n.AvatarURL, &n.Colour, &n.Revision, &n.LastDeliveryAt, &n.LastDeliveryCode, &n.Queued)
	n.WebhookID, n.Token = id.String, token.String
	return n, err
}

// readNotificationAgents reads every agent, oldest first, with its triggers
// in the order the settings list them and its conditions in order.
func readNotificationAgents(ctx context.Context, q agentReader) ([]notificationAgent, error) {
	rows, err := q.QueryContext(ctx, "SELECT "+agentColumns+" FROM notification_agents a ORDER BY a.id")
	if err != nil {
		return nil, err
	}
	agents := []notificationAgent{}
	for rows.Next() {
		n, err := scanAgent(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		agents = append(agents, n)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range agents {
		if err := readAgentRules(ctx, q, &agents[i]); err != nil {
			return nil, err
		}
	}
	return agents, nil
}

// readNotificationAgent reads one agent; sql.ErrNoRows when there is none.
func readNotificationAgent(ctx context.Context, q agentReader, id int64) (notificationAgent, error) {
	n, err := scanAgent(q.QueryRowContext(ctx, "SELECT "+agentColumns+" FROM notification_agents a WHERE a.id=?", id))
	if err != nil {
		return n, err
	}
	return n, readAgentRules(ctx, q, &n)
}

func readAgentRules(ctx context.Context, q agentReader, n *notificationAgent) error {
	rows, err := q.QueryContext(ctx, "SELECT trigger,title,message FROM notification_agent_triggers WHERE agent_id=?", n.ID)
	if err != nil {
		return err
	}
	n.Triggers = []agentTrigger{}
	for rows.Next() {
		var t agentTrigger
		if err := rows.Scan(&t.Trigger, &t.Title, &t.Message); err != nil {
			rows.Close()
			return err
		}
		n.Triggers = append(n.Triggers, t)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	slices.SortFunc(n.Triggers, func(x, y agentTrigger) int { return cmp.Compare(triggerOrder(x.Trigger), triggerOrder(y.Trigger)) })
	rows, err = q.QueryContext(ctx, `SELECT c.field,c.operator,c.value,CASE c.field
	 WHEN 'user' THEN coalesce((SELECT `+humanNameSQL("u")+` FROM user_accounts u WHERE u.uuid=c.value),(SELECT nullif(external_username,'') FROM service_accounts WHERE uuid=c.value)) END
	 FROM notification_agent_conditions c WHERE c.agent_id=? ORDER BY c.position`, n.ID)
	if err != nil {
		return err
	}
	n.Conditions = []agentCondition{}
	for rows.Next() {
		var c agentCondition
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
	rows, err = q.QueryContext(ctx, "SELECT service_type FROM notification_agent_types WHERE agent_id=? ORDER BY service_type", n.ID)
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
	rows, err = q.QueryContext(ctx, "SELECT server_id FROM notification_agent_servers WHERE agent_id=? ORDER BY server_id", n.ID)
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
