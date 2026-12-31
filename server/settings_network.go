package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The Network settings page: how MUM is reached. The public address and the
// websites that may show MUM in a frame are in the database and apply at once.
// The rest is in mum-config.json and is read when MUM starts, so the answer
// names what still waits for a restart.

// startupSettings is what MUM started with and where the next start reads
// its settings from.
type startupSettings struct {
	path    string
	getenv  func(string) string
	flags   runtimeFlags
	running runtimeConfig
	level   *slog.LevelVar
	mu      sync.Mutex // one change of the file at a time
}

func defaultStartupSettings(dataDir string) *startupSettings {
	return &startupSettings{path: dataDir + "/" + runtimeConfigFile, getenv: func(string) string { return "" }, running: defaultRuntimeConfig(), level: new(slog.LevelVar)}
}

// inDocker reports whether MUM runs from its Docker image, which sets the marker.
func inDocker(getenv func(string) string) bool { return getenv("MUM_DOCKER") == "true" }

// saved is what the next start would use, including edits made by hand.
func (s *startupSettings) saved() (runtimeConfigJSON, runtimeConfig, error) {
	file, err := readRuntimeConfigFile(s.path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return file, runtimeConfig{}, err
	}
	config, err := resolveRuntimeConfig(s.path, file, s.getenv, s.flags)
	return file, config, err
}

func (s *startupSettings) logLevel() (string, *string) {
	level := strings.ToLower(s.level.Level().String())
	return level, fixedBy(s.running.Fixed.LogLevel)
}

func fixedBy(source string) *string {
	if source == "" {
		return nil
	}
	return &source
}

// framePolicy holds the headers that decide which websites may show MUM
// inside a frame, where a visitor could be tricked into clicking it.
type framePolicy struct{ sites []string }

func newFramePolicy(sites []string) *framePolicy { return &framePolicy{sites: sites} }

func (p *framePolicy) apply(header http.Header) {
	if len(p.sites) == 0 {
		header.Set("Content-Security-Policy", "frame-ancestors 'none'")
		// Older browsers only know this one. It can't name websites.
		header.Set("X-Frame-Options", "DENY")
		return
	}
	header.Set("Content-Security-Policy", "frame-ancestors "+strings.Join(p.sites, " "))
}

func (a *App) frameSites(ctx context.Context) []string {
	sites := []string{}
	if json.Unmarshal([]byte(a.setting(ctx, "FRAME_SITES", "[]")), &sites) != nil || sites == nil {
		return []string{}
	}
	return sites
}

const maxFrameSites = 20

var frameHost = regexp.MustCompile(`^[a-z0-9]([a-z0-9.-]*[a-z0-9])?$`)

// parseFrameSites accepts plain http:// and https:// addresses. Each is put
// together again from its checked parts, so nothing else reaches the header.
func parseFrameSites(values []string) ([]string, bool) {
	sites := []string{}
	for _, value := range values {
		u, err := url.Parse(strings.TrimSpace(value))
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
			return nil, false
		}
		host := strings.ToLower(u.Hostname())
		if len(host) > 253 || !frameHost.MatchString(host) {
			return nil, false
		}
		site := u.Scheme + "://" + host
		if port := u.Port(); port != "" {
			if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
				return nil, false
			}
			site += ":" + port
		}
		if !slices.Contains(sites, site) {
			sites = append(sites, site)
		}
	}
	return sites, len(sites) <= maxFrameSites
}

// listenProblem reports why MUM couldn't start on an address, before it is
// saved. The parts MUM uses itself right now can't be tried.
func listenProblem(running, wanted string) error {
	runningHost, runningPort, err := net.SplitHostPort(running)
	if err != nil {
		return err
	}
	host, port, err := net.SplitHostPort(wanted)
	if err != nil {
		return err
	}
	if port == runningPort {
		if host == runningHost {
			return nil
		}
		port = "0"
	} else if portAnswers(host, port) {
		return errors.New("another program answers on this port")
	}
	listener, err := net.Listen("tcp", net.JoinHostPort(host, port))
	if err != nil {
		return err
	}
	return listener.Close()
}

// portAnswers reports whether a program already answers on a port. Windows
// lets two programs share one when only one of them names an exact address.
func portAnswers(host, port string) bool {
	if addr, err := netip.ParseAddr(host); host == "" || err == nil && addr.IsUnspecified() {
		host = "127.0.0.1"
	}
	connection, err := net.DialTimeout("tcp", net.JoinHostPort(host, port), 500*time.Millisecond)
	if err != nil {
		return false
	}
	_ = connection.Close()
	return true
}

type networkFixed struct {
	Listen         *string `json:"listen"`
	TrustedProxies *string `json:"trusted_proxies"`
	SecureCookies  *string `json:"secure_cookies"`
}

type networkState struct {
	PublicAddress  string       `json:"public_address"`
	Listen         string       `json:"listen"`
	RunningListen  string       `json:"running_listen"`
	TrustedProxies []string     `json:"trusted_proxies"`
	SecureCookies  bool         `json:"secure_cookies"`
	OpenBrowser    bool         `json:"open_browser"`
	FrameSites     []string     `json:"frame_sites"`
	HTTPSDetected  bool         `json:"https_detected"`
	ConnectedFrom  string       `json:"connected_from"`
	ProxyTrust     string       `json:"proxy_trust"`
	Docker         bool         `json:"docker"`
	FixedBy        networkFixed `json:"fixed_by"`
	RestartNeeded  []string     `json:"restart_needed"`
}

// proxyTrust reports the address this visit came from and whether MUM trusts it
// as a reverse proxy: yes, after_restart or no.
func (a *App) proxyTrust(r *http.Request, saved runtimeConfig) (address, trust string) {
	from, ok := connectedFrom(r)
	switch {
	case !ok:
		return "", "no"
	case a.trustedProxy(from):
		return from.String(), "yes"
	case listsProxy(saved.TrustedProxies, from):
		return from.String(), "after_restart"
	}
	return from.String(), "no"
}

func (a *App) networkState(r *http.Request, saved runtimeConfig) networkState {
	ctx := r.Context()
	from, trust := a.proxyTrust(r, saved)
	return networkState{PublicAddress: a.publicAddress(ctx), Listen: saved.Listen, RunningListen: a.startup.running.Listen, TrustedProxies: proxyTexts(saved.TrustedProxies), SecureCookies: saved.SecureCookies,
		OpenBrowser: saved.OpenBrowser, FrameSites: a.frameSites(ctx), HTTPSDetected: requestHTTPS(r), ConnectedFrom: from, ProxyTrust: trust, Docker: inDocker(a.startup.getenv),
		FixedBy:       networkFixed{Listen: fixedBy(saved.Fixed.Listen), TrustedProxies: fixedBy(saved.Fixed.TrustedProxies), SecureCookies: fixedBy(saved.Fixed.SecureCookies)},
		RestartNeeded: restartFields(a.startup.running, saved)}
}

// configFileInvalid answers when someone left a mistake in the file by hand.
// MUM wouldn't start with it, and saving would drop what they wrote.
func configFileInvalid(w http.ResponseWriter) {
	fail(w, 409, "CONFIG_FILE_INVALID", runtimeConfigFile+" in MUM's data folder has a mistake. Correct it before MUM restarts, or it won't start.")
}

func (a *App) networkSettings(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r, "system_settings"); !ok {
		return
	}
	_, saved, err := a.startup.saved()
	if err != nil {
		configFileInvalid(w)
		return
	}
	respond(w, 200, a.networkState(r, saved))
}

func (a *App) saveNetworkSettings(w http.ResponseWriter, r *http.Request) {
	p, ok := a.require(w, r, "system_settings")
	if !ok {
		return
	}
	var input struct {
		Public  *string   `json:"public_address"`
		Listen  *string   `json:"listen"`
		Proxies *[]string `json:"trusted_proxies"`
		Secure  *bool     `json:"secure_cookies"`
		Open    *bool     `json:"open_browser"`
		Frames  *[]string `json:"frame_sites"`
	}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	if input.Public == nil || input.Listen == nil || input.Proxies == nil || input.Secure == nil || input.Open == nil || input.Frames == nil {
		fail(w, 400, "INVALID_SETTINGS", "Send public_address, listen, trusted_proxies, secure_cookies, open_browser and frame_sites")
		return
	}
	public := strings.TrimRight(strings.TrimSpace(*input.Public), "/")
	if code, message, valid := validPublicAddress(public); !valid {
		fail(w, 400, code, message)
		return
	}
	sites, valid := parseFrameSites(*input.Frames)
	if !valid {
		fail(w, 400, "INVALID_FRAME_SITES", "Use up to 20 website addresses without a path, such as https://dashboard.example.com")
		return
	}
	if err := validListen(*input.Listen); err != nil || strings.HasSuffix(*input.Listen, ":0") {
		fail(w, 400, "INVALID_LISTEN", "Use an IP address and a port from 1 to 65535, such as 0.0.0.0:5699")
		return
	}
	proxies, err := parseTrustedProxies(*input.Proxies)
	if err != nil {
		fail(w, 400, "INVALID_PROXIES", "Use IP addresses or ranges for trusted proxies, such as 127.0.0.1 or 172.16.0.0/12")
		return
	}
	a.startup.mu.Lock()
	defer a.startup.mu.Unlock()
	file, saved, err := a.startup.saved()
	if err != nil {
		configFileInvalid(w)
		return
	}
	listenChanged, proxiesChanged, secureChanged := *input.Listen != saved.Listen, !slices.Equal(proxies, saved.TrustedProxies), *input.Secure != saved.SecureCookies
	if listenChanged && saved.Fixed.Listen != "" || proxiesChanged && saved.Fixed.TrustedProxies != "" || secureChanged && saved.Fixed.SecureCookies != "" {
		fail(w, 409, "SETTING_FIXED", "This is set where MUM is started, so it can't be changed here")
		return
	}
	if listenChanged && listenProblem(a.startup.running.Listen, *input.Listen) != nil {
		fail(w, 409, "ADDRESS_UNAVAILABLE", "MUM can't use this address and port. Another program may be using the port.")
		return
	}
	texts := proxyTexts(proxies)
	encodedSites, _ := json.Marshal(sites)
	err = a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := sessionPermission(r.Context(), tx, p.UUID, bearer(r), "system_settings"); err != nil {
			return err
		}
		if err := putSetting(r.Context(), tx, "APP_BASE_URL", public); err != nil {
			return err
		}
		if err := putSetting(r.Context(), tx, "FRAME_SITES", string(encodedSites)); err != nil {
			return err
		}
		details, _ := json.Marshal(map[string]any{"public_address": public, "listen": *input.Listen, "trusted_proxies": texts, "secure_cookies": *input.Secure, "open_browser": *input.Open, "frame_sites": sites})
		_, err := tx.ExecContext(r.Context(), "INSERT INTO audit_events(actor_uuid,action,details,occurred_at) VALUES(?,'settings.network.save',?,?)", p.UUID, string(details), utcTimestamp(time.Now()))
		return err
	})
	if err != nil {
		domainError(w, err)
		return
	}
	a.framePolicy.Store(newFramePolicy(sites))
	if listenChanged || proxiesChanged || secureChanged || *input.Open != saved.OpenBrowser {
		if listenChanged {
			file.Listen = input.Listen
		}
		if proxiesChanged {
			file.TrustedProxies = texts
		}
		if secureChanged {
			file.SecureCookies = input.Secure
		}
		file.OpenBrowser = input.Open
		if err := writeRuntimeConfigFile(a.startup.path, file); err != nil {
			a.logger.Error("Could not write the settings file")
			fail(w, 500, "CONFIG_NOT_SAVED", "The public address and allowed websites were saved, but MUM couldn't write "+runtimeConfigFile+" in its data folder")
			return
		}
		if _, saved, err = a.startup.saved(); err != nil {
			configFileInvalid(w)
			return
		}
	}
	respond(w, 200, a.networkState(r, saved))
}

// saveLogLevel changes how much MUM writes to its window or the Docker log,
// at once and for the next start.
func (a *App) saveLogLevel(w http.ResponseWriter, r *http.Request) {
	p, ok := a.require(w, r, "system_settings")
	if !ok {
		return
	}
	var input struct {
		Level string `json:"log_level"`
	}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	level, err := parseLogLevel(input.Level)
	if err != nil || input.Level != strings.ToLower(level.String()) {
		fail(w, 400, "INVALID_LOG_LEVEL", "Use debug, info, warn or error")
		return
	}
	a.startup.mu.Lock()
	defer a.startup.mu.Unlock()
	file, saved, err := a.startup.saved()
	if err != nil {
		configFileInvalid(w)
		return
	}
	if saved.Fixed.LogLevel != "" {
		fail(w, 409, "SETTING_FIXED", "This is set where MUM is started, so it can't be changed here")
		return
	}
	err = a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := sessionPermission(r.Context(), tx, p.UUID, bearer(r), "system_settings"); err != nil {
			return err
		}
		details, _ := json.Marshal(map[string]any{"log_level": input.Level})
		_, err := tx.ExecContext(r.Context(), "INSERT INTO audit_events(actor_uuid,action,details,occurred_at) VALUES(?,'settings.log_level.save',?,?)", p.UUID, string(details), utcTimestamp(time.Now()))
		return err
	})
	if err != nil {
		domainError(w, err)
		return
	}
	file.LogLevel = &input.Level
	if err := writeRuntimeConfigFile(a.startup.path, file); err != nil {
		a.logger.Error("Could not write the settings file")
		fail(w, 500, "CONFIG_NOT_SAVED", "MUM couldn't write "+runtimeConfigFile+" in its data folder")
		return
	}
	a.startup.level.Set(level)
	respond(w, 200, map[string]any{"log_level": input.Level})
}
