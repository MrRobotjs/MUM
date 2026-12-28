package main

import (
	"strings"
	"testing"
)

// The placeholders tried for path parameters: a number and an account UUID,
// so a handler that checks its input first still reaches its permission check
// with one of them.
var routePlaceholders = []string{"1", "00000000-0000-4000-8000-000000000001"}

// refused reports whether the route answered 401 or 403 for some placeholder,
// each call on a fresh session so a route that signs out can't hide the rest.
func refused(t *testing.T, a *App, s *Store, user, method, route string) bool {
	t.Helper()
	for _, placeholder := range routePlaceholders {
		path := pathParameter.ReplaceAllStringFunc(route, func(p string) string {
			if p == "{action}" {
				return "cancel"
			}
			return placeholder
		})
		session, err := s.issueSession(t.Context(), user, false)
		if err != nil {
			t.Fatal(err)
		}
		if code := apiRequest(a, method, path, session.Access, map[string]any{}, nil).Code; code == 401 || code == 403 {
			return true
		}
	}
	return false
}

// Someone holding every permission except Administrator, with a MUM password,
// is refused on every route documented as for administrators or the owner. Each
// documented permission opens its routes and nobody without it gets in, and an
// administrator is refused on the owner's routes only.
func TestRoutesNeedAdministratorUnlessListed(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	newMusicFixture(t, a)
	everything := []string{}
	for _, p := range permissionCatalogue {
		if p.ID != "admin" {
			everything = append(everything, p.ID)
		}
	}
	_, full := requestMember(t, a, s, owner, "everything", everything...)
	_, bare := requestMember(t, a, s, owner, "nothing")
	// Some of these routes sign the caller out, so the other checks use others.
	_, member := requestMember(t, a, s, owner, "member")
	_, administrator := requestMember(t, a, s, owner, "administrator", "admin")
	var ownerID string
	if err := s.reader.QueryRow("SELECT uuid FROM user_accounts WHERE kind='owner'").Scan(&ownerID); err != nil {
		t.Fatal(err)
	}
	access := documentedAccess()
	holders := map[string]string{}
	for _, permission := range access {
		switch permission {
		case forAnyone, forBrowser, forMembers, forAdministrators, forOwner:
			continue
		}
		if _, ok := holders[permission]; !ok {
			_, holders[permission] = requestMember(t, a, s, owner, "holder-"+permission, permission)
		}
	}
	for _, r := range a.apiRoutes {
		name := r.Method + " " + r.Path
		permission := access[name]
		if permission == forAnyone || permission == forBrowser {
			continue
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			switch permission {
			case forMembers:
				session, err := s.issueSession(t.Context(), member, false)
				if err != nil {
					t.Fatal(err)
				}
				path := pathParameter.ReplaceAllString(r.Path, routePlaceholders[0])
				if strings.Contains(apiRequest(a, r.Method, path, session.Access, map[string]any{}, nil).Body.String(), "permission required") {
					t.Error("documented as for everyone, but needs a permission")
				}
			case forAdministrators, forOwner:
				if !refused(t, a, s, full, r.Method, r.Path) {
					t.Error("documented as for administrators, but others reach it")
				}
				byAdministrator := refused(t, a, s, administrator, r.Method, r.Path)
				if permission == forOwner && !byAdministrator || permission != forOwner && byAdministrator && !refused(t, a, s, ownerID, r.Method, r.Path) {
					t.Error("documented wrongly as the owner's, or not as the owner's")
				}
			default:
				if !refused(t, a, s, bare, r.Method, r.Path) {
					t.Errorf("reached without the %s permission", permission)
				}
				// The empty body itself is refused by a few routes, also for the owner.
				if refused(t, a, s, holders[permission], r.Method, r.Path) && !refused(t, a, s, ownerID, r.Method, r.Path) {
					t.Errorf("refused with the %s permission", permission)
				}
			}
		})
	}
}

func documentedAccess() map[string]string {
	access := map[string]string{}
	for _, group := range apiGroups {
		for _, e := range group.Endpoints {
			access[e.Route] = e.Access
		}
	}
	return access
}
