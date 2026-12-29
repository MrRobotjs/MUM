package main

import (
	"database/sql"
	"encoding/json"
)

// roleIDsSQL lists the role IDs an account holds: a MUM account's roles, or
// for a server account the roles waiting on it plus those of the MUM account
// that owns it.
func roleIDsSQL(identity string) string {
	return `SELECT role_id FROM admin_privileges WHERE user_uuid=` + identity + `
  UNION SELECT role_id FROM service_account_roles WHERE service_uuid=` + identity + `
  UNION SELECT g.role_id FROM service_links l JOIN admin_privileges g ON g.user_uuid=l.user_uuid WHERE l.service_uuid=` + identity + ` AND l.link_kind='owner'`
}

// accountRolesSQL lists a listed account's roles as JSON, highest first. A
// role is "administrator" when it carries the Administrator permission.
func accountRolesSQL(identity string) string {
	return `(SELECT json_group_array(json_object('id',r.id,'name',r.name,'color',r.color,'icon',r.icon,'badge_style',r.badge_style,'description',r.description,
  'administrator',json(CASE WHEN EXISTS(SELECT 1 FROM admin_role_permissions rp WHERE rp.role_id=r.id AND rp.permission_id='admin') THEN 'true' ELSE 'false' END))) FROM (
  SELECT r.* FROM admin_roles r WHERE r.id IN (` + roleIDsSQL(identity) + `) ORDER BY r.position DESC,r.id) r)`
}

// topRoleSQL is the name and look of the highest role of the person in the
// identity column, as a JSON object, or NULL when they have none.
func topRoleSQL(identity string) string {
	return `(SELECT json_object('name',r.name,'color',r.color,'icon',r.icon,'badge_style',r.badge_style) FROM admin_roles r
  WHERE r.id IN (` + roleIDsSQL(identity) + `) ORDER BY r.position DESC,r.id LIMIT 1)`
}

// roleLook is a role as a badge shows it.
type roleLook struct {
	Name       string  `json:"name"`
	Color      *string `json:"color"`
	Icon       *string `json:"icon"`
	BadgeStyle *string `json:"badge_style"`
}

// readRoleLook decodes topRoleSQL's value; nil when there is no role.
func readRoleLook(value sql.NullString) (*roleLook, error) {
	if !value.Valid {
		return nil, nil
	}
	var role roleLook
	if err := json.Unmarshal([]byte(value.String), &role); err != nil {
		return nil, err
	}
	return &role, nil
}

// A person in role member and candidate lists: a MUM account or a server
// account, with the server it is on and whether what manages MUM waits until
// it has a MUM password.
var rolePersonColumns = `i.uuid,coalesce(` + humanNameSQL("u") + `,a.external_username,''),i.kind,coalesce(u.email,a.external_email),coalesce(u.is_active,a.is_active,0)=1,
 coalesce(u.profile_revision,1),coalesce(u.avatar_character,0),coalesce(u.avatar_color,''),s.service_type,s.server_nickname,u.uuid IS NOT NULL AND u.kind<>'owner' AND NOT ` + managingCountsSQL("u")

const rolePersonJoins = `LEFT JOIN user_accounts u ON u.uuid=i.uuid LEFT JOIN service_accounts a ON a.uuid=i.uuid LEFT JOIN media_servers s ON s.id=a.server_id`

// rolePersonRankSQL is the position of a person's highest role, -1 for none.
var rolePersonRankSQL = `coalesce((SELECT max(r.position) FROM admin_roles r WHERE r.id IN (` + roleIDsSQL("i.uuid") + `)),-1)`

// rolePersonAdministratorSQL is true for a person with an Administrator role.
var rolePersonAdministratorSQL = `EXISTS(SELECT 1 FROM admin_role_permissions rp WHERE rp.permission_id='admin' AND rp.role_id IN (` + roleIDsSQL("i.uuid") + `))`
