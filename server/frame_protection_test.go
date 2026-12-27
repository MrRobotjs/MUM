package main

import "testing"

// Pages, API answers and refused requests all tell browsers not to show MUM
// inside another website.
func TestResponsesRefuseFraming(t *testing.T) {
	app, _ := testApp(t)
	for _, path := range []string{"/", "/admin/settings", "/api/health", "/api/missing"} {
		w := apiRequest(app, "GET", path, "", nil, nil)
		if got := w.Header().Get("X-Frame-Options"); got != "DENY" {
			t.Errorf("%s: X-Frame-Options = %q", path, got)
		}
		if got := w.Header().Get("Content-Security-Policy"); got != "frame-ancestors 'none'" {
			t.Errorf("%s: Content-Security-Policy = %q", path, got)
		}
	}
}
