package romm

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"

	"app/server/providers/provider"
)

// Disabling a RomM account hides every platform from it; its login stays.
// RomM applies hidden platforms to every ROM, platform, firmware and save
// query of an ordinary user (administrators see everything and are refused
// at inspection). A platform added later is hidden by MUM's next libraries
// sync (HideNewPlatforms).

// Access is what a Disable saves: the platforms the account had hidden
// itself before, which re-enabling keeps hidden.
type Access struct {
	PreviouslyHidden []int64 `json:"previously_hidden_platforms"`
}

// hiddenPlatforms is the account's own hidden platforms (not its group's).
func hiddenPlatforms(o *Observed) ([]int64, bool) {
	if o == nil || o.Policy.Hidden == nil {
		return nil, false
	}
	out := []int64{}
	for _, h := range *o.Policy.Hidden {
		if h.Entity == "platforms" && h.ID != nil {
			out = append(out, *h.ID)
		}
	}
	slices.Sort(out)
	return out, true
}

func (s *Server) platformIDs(ctx context.Context) ([]int64, error) {
	platforms, err := s.Libraries(ctx)
	if err != nil {
		return nil, err
	}
	ids := []int64{}
	for _, p := range platforms {
		id, err := strconv.ParseInt(p.ID, 10, 64)
		if err != nil || id < 1 {
			return nil, provider.ErrConflict
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func (s *Server) AccessSnapshot(user provider.Account) ([]byte, error) {
	hidden, ok := hiddenPlatforms(observed(user))
	if !ok {
		return nil, provider.ErrConflict
	}
	return json.Marshal(Access{hidden})
}

func (s *Server) hide(ctx context.Context, user string, platform int64, hidden bool) error {
	id, err := strconv.ParseInt(user, 10, 64)
	if err != nil || !RecordedID(user) {
		return provider.ErrConflict
	}
	body := map[string]any{"entity": "platforms", "entity_id": platform, "user_id": id}
	method := http.MethodPost
	if !hidden {
		method = http.MethodDelete
	}
	return s.send(ctx, method, "/api/permissions/hidden", body, nil)
}

// SuspendAccess hides every platform the account can still see.
func (s *Server) SuspendAccess(ctx context.Context, user provider.Account) error {
	hidden, ok := hiddenPlatforms(observed(user))
	if !ok {
		return provider.ErrConflict
	}
	platforms, err := s.platformIDs(ctx)
	if err != nil {
		return err
	}
	for _, p := range platforms {
		if slices.Contains(hidden, p) {
			continue
		}
		if err := s.hide(ctx, user.ID, p, true); err != nil {
			return err
		}
	}
	return nil
}

// HideNewPlatforms is SuspendAccess for a disabled account after a libraries
// sync: platforms added since are hidden too.
func (s *Server) HideNewPlatforms(ctx context.Context, user provider.Account) error {
	return s.SuspendAccess(ctx, user)
}

func (s *Server) AccessSuspended(ctx context.Context, user provider.Account) bool {
	hidden, ok := hiddenPlatforms(observed(user))
	if !ok {
		return false
	}
	platforms, err := s.platformIDs(ctx)
	if err != nil {
		return false
	}
	for _, p := range platforms {
		if !slices.Contains(hidden, p) {
			return false
		}
	}
	return true
}

// RestoreAccess shows again every platform MUM hid, keeping the ones the
// account had hidden before.
func (s *Server) RestoreAccess(ctx context.Context, user provider.Account, snapshot []byte) error {
	var saved Access
	hidden, ok := hiddenPlatforms(observed(user))
	if json.Unmarshal(snapshot, &saved) != nil || !ok {
		return provider.ErrConflict
	}
	for _, p := range hidden {
		if slices.Contains(saved.PreviouslyHidden, p) {
			continue
		}
		if err := s.hide(ctx, user.ID, p, false); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) AccessRestored(_ context.Context, user provider.Account, snapshot []byte) bool {
	var saved Access
	hidden, ok := hiddenPlatforms(observed(user))
	if json.Unmarshal(snapshot, &saved) != nil || !ok {
		return false
	}
	want := slices.Clone(saved.PreviouslyHidden)
	slices.Sort(want)
	return slices.Equal(hidden, want)
}

// StateWithoutAccess is the observation minus the account's own hidden
// platforms, the only thing disabling changes.
func (s *Server) StateWithoutAccess(user provider.Account) any {
	o := observed(user)
	if o == nil || o.Policy.Hidden == nil {
		return nil
	}
	v := *o
	rest := []Hidden{}
	for _, h := range *o.Policy.Hidden {
		if h.Entity != "platforms" {
			rest = append(rest, h)
		}
	}
	v.Policy.Hidden = &rest
	return &v
}
