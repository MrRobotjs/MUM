package main

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"
)

// requestFilters is which requests a list shows and in what order: a search,
// a media type, and the page after the last request read. It selects from
// media_requests r and request_titles t.
type requestFilters struct {
	where  string
	args   []any
	oldest bool
}

// requestTitleText is what a search for a title looks in.
const requestTitleText = "(t.title||char(10)||coalesce(t.artist,''))"

// requestFiltersFrom reads search=, media_type=, sort= and before=. searched
// is the SQL text a search looks in. A media type that comes with an ID names
// one title instead, which the caller reads. A refusal has been answered when
// it returns false.
func requestFiltersFrom(w http.ResponseWriter, query url.Values, searched string) (requestFilters, bool) {
	search, sort := strings.TrimSpace(query.Get("search")), query.Get("sort")
	if utf8.RuneCountInString(search) > 100 || sort != "" && sort != "newest" && sort != "oldest" {
		fail(w, 400, "INVALID_REQUEST", "Search for up to 100 characters, and sort by newest or oldest")
		return requestFilters{}, false
	}
	f := requestFilters{where: "1=1", oldest: sort == "oldest"}
	if raw := query.Get("before"); raw != "" {
		before, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || before < 1 {
			fail(w, 400, "INVALID_CURSOR", "Invalid page")
			return requestFilters{}, false
		}
		f.and(afterEntrySQL("media_requests", "r", f.oldest), before, before)
	}
	if kind := query.Get("media_type"); kind != "" && !query.Has("tmdb_id") && !query.Has("album_id") {
		if requestPermissionFor[kind] == "" {
			fail(w, 400, "INVALID_REQUEST", "Choose movies, shows or albums")
			return requestFilters{}, false
		}
		f.and("r.media_type=?", kind)
	}
	if search != "" {
		condition, args := containsText(searched, search)
		f.and(condition, args...)
	}
	return f, true
}

// afterEntrySQL matches the rows of alias that come after an entry of table in
// a list by when they were made, oldest or newest first. It takes the entry's
// ID twice. An entry that is gone meanwhile counts as made with its neighbour.
func afterEntrySQL(table, alias string, oldest bool) string {
	past, neighbour, order := "<", "<=", "DESC"
	if oldest {
		past, neighbour, order = ">", ">=", "ASC"
	}
	return "(" + alias + ".created_at," + alias + ".id)" + past + "((SELECT created_at FROM " + table + " WHERE id" + neighbour + "? ORDER BY id " + order + " LIMIT 1),?)"
}

// and narrows the list to requests that also meet a condition.
func (f *requestFilters) and(condition string, args ...any) {
	f.where += " AND " + condition
	f.args = append(f.args, args...)
}

// containsText is an SQL condition for text that contains what was searched
// for, as typed. SQLite ignores case for plain letters only, so accented ones
// are looked for in both cases.
func containsText(text, search string) (string, []any) {
	escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(search)
	conditions, args := []string{text + ` LIKE ? ESCAPE '\'`}, []any{"%" + escaped + "%"}
	if utf8.RuneCountInString(escaped) != len(escaped) {
		for _, other := range []string{strings.ToLower(escaped), strings.ToUpper(escaped)} {
			conditions, args = append(conditions, conditions[0]), append(args, "%"+other+"%")
		}
	}
	return "(" + strings.Join(conditions, " OR ") + ")", args
}
