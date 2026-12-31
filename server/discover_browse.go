package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// The Movies and TV Shows pages list everything TMDB has, sorted and
// filtered. Every parameter is checked here and the TMDB query is built
// from the checked values only.

var errInvalidBrowse = errors.New("invalid browse query")

// browseSorts maps a sort's name to TMDB's, per kind.
var browseSorts = map[string]map[string]string{
	"movie": {
		"popularity-desc": "popularity.desc", "popularity-asc": "popularity.asc",
		"release-desc": "primary_release_date.desc", "release-asc": "primary_release_date.asc",
		"rating-desc": "vote_average.desc", "rating-asc": "vote_average.asc",
		"title-asc": "original_title.asc", "title-desc": "original_title.desc",
	},
	"tv": {
		"popularity-desc": "popularity.desc", "popularity-asc": "popularity.asc",
		"release-desc": "first_air_date.desc", "release-asc": "first_air_date.asc",
		"rating-desc": "vote_average.desc", "rating-asc": "vote_average.asc",
		"title-asc": "original_name.asc", "title-desc": "original_name.desc",
	},
}

// tmdbPage reads a page number: 1 when missing, at most TMDB's 500.
func tmdbPage(raw string) (int, bool) {
	if raw == "" {
		return 1, true
	}
	page, err := strconv.Atoi(raw)
	return page, err == nil && page >= 1 && page <= 500
}

// browseQuery builds the TMDB discover query for one kind from the page's
// query.
func browseQuery(kind string, q url.Values) (url.Values, error) {
	sort := q.Get("sort")
	if sort == "" {
		sort = "popularity-desc"
	}
	sortBy, ok := browseSorts[kind][sort]
	page, pageOK := tmdbPage(q.Get("page"))
	if !ok || !pageOK {
		return nil, errInvalidBrowse
	}
	out := url.Values{"sort_by": {sortBy}, "page": {strconv.Itoa(page)}, "include_adult": {"false"}, "language": {tmdbLanguage}}
	if err := browseFilters(kind, q, out); err != nil {
		return nil, err
	}
	return out, nil
}

var (
	browseDate        = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`)
	browseLanguage    = regexp.MustCompile(`^[a-z]{2}$`)
	browseRegion      = regexp.MustCompile(`^[A-Z]{2}$`)
	browseRating      = regexp.MustCompile(`^[A-Za-z0-9+-]{1,8}$`)
	browseScore       = regexp.MustCompile(`^(10(\.0)?|[0-9](\.[0-9])?)$`)
	browseMaxIDs      = 20
	browseMaxStatuses = 6
	browseMaxRatings  = 30
)

// browseFilters adds the page's filters to a TMDB discover query. Ranges
// are checked to run low to high; lists are comma-separated IDs.
func browseFilters(kind string, q url.Values, out url.Values) error {
	dateKey := map[string]string{"movie": "primary_release_date", "tv": "first_air_date"}[kind]
	var dates [2]string
	for i, name := range []string{"from", "to"} {
		raw := q.Get(name)
		if raw == "" {
			continue
		}
		if _, err := time.Parse(time.DateOnly, raw); err != nil || !browseDate.MatchString(raw) {
			return errInvalidBrowse
		}
		dates[i] = raw
		out.Set(dateKey+[]string{".gte", ".lte"}[i], raw)
	}
	if dates[0] != "" && dates[1] != "" && dates[0] > dates[1] {
		return errInvalidBrowse
	}
	if raw := q.Get("studio"); raw != "" {
		ids, ok := browseIDs(raw, 1)
		if !ok || kind != "movie" {
			return errInvalidBrowse
		}
		out.Set("with_companies", ids[0])
	}
	for name, key := range map[string]string{"genres": "with_genres", "exclude_genres": "without_genres", "keywords": "with_keywords", "exclude_keywords": "without_keywords"} {
		if raw := q.Get(name); raw != "" {
			ids, ok := browseIDs(raw, browseMaxIDs)
			if !ok {
				return errInvalidBrowse
			}
			out.Set(key, strings.Join(ids, ","))
		}
	}
	switch q.Get("genre_match") {
	case "", "all":
	case "any":
		if genres := out.Get("with_genres"); genres != "" {
			out.Set("with_genres", strings.ReplaceAll(genres, ",", "|"))
		}
	default:
		return errInvalidBrowse
	}
	if raw := q.Get("status"); raw != "" {
		parts := strings.Split(raw, ",")
		if kind != "tv" || len(parts) > browseMaxStatuses {
			return errInvalidBrowse
		}
		for _, part := range parts {
			if len(part) != 1 || part[0] < '0' || part[0] > '5' {
				return errInvalidBrowse
			}
		}
		out.Set("with_status", strings.Join(parts, "|"))
	}
	if raw := q.Get("language"); raw != "" {
		codes, ok := browseCodes(raw, browseLanguage, browseMaxIDs)
		if !ok {
			return errInvalidBrowse
		}
		out.Set("with_original_language", strings.Join(codes, "|"))
	}
	if !browseAnime(q.Get("anime"), out) {
		return errInvalidBrowse
	}
	region, ok := browseRegionParam(q, "region", "US")
	if !ok {
		return errInvalidBrowse
	}
	watchRegion, ok := browseRegionParam(q, "watch_region", region)
	if !ok {
		return errInvalidBrowse
	}
	if raw := q.Get("rating"); raw != "" {
		codes, ok := browseCodes(raw, browseRating, browseMaxRatings)
		if !ok {
			return errInvalidBrowse
		}
		out.Set("certification", strings.Join(codes, "|"))
		out.Set("certification_country", region)
	}
	for _, r := range []struct {
		name, key string
		limit     int
	}{{"runtime", "with_runtime", 400}, {"votes", "vote_count", 1000000}} {
		low, high, ok := browseRange(q.Get(r.name+"_min"), q.Get(r.name+"_max"), func(raw string) (float64, bool) {
			n, err := strconv.Atoi(raw)
			return float64(n), err == nil && n >= 0 && n <= r.limit
		})
		if !ok {
			return errInvalidBrowse
		}
		setRange(out, r.key, low, high)
	}
	low, high, ok := browseRange(q.Get("score_min"), q.Get("score_max"), func(raw string) (float64, bool) {
		n, err := strconv.ParseFloat(raw, 64)
		return n, err == nil && browseScore.MatchString(raw)
	})
	if !ok {
		return errInvalidBrowse
	}
	setRange(out, "vote_average", low, high)
	if raw := q.Get("providers"); raw != "" {
		ids, ok := browseIDs(raw, browseMaxIDs)
		if !ok {
			return errInvalidBrowse
		}
		out.Set("with_watch_providers", strings.Join(ids, "|"))
		out.Set("watch_region", watchRegion)
	}
	return nil
}

// browseAnime shows only anime or hides it. TMDB has no genre for it: anime is
// animation made in Japanese, and TMDB's keyword for it stands in where that
// can't be asked for.
func browseAnime(raw string, out url.Values) bool {
	add := func(key, value string) {
		if has := out.Get(key); has != "" {
			value = has + "," + value
		}
		out.Set(key, value)
	}
	switch raw {
	case "":
	case "hide":
		add("without_keywords", strconv.Itoa(animeKeyword))
	case "only":
		languages := strings.Split(out.Get("with_original_language"), "|")
		// Animation can't be required beside genres of which one is enough.
		if languages[0] != "" && !slices.Contains(languages, animeLanguage) || strings.Contains(out.Get("with_genres"), "|") {
			add("with_keywords", strconv.Itoa(animeKeyword))
			break
		}
		out.Set("with_original_language", animeLanguage)
		if !slices.Contains(strings.Split(out.Get("with_genres"), ","), strconv.Itoa(animationGenre)) {
			add("with_genres", strconv.Itoa(animationGenre))
		}
	default:
		return false
	}
	return true
}

// browseCodes reads up to limit comma-separated codes, each matching pattern.
func browseCodes(raw string, pattern *regexp.Regexp, limit int) ([]string, bool) {
	codes := strings.Split(raw, ",")
	if len(codes) > limit {
		return nil, false
	}
	for _, code := range codes {
		if !pattern.MatchString(code) {
			return nil, false
		}
	}
	return codes, true
}

// browseRegionParam reads a country code, fallback when it is missing.
func browseRegionParam(q url.Values, name, fallback string) (string, bool) {
	region := q.Get(name)
	if region == "" {
		return fallback, true
	}
	return region, browseRegion.MatchString(region)
}

// browseIDs reads up to limit comma-separated TMDB IDs.
func browseIDs(raw string, limit int) ([]string, bool) {
	parts := strings.Split(raw, ",")
	if len(parts) > limit {
		return nil, false
	}
	for _, part := range parts {
		id, err := strconv.ParseInt(part, 10, 64)
		if err != nil || !validTMDBID(id) || strconv.FormatInt(id, 10) != part {
			return nil, false
		}
	}
	return parts, true
}

// browseRange reads an optional low and high bound, each checked by valid,
// with low at most high. Missing bounds stay empty.
func browseRange(low, high string, valid func(string) (float64, bool)) (string, string, bool) {
	var values [2]float64
	for i, raw := range []string{low, high} {
		if raw == "" {
			continue
		}
		n, ok := valid(raw)
		if !ok {
			return "", "", false
		}
		values[i] = n
	}
	if low != "" && high != "" && values[0] > values[1] {
		return "", "", false
	}
	return low, high, true
}

func setRange(out url.Values, key, low, high string) {
	if low != "" {
		out.Set(key+".gte", low)
	}
	if high != "" {
		out.Set(key+".lte", high)
	}
}

// discoverBrowse serves GET /api/discover/browse/{kind}.
func (a *App) discoverBrowse(w http.ResponseWriter, r *http.Request) {
	actor, session, ok := a.discoverPrincipal(w, r)
	if !ok {
		return
	}
	kind := r.PathValue("kind")
	if _, known := browseSorts[kind]; !known {
		fail(w, 404, "NOT_FOUND", "Only movies and TV shows can be browsed")
		return
	}
	query, err := browseQuery(kind, r.URL.Query())
	if err != nil {
		fail(w, 400, "INVALID_BROWSE", "Invalid sort, filter or page")
		return
	}
	body, err := a.tmdb.get(r.Context(), "/discover/"+kind, query, discoverListTTL)
	var titles []*discoverTitle
	pages := 1
	if err == nil {
		titles, pages, err = tmdbTitles(body, kind)
	}
	switch {
	case errors.Is(err, errTMDBOff):
		fail(w, 503, "TMDB_UNAVAILABLE", "Browsing needs TMDB, which isn't set up")
		return
	case err != nil:
		fail(w, 503, "TMDB_UNAVAILABLE", "TMDB can't be reached right now")
		return
	}
	if err := a.fillAvailability(r.Context(), actor, session, titles); err != nil {
		domainError(w, err)
		return
	}
	titles = visibleTitles(actor, titles)
	page, _ := strconv.Atoi(query.Get("page"))
	respond(w, 200, map[string]any{"source": "tmdb", "page": page, "total_pages": pages, "results": titles})
}

// The filter panel's choices come from TMDB and change rarely; searches
// change with what is typed.
const (
	browseLookupTTL = 24 * time.Hour
	browseSearchTTL = time.Hour
	browseFound     = 20
	// The US alone has over 200; past the limit the least shown are left out.
	browseMaxServices = 500
)

type browseChoice struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// browseLookup answers a filter-panel lookup: TMDB's answer read by read,
// or the usual TMDB failures.
func (a *App) browseLookup(w http.ResponseWriter, r *http.Request, session, path string, query url.Values, ttl time.Duration, key string, read func(body []byte, session string) (any, error)) {
	body, err := a.tmdb.get(r.Context(), path, query, ttl)
	var list any
	if err == nil {
		list, err = read(body, session)
	}
	switch {
	case errors.Is(err, errTMDBOff):
		fail(w, 503, "TMDB_UNAVAILABLE", "Filters need TMDB, which isn't set up")
	case err != nil:
		fail(w, 503, "TMDB_UNAVAILABLE", "TMDB can't be reached right now")
	default:
		respond(w, 200, map[string]any{key: list})
	}
}

// readChoices reads TMDB's {id, name} entries under field, at most limit.
func readChoices(body []byte, field string, limit int) ([]browseChoice, error) {
	var response map[string]json.RawMessage
	var entries []struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	}
	if json.Unmarshal(body, &response) != nil || json.Unmarshal(response[field], &entries) != nil {
		return nil, errTMDBUnavailable
	}
	list := []browseChoice{}
	for _, c := range entries {
		if name := clip(c.Name, 120); validTMDBID(c.ID) && name != "" && len(list) < limit {
			list = append(list, browseChoice{ID: c.ID, Name: name})
		}
	}
	return list, nil
}

func browseKind(w http.ResponseWriter, r *http.Request) (string, bool) {
	kind := r.PathValue("kind")
	if kind != "movie" && kind != "tv" {
		fail(w, 404, "NOT_FOUND", "Only movies and TV shows have filters")
		return "", false
	}
	return kind, true
}

// lookupRegion reads ?region=, US when missing.
func lookupRegion(w http.ResponseWriter, r *http.Request) (string, bool) {
	region := r.URL.Query().Get("region")
	if region == "" {
		return "US", true
	}
	if !browseRegion.MatchString(region) {
		fail(w, 400, "INVALID_REGION", "Invalid region")
		return "", false
	}
	return region, true
}

// discoverGenres serves GET /api/discover/genres/{kind}.
func (a *App) discoverGenres(w http.ResponseWriter, r *http.Request) {
	_, session, ok := a.discoverPrincipal(w, r)
	if !ok {
		return
	}
	kind, ok := browseKind(w, r)
	if !ok {
		return
	}
	a.browseLookup(w, r, session, "/genre/"+kind+"/list", url.Values{"language": {tmdbLanguage}}, browseLookupTTL, "genres", func(body []byte, _ string) (any, error) {
		return readChoices(body, "genres", 100)
	})
}

// discoverLanguages serves GET /api/discover/languages, by name.
func (a *App) discoverLanguages(w http.ResponseWriter, r *http.Request) {
	_, session, ok := a.discoverPrincipal(w, r)
	if !ok {
		return
	}
	a.browseLookup(w, r, session, "/configuration/languages", url.Values{}, browseLookupTTL, "languages", func(body []byte, _ string) (any, error) {
		var response []struct {
			Code string `json:"iso_639_1"`
			Name string `json:"english_name"`
		}
		if err := json.Unmarshal(body, &response); err != nil {
			return nil, errTMDBUnavailable
		}
		type language struct {
			Code string `json:"code"`
			Name string `json:"name"`
		}
		list := []language{}
		for _, l := range response {
			if name := clip(l.Name, 60); browseLanguage.MatchString(l.Code) && name != "" && len(list) < 300 {
				list = append(list, language{Code: l.Code, Name: name})
			}
		}
		slices.SortFunc(list, func(x, y language) int { return strings.Compare(x.Name, y.Name) })
		return list, nil
	})
}

// discoverRegions serves GET /api/discover/regions: the countries TMDB
// knows streaming services for, by name.
func (a *App) discoverRegions(w http.ResponseWriter, r *http.Request) {
	_, session, ok := a.discoverPrincipal(w, r)
	if !ok {
		return
	}
	a.browseLookup(w, r, session, "/watch/providers/regions", url.Values{"language": {tmdbLanguage}}, browseLookupTTL, "regions", func(body []byte, _ string) (any, error) {
		var response struct {
			Results []struct {
				Code string `json:"iso_3166_1"`
				Name string `json:"english_name"`
			} `json:"results"`
		}
		if err := json.Unmarshal(body, &response); err != nil {
			return nil, errTMDBUnavailable
		}
		type region struct {
			Code string `json:"code"`
			Name string `json:"name"`
		}
		list := []region{}
		for _, c := range response.Results {
			if name := clip(c.Name, 80); browseRegion.MatchString(c.Code) && name != "" && len(list) < 300 {
				list = append(list, region{Code: c.Code, Name: name})
			}
		}
		slices.SortFunc(list, func(x, y region) int { return strings.Compare(x.Name, y.Name) })
		return list, nil
	})
}

// discoverCertifications serves GET /api/discover/certifications/{kind}:
// the region's content ratings, mildest first.
func (a *App) discoverCertifications(w http.ResponseWriter, r *http.Request) {
	_, session, ok := a.discoverPrincipal(w, r)
	if !ok {
		return
	}
	kind, ok := browseKind(w, r)
	if !ok {
		return
	}
	region, ok := lookupRegion(w, r)
	if !ok {
		return
	}
	a.browseLookup(w, r, session, "/certification/"+kind+"/list", url.Values{}, browseLookupTTL, "certifications", func(body []byte, _ string) (any, error) {
		var response struct {
			Certifications map[string][]struct {
				Code  string `json:"certification"`
				Order int    `json:"order"`
			} `json:"certifications"`
		}
		if err := json.Unmarshal(body, &response); err != nil {
			return nil, errTMDBUnavailable
		}
		type rating struct {
			Code  string `json:"code"`
			Order int    `json:"order"`
		}
		list := []rating{}
		for _, c := range response.Certifications[region] {
			if browseRating.MatchString(c.Code) && len(list) < 30 {
				list = append(list, rating{Code: c.Code, Order: c.Order})
			}
		}
		slices.SortStableFunc(list, func(x, y rating) int { return cmp.Compare(x.Order, y.Order) })
		return list, nil
	})
}

// discoverProviders serves GET /api/discover/providers/{kind}: the
// streaming services in the region, the most shown first.
func (a *App) discoverProviders(w http.ResponseWriter, r *http.Request) {
	_, session, ok := a.discoverPrincipal(w, r)
	if !ok {
		return
	}
	kind, ok := browseKind(w, r)
	if !ok {
		return
	}
	region, ok := lookupRegion(w, r)
	if !ok {
		return
	}
	a.browseLookup(w, r, session, "/watch/providers/"+kind, url.Values{"watch_region": {region}, "language": {tmdbLanguage}}, browseLookupTTL, "providers", func(body []byte, session string) (any, error) {
		var response struct {
			Results []struct {
				ID         int64          `json:"provider_id"`
				Name       string         `json:"provider_name"`
				Logo       string         `json:"logo_path"`
				Priorities map[string]int `json:"display_priorities"`
			} `json:"results"`
		}
		if err := json.Unmarshal(body, &response); err != nil {
			return nil, errTMDBUnavailable
		}
		type provider struct {
			ID      int64   `json:"id"`
			Name    string  `json:"name"`
			LogoURL *string `json:"logo_url"`
			order   int
		}
		now := time.Now()
		list := []provider{}
		for _, p := range response.Results {
			if name := clip(p.Name, 80); validTMDBID(p.ID) && name != "" {
				order, listed := p.Priorities[region]
				if !listed {
					order = 1 << 20
				}
				list = append(list, provider{ID: p.ID, Name: name, LogoURL: a.discoverImageURL(session, tmdbImage(p.Logo, "w92"), now), order: order})
			}
		}
		slices.SortStableFunc(list, func(x, y provider) int { return cmp.Compare(x.order, y.order) })
		return list[:min(len(list), browseMaxServices)], nil
	})
}

// discoverFind serves GET /api/discover/companies and /keywords: TMDB's
// matches for what is typed.
func (a *App) discoverFind(path, key string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, session, ok := a.discoverPrincipal(w, r)
		if !ok {
			return
		}
		query := strings.TrimSpace(r.URL.Query().Get("query"))
		if query == "" || utf8.RuneCountInString(query) > 100 || !utf8.ValidString(query) {
			fail(w, 400, "INVALID_QUERY", "Type up to 100 characters to search")
			return
		}
		a.browseLookup(w, r, session, path, url.Values{"query": {query}, "page": {"1"}}, browseSearchTTL, key, func(body []byte, _ string) (any, error) {
			return readChoices(body, "results", browseFound)
		})
	}
}
