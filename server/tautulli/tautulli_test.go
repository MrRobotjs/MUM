package tautulli

import (
	"archive/zip"
	"bytes"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeDatabase(t *testing.T, statements ...string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "tautulli #1.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, statement := range statements {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(statement, err)
		}
	}
	return path
}

// An early database: no groups, pauses, players or stream details.
var early = []string{
	`CREATE TABLE session_history(id INTEGER PRIMARY KEY,started INTEGER,stopped INTEGER,rating_key INTEGER,user_id INTEGER,media_type TEXT)`,
	`CREATE TABLE session_history_metadata(id INTEGER PRIMARY KEY,title TEXT)`,
	`CREATE TABLE users(user_id INTEGER,is_admin INTEGER)`,
	`CREATE TABLE library_sections(server_id TEXT)`,
}

func readPlays(t *testing.T, path string, now time.Time) ([]Play, int) {
	t.Helper()
	d, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	var plays []Play
	skipped, err := d.Plays(t.Context(), now, func(p Play) error { plays = append(plays, p); return nil })
	if err != nil {
		t.Fatal(err)
	}
	return plays, skipped
}

func TestReadsADatabaseWithoutLaterColumns(t *testing.T) {
	path := writeDatabase(t, append(early,
		`INSERT INTO users VALUES(9001,1)`,
		`INSERT INTO session_history VALUES(1,1700000000,1700000600,12,9001,'Movie'),(2,1700001000,1700001300,'../etc',42,'episode')`,
		`INSERT INTO session_history_metadata VALUES(1,'A Film'),(2,'Line'||char(10)||'break')`)...)
	plays, skipped := readPlays(t, path, time.Unix(1700100000, 0))
	if skipped != 0 || len(plays) != 2 {
		t.Fatal(skipped, plays)
	}
	if p := plays[0]; !p.Owner || p.Type != "movie" || p.Item != "12" || p.Title != "A Film" || p.Pieces[0].Watched() != 10*time.Minute || p.Method != "" || p.IP != "" {
		t.Fatalf("%+v", p)
	}
	// Values that can't be right are left empty.
	if p := plays[1]; p.Owner || p.Item != "" || p.Title != "" {
		t.Fatalf("%+v", p)
	}
}

func TestLeavesOutImpossibleTimes(t *testing.T) {
	path := writeDatabase(t, append(early, `INSERT INTO session_history VALUES
	 (1,0,1700000600,12,42,'movie'),(2,1700000600,1700000000,12,42,'movie'),(3,1700000000,1701000000,12,42,'movie'),(4,1800000000,1800000100,12,42,'movie'),(5,1700000000,1700000000,12,42,'movie'),(6,1700000000,1700000100,12,NULL,'movie')`)...)
	if plays, skipped := readPlays(t, path, time.Unix(1700100000, 0)); len(plays) != 1 || skipped != 5 {
		t.Fatal(skipped, plays)
	}
}

func TestRefusesOtherDatabases(t *testing.T) {
	missing := append([]string{}, early[1:]...)
	view := append(missing, `CREATE VIEW session_history AS SELECT 1 id,1 started,1 stopped,1 user_id,1 rating_key,'movie' media_type`)
	for _, statements := range [][]string{{`CREATE TABLE other(id)`}, missing, view} {
		if d, err := Open(t.Context(), writeDatabase(t, statements...)); !errors.Is(err, ErrNotTautulli) {
			t.Fatal(d, err)
		}
	}
}

func TestSaveKeepsWhatItReads(t *testing.T) {
	content := sqliteHeader + strings.Repeat("page", 5000)
	var out bytes.Buffer
	if err := Save(strings.NewReader(content), &out); err != nil || out.String() != content {
		t.Fatal(err, out.Len())
	}
	for _, other := range []string{"", "SQLite", strings.Repeat("x", 100)} {
		if err := Save(strings.NewReader(other), &out); !errors.Is(err, ErrNotTautulli) {
			t.Fatal(other, err)
		}
	}
}

func TestUnpacksAZippedBackup(t *testing.T) {
	database, err := os.ReadFile(writeDatabase(t, early...))
	if err != nil {
		t.Fatal(err)
	}
	pack := func(name string, content []byte) string {
		var packed bytes.Buffer
		w := zip.NewWriter(&packed)
		entry, _ := w.Create(name)
		_, _ = entry.Write(content)
		_ = w.Close()
		path := filepath.Join(t.TempDir(), "copy.db")
		var saved bytes.Buffer
		if err := Save(&packed, &saved); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, saved.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	path := pack("tautulli.db", database)
	for range 2 { // unpacked once, then left alone
		if err := Unpack(t.Context(), path); err != nil {
			t.Fatal(err)
		}
	}
	d, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	d.Close()
	for name, content := range map[string][]byte{"readme.txt": database, "tautulli.db": []byte("not a database, whatever its name")} {
		path := pack(name, content)
		if err := Unpack(t.Context(), path); !errors.Is(err, ErrNotTautulli) {
			t.Fatal(name, err)
		}
		if left, _ := os.ReadDir(filepath.Dir(path)); len(left) != 1 {
			t.Fatal("a file was left behind")
		}
	}
	damaged := filepath.Join(t.TempDir(), "copy.db")
	_ = os.WriteFile(damaged, []byte(zipHeader+"and nothing else"), 0o600)
	if err := Unpack(t.Context(), damaged); !errors.Is(err, ErrNotTautulli) {
		t.Fatal(err)
	}
}

func TestResolution(t *testing.T) {
	for value, want := range map[string]string{"1080p": "1080p", "480i": "480i", "4k": "4K", "SD": "SD", "": "", "1080": "", "p": ""} {
		if got := resolution(value); got != want {
			t.Errorf("%q: %q", value, got)
		}
	}
}
