package arrapp

import (
	"strings"
	"testing"
)

func TestListsMustBeLists(t *testing.T) {
	for _, body := range []string{`{}`, `null`, `[{"id":1}`, `[{"id":"x"}]`, `[] []`, ``} {
		if err := decodeList(strings.NewReader(body), func(decode func(any) error) error {
			var item struct {
				ID int64 `json:"id"`
			}
			return decode(&item)
		}); err == nil {
			t.Fatal("accepted", body)
		}
	}
}

func TestRequesterTagLabels(t *testing.T) {
	for _, c := range []struct{ name, account, want string }{
		{"Member", "abc12345-0000", "member-abc123"},
		{"José O'Neil", "ffffffff", "jos-o-neil-ffffff"},
		{"!!!", "12345678", "user-123456"},
	} {
		if got := RequesterTagLabel(c.name, c.account); got != c.want {
			t.Fatal(c.name, got, c.want)
		}
	}
}

func TestConnectionDetailsAreChecked(t *testing.T) {
	def := Definition{ID: "radarr", Name: "Radarr", APIPath: "/api/v3"}
	for _, c := range []Config{
		{URL: "", Key: "key"}, {URL: "ftp://host", Key: "key"}, {URL: "http://user:pass@host", Key: "key"},
		{URL: "http://host?x=1", Key: "key"}, {URL: "http://host#x", Key: "key"}, {URL: "http://host", Key: ""}, {URL: "http://host", Key: "a\nb"},
	} {
		if _, err := NewClient(def, c); err != ErrInput {
			t.Fatal("accepted", c.URL, err)
		}
	}
	if c, err := NewClient(def, Config{URL: " http://host/base/ ", Key: "key"}); err != nil || c.api != "http://host/base/api/v3" {
		t.Fatal(err)
	}
}
