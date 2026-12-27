// Package tautulli reads the play history a Tautulli install recorded for a
// Plex server: it fetches a copy of Tautulli's database through its API and
// reads the plays out of such a copy, or out of a backup file. It never
// changes anything in Tautulli.
package tautulli

import (
	"archive/zip"
	"context"
	"database/sql"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// MaxDatabase bounds a database copy.
const MaxDatabase = 4 << 30

var (
	ErrAddress     = errors.New("not a usable Tautulli address or API key")
	ErrUnreachable = errors.New("Tautulli could not be reached")
	ErrKeyRefused  = errors.New("Tautulli refused the API key")
	ErrNoDownload  = errors.New("Tautulli did not provide its database")
	ErrTooLarge    = errors.New("the database is too large")
	ErrNotTautulli = errors.New("not a Tautulli database")
	ErrStorage     = errors.New("the database copy could not be saved")
)

const (
	sqliteHeader = "SQLite format 3\x00"
	zipHeader    = "PK\x03\x04" // Tautulli zips its backups
)

// ValidConnection checks the address, which may include the path Tautulli is
// served under, and the API key.
func ValidConnection(address, key string) error {
	u, err := url.Parse(address)
	if err != nil || u.Host == "" || u.Scheme != "http" && u.Scheme != "https" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || len(address) > 512 ||
		key == "" || len(key) > 128 || strings.ContainsFunc(key, func(r rune) bool { return r <= ' ' || r > '~' }) {
		return ErrAddress
	}
	return nil
}

// Download writes a copy of Tautulli's database to out. Tautulli leaves its
// saved Plex tokens out of the copy. The key is sent as a header, so it stays
// out of access logs, and never follows a redirect. Tautulli makes the copy
// before it answers; arriving is then called with the copy's size, 0 when it
// isn't told.
func Download(ctx context.Context, client *http.Client, address, key string, out io.Writer, arriving func(size int64)) error {
	if err := ValidConnection(address, key); err != nil {
		return err
	}
	copied := *client
	copied.Timeout = 0 // the context bounds a large copy
	copied.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(address, "/")+"/api/v2?cmd=download_database", nil)
	if err != nil {
		return ErrAddress
	}
	request.Header.Set("X-Api-Key", key)
	response, err := copied.Do(request)
	if err != nil {
		return ErrUnreachable
	}
	defer response.Body.Close()
	switch {
	case response.StatusCode == http.StatusUnauthorized:
		return ErrKeyRefused
	case response.StatusCode >= 300 && response.StatusCode < 400:
		return ErrUnreachable
	case response.StatusCode != http.StatusOK:
		return ErrNoDownload
	}
	arriving(max(0, response.ContentLength))
	return Save(response.Body, out)
}

// Save copies a database, or a zip file that may hold one, from in to out.
func Save(in io.Reader, out io.Writer) error {
	header := make([]byte, len(sqliteHeader))
	if _, err := io.ReadFull(in, header); err != nil || string(header) != sqliteHeader && !strings.HasPrefix(string(header), zipHeader) {
		if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
			return ErrUnreachable
		}
		return ErrNotTautulli
	}
	if _, err := out.Write(header); err != nil {
		return ErrStorage
	}
	target := &saver{out: out}
	n, err := io.Copy(target, io.LimitReader(in, MaxDatabase-int64(len(header))+1))
	switch {
	case target.failed:
		return ErrStorage
	case err != nil:
		return ErrUnreachable
	case n > MaxDatabase-int64(len(header)):
		return ErrTooLarge
	}
	return nil
}

// saver remembers whether writing, rather than reading, failed.
type saver struct {
	out    io.Writer
	failed bool
}

func (s *saver) Write(p []byte) (int, error) {
	n, err := s.out.Write(p)
	s.failed = err != nil
	return n, err
}

// Unpack replaces a zipped backup at path with the database inside it. Any
// other file stays as it is.
func Unpack(ctx context.Context, path string) error {
	header, err := readHeader(path)
	if err != nil {
		return ErrStorage
	}
	if header != zipHeader {
		return nil
	}
	unpacked := path + ".unpacked"
	if err := unpackDatabase(ctx, path, unpacked); err != nil {
		_ = os.Remove(unpacked)
		return err
	}
	if err := os.Rename(unpacked, path); err != nil {
		_ = os.Remove(unpacked)
		return ErrStorage
	}
	return nil
}

func readHeader(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	header := make([]byte, len(zipHeader))
	_, err = io.ReadFull(file, header)
	return string(header), err
}

func unpackDatabase(ctx context.Context, from, to string) error {
	archive, err := zip.OpenReader(from)
	if err != nil {
		return ErrNotTautulli
	}
	defer archive.Close()
	i := slices.IndexFunc(archive.File, func(f *zip.File) bool { return strings.HasSuffix(strings.ToLower(f.Name), ".db") })
	if i < 0 {
		return ErrNotTautulli
	}
	in, err := archive.File[i].Open()
	if err != nil {
		return ErrNotTautulli
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return ErrStorage
	}
	err = Save(contextReader{ctx, in}, out)
	if closed := out.Close(); err == nil && closed != nil {
		return ErrStorage
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if errors.Is(err, ErrUnreachable) { // The zip file is damaged.
		return ErrNotTautulli
	}
	return err
}

// contextReader stops reading when its context ends.
type contextReader struct {
	ctx context.Context
	in  io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.in.Read(p)
}

// Database is an opened copy. The file comes from outside, so it is read
// without trusting its schema, and every value is checked.
type Database struct {
	db      *sql.DB
	columns map[string][]string // of each table that is there
}

// Open opens a copy read-only.
func Open(ctx context.Context, path string) (*Database, error) {
	path = filepath.ToSlash(path)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path // A Windows drive path in a file URI.
	}
	options := url.Values{"mode": {"ro"}, "immutable": {"1"}, "_pragma": {"trusted_schema(OFF)", "query_only(ON)", "cell_size_check(ON)", "temp_store(MEMORY)", "cache_size(-8000)"}}
	db, err := sql.Open("sqlite", (&url.URL{Scheme: "file", Path: path, RawQuery: options.Encode()}).String())
	if err != nil {
		return nil, ErrNotTautulli
	}
	db.SetMaxOpenConns(1)
	d := &Database{db: db, columns: map[string][]string{}}
	for _, table := range []string{"session_history", "session_history_metadata", "session_history_media_info", "users", "library_sections"} {
		columns, err := d.readColumns(ctx, table)
		if err != nil {
			db.Close()
			return nil, err
		}
		d.columns[table] = columns
	}
	for table, needed := range map[string][]string{
		"session_history":          {"id", "started", "stopped", "user_id", "rating_key", "media_type"},
		"session_history_metadata": {"id", "title"},
		"users":                    {"user_id", "is_admin"},
		"library_sections":         {"server_id"},
	} {
		for _, column := range needed {
			if !slices.Contains(d.columns[table], column) {
				db.Close()
				return nil, ErrNotTautulli
			}
		}
	}
	return d, nil
}

func (d *Database) Close() error { return d.db.Close() }

func (d *Database) readColumns(ctx context.Context, table string) ([]string, error) {
	rows, err := d.db.QueryContext(ctx, `SELECT p.name FROM sqlite_master m JOIN pragma_table_info(m.name) p WHERE m.type='table' AND m.name=? AND m.sql NOT LIKE 'CREATE VIRTUAL%' LIMIT 500`, table)
	if err != nil {
		return nil, d.failure(ctx)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, d.failure(ctx)
		}
		out = append(out, name)
	}
	if rows.Err() != nil {
		return nil, d.failure(ctx)
	}
	return out, nil
}

// failure is why a read ended: MUM stopping, or a file that can't be read.
func (d *Database) failure(ctx context.Context) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return ErrNotTautulli
}

// Total is about how many plays Plays will visit: it also counts those with
// impossible times.
func (d *Database) Total(ctx context.Context) (int64, error) {
	column := "id"
	if slices.Contains(d.columns["session_history"], "reference_id") {
		column = "coalesce(reference_id,id)"
	}
	var total int64
	if err := d.db.QueryRowContext(ctx, "SELECT count(DISTINCT "+column+") FROM session_history").Scan(&total); err != nil {
		return 0, d.failure(ctx)
	}
	return total, nil
}

// Servers are the identifiers of the Plex servers this Tautulli has followed.
func (d *Database) Servers(ctx context.Context) ([]string, error) {
	rows, err := d.db.QueryContext(ctx, `SELECT DISTINCT substr(CAST(server_id AS TEXT),1,128) FROM library_sections WHERE server_id IS NOT NULL AND server_id<>'' LIMIT 100`)
	if err != nil {
		return nil, d.failure(ctx)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, d.failure(ctx)
		}
		out = append(out, id)
	}
	if rows.Err() != nil {
		return nil, d.failure(ctx)
	}
	return out, nil
}

// Piece is one uninterrupted stretch of a play.
type Piece struct {
	Start, Stop time.Time
	Paused      time.Duration
}

// Watched is the time it played.
func (p Piece) Watched() time.Duration { return max(0, p.Stop.Sub(p.Start)-p.Paused) }

// Play is one play with every time it was resumed, as Tautulli's own history
// groups them. Unknown values are empty; Position and Duration are 0.
type Play struct {
	Started  time.Time // of the first piece
	User     string    // the Plex account ID
	Owner    bool      // the Plex server's owner
	Pieces   []Piece
	Type     string
	Item     string
	Parent   string // the show of an episode, the album of a track
	Section  string
	Title    string
	Season   string // or album
	Show     string // or artist
	Thumb    string // the poster, of PosterItem
	Position time.Duration
	Duration time.Duration

	PosterItem       string
	Product          string
	Player           string
	Platform         string
	IP               string
	Method           string // direct_play, direct_stream or transcode
	SourceResolution string
	StreamResolution string
}

// maxPiece is the longest believable stretch; a longer one is a play whose
// end Tautulli missed.
const maxPiece = 7 * 24 * time.Hour

// Plays calls visit with each play, oldest first, and returns how many
// stretches were left out because their times make no sense. It stops at the
// first error visit returns.
func (d *Database) Plays(ctx context.Context, now time.Time, visit func(Play) error) (skipped int, err error) {
	number := func(table, alias, column string) string {
		if !slices.Contains(d.columns[table], column) {
			return "0"
		}
		return "coalesce(CAST(" + alias + "." + column + " AS INTEGER),0)"
	}
	text := func(table, alias, column string) string {
		if !slices.Contains(d.columns[table], column) {
			return "''"
		}
		return "coalesce(substr(CAST(" + alias + "." + column + " AS TEXT),1,1025),'')"
	}
	h := func(c string) string { return text("session_history", "h", c) }
	m := func(c string) string { return text("session_history_metadata", "m", c) }
	i := func(c string) string { return text("session_history_media_info", "i", c) }
	reference := "h.id"
	if slices.Contains(d.columns["session_history"], "reference_id") {
		reference = "coalesce(h.reference_id,h.id)"
	}
	media := ""
	if len(d.columns["session_history_media_info"]) > 0 {
		media = " LEFT JOIN session_history_media_info i ON i.id=h.id"
	}
	rows, err := d.db.QueryContext(ctx, `SELECT CAST(`+reference+` AS INTEGER),`+number("session_history", "h", "started")+`,`+number("session_history", "h", "stopped")+`,`+number("session_history", "h", "paused_counter")+`,
	 `+h("user_id")+`,EXISTS(SELECT 1 FROM users u WHERE u.user_id=h.user_id AND u.is_admin=1),`+number("session_history", "h", "live")+`,`+h("media_type")+`,`+h("rating_key")+`,`+h("parent_rating_key")+`,`+h("grandparent_rating_key")+`,`+h("section_id")+`,
	 `+m("title")+`,`+m("parent_title")+`,`+m("grandparent_title")+`,`+m("thumb")+`,`+m("parent_thumb")+`,`+m("grandparent_thumb")+`,`+number("session_history", "h", "view_offset")+`,`+number("session_history_metadata", "m", "duration")+`,
	 `+h("product")+`,`+h("player")+`,`+h("platform")+`,`+h("ip_address")+`,`+i("transcode_decision")+`,`+i("video_full_resolution")+`,`+i("stream_video_full_resolution")+`
	 FROM session_history h LEFT JOIN session_history_metadata m ON m.id=h.id`+media+` ORDER BY 1,h.id`)
	if err != nil {
		return 0, d.failure(ctx)
	}
	defer rows.Close()
	var play Play
	var open bool
	var group int64
	for rows.Next() {
		var ref, started, stopped, paused, live, offset, duration int64
		var owner bool
		var user, kind, item, parentKey, grandparentKey, section, title, parentTitle, grandparentTitle, thumb, parentThumb, grandparentThumb string
		var product, player, platform, ip, decision, source, stream string
		if err := rows.Scan(&ref, &started, &stopped, &paused, &user, &owner, &live, &kind, &item, &parentKey, &grandparentKey, &section, &title, &parentTitle, &grandparentTitle, &thumb, &parentThumb, &grandparentThumb, &offset, &duration,
			&product, &player, &platform, &ip, &decision, &source, &stream); err != nil {
			return skipped, d.failure(ctx)
		}
		if open && ref != group {
			if err := visit(play); err != nil {
				return skipped, err
			}
			open = false
		}
		// 2009 is before Plex existed as a server of its own.
		if started < 1230768000 || started > now.Add(24*time.Hour).Unix() || stopped < started || stopped-started > int64(maxPiece/time.Second) || user == "" || len(user) > 64 {
			skipped++
			continue
		}
		piece := Piece{Start: time.Unix(started, 0).UTC(), Stop: time.Unix(stopped, 0).UTC(), Paused: time.Duration(min(max(paused, 0), stopped-started)) * time.Second}
		if open && play.User == user {
			play.Pieces = append(play.Pieces, piece)
			if milliseconds(offset) > 0 {
				play.Position = milliseconds(offset)
			}
			continue
		}
		if open {
			if err := visit(play); err != nil {
				return skipped, err
			}
		}
		play = Play{Started: piece.Start, User: user, Owner: owner, Pieces: []Piece{piece}, Type: label(strings.ToLower(kind), 32), Item: ratingKey(item), Section: ratingKey(section),
			Title: label(title, 1024), Season: label(parentTitle, 1024), Show: label(grandparentTitle, 1024), Position: milliseconds(offset), Duration: milliseconds(duration),
			Product: label(product, 128), Player: label(player, 256), Platform: label(platform, 64), IP: address(ip), Method: method(decision), SourceResolution: resolution(source), StreamResolution: resolution(stream)}
		play.PosterItem, play.Thumb = play.Item, thumb
		switch play.Type {
		case "episode":
			play.Parent = ratingKey(grandparentKey)
			if grandparentThumb != "" {
				play.PosterItem, play.Thumb = play.Parent, grandparentThumb
			}
		case "track":
			play.Parent = ratingKey(parentKey)
			if parentThumb != "" {
				play.PosterItem, play.Thumb = play.Parent, parentThumb
			}
		}
		if live == 1 {
			// A broadcast's item only exists while it plays.
			play.Item, play.Parent, play.PosterItem, play.Thumb = "", "", "", ""
		}
		group, open = ref, true
	}
	if rows.Err() != nil {
		return skipped, d.failure(ctx)
	}
	if open {
		return skipped, visit(play)
	}
	return skipped, nil
}

func milliseconds(v int64) time.Duration {
	if v < 0 || v > int64(maxPiece/time.Millisecond) {
		return 0
	}
	return time.Duration(v) * time.Millisecond
}

func label(value string, limit int) string {
	value = strings.TrimSpace(value)
	if len(value) > limit || strings.ContainsFunc(value, func(r rune) bool { return r < ' ' || r == 0x7f || r == '\uFFFD' }) {
		return ""
	}
	return value
}

func ratingKey(value string) string {
	if n, err := strconv.ParseInt(value, 10, 64); err != nil || n < 1 || strconv.FormatInt(n, 10) != value {
		return ""
	}
	return value
}

func address(value string) string {
	if ip := net.ParseIP(value); ip != nil {
		return ip.String()
	}
	return ""
}

func method(decision string) string {
	switch strings.ToLower(decision) {
	case "direct play":
		return "direct_play"
	case "copy":
		return "direct_stream"
	case "transcode":
		return "transcode"
	}
	return ""
}

// resolution writes a video resolution as MUM does: 1080p, 4K, SD.
func resolution(value string) string {
	switch value = strings.ToLower(strings.TrimSpace(value)); value {
	case "sd", "2k", "4k":
		return strings.ToUpper(value)
	}
	if n := strings.TrimRight(value, "pi"); n != "" && len(value) == len(n)+1 {
		return value
	}
	return ""
}
