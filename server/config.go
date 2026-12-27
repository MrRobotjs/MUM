package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// Settings MUM reads when it starts. Precedence: command-line flag >
// environment variable > <data dir>/mum-config.json > default. The file is
// created with the defaults on first run. The Network and Info settings pages
// change it, and it can be edited by hand to get back in after a mistake.
const runtimeConfigFile = "mum-config.json"

type runtimeConfig struct {
	Listen         string
	SecureCookies  bool
	TrustedProxies []netip.Prefix
	OpenBrowser    bool
	LogLevel       string
	Fixed          runtimeFixed
}

// runtimeFixed names what sets a value outside the file, such as MUM_LISTEN
// or --listen. It is empty when the file decides.
type runtimeFixed struct{ Listen, SecureCookies, TrustedProxies, LogLevel string }

// runtimeFlags holds values given explicitly on the command line (nil = not given).
type runtimeFlags struct {
	Listen         *string
	SecureCookies  *bool
	TrustedProxies *string
	LogLevel       *string
}

type runtimeConfigJSON struct {
	Listen         *string  `json:"listen,omitempty"`
	SecureCookies  *bool    `json:"secure_cookies,omitempty"`
	TrustedProxies []string `json:"trusted_proxies"`
	OpenBrowser    *bool    `json:"open_browser,omitempty"`
	LogLevel       *string  `json:"log_level,omitempty"`
}

func validListen(value string) error {
	host, port, err := net.SplitHostPort(value)
	if err != nil {
		return fmt.Errorf("listen %q must be host:port, for example 0.0.0.0:5699", value)
	}
	if n, err := strconv.Atoi(port); err != nil || n < 0 || n > 65535 {
		return fmt.Errorf("listen %q has an invalid port", value)
	}
	if host != "" && host != "localhost" {
		if _, err := netip.ParseAddr(host); err != nil {
			return fmt.Errorf("listen %q must use an IP address, localhost or an empty host", value)
		}
	}
	return nil
}

// parseTrustedProxies accepts IP addresses and CIDR ranges.
func parseTrustedProxies(values []string) ([]netip.Prefix, error) {
	prefixes := []netip.Prefix{}
	for _, raw := range values {
		value := strings.TrimSpace(raw)
		if value == "" {
			continue
		}
		if prefix, err := netip.ParsePrefix(value); err == nil {
			prefixes = append(prefixes, prefix.Masked())
			continue
		}
		addr, err := netip.ParseAddr(value)
		if err != nil {
			return nil, fmt.Errorf("trusted proxy %q is not an IP address or CIDR range", value)
		}
		prefixes = append(prefixes, netip.PrefixFrom(addr.Unmap(), addr.Unmap().BitLen()))
	}
	return prefixes, nil
}

// proxyText writes a trusted proxy the way people enter it: a single address
// without its prefix length.
func proxyText(prefix netip.Prefix) string {
	if prefix.IsSingleIP() {
		return prefix.Addr().String()
	}
	return prefix.String()
}

func proxyTexts(prefixes []netip.Prefix) []string {
	texts := make([]string, 0, len(prefixes))
	for _, prefix := range prefixes {
		texts = append(texts, proxyText(prefix))
	}
	return texts
}

// readRuntimeConfigFile returns os.ErrNotExist when there is no file yet.
func readRuntimeConfigFile(path string) (runtimeConfigJSON, error) {
	var file runtimeConfigJSON
	raw, err := os.ReadFile(path)
	if err != nil {
		return file, fmt.Errorf("read %s: %w", path, err)
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&file); err != nil {
		return file, fmt.Errorf("%s: %w", path, err)
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return file, fmt.Errorf("%s: unexpected content after the settings object", path)
	}
	return file, nil
}

// writeRuntimeConfigFile replaces the file in one step, so a failure leaves
// the old one as it was.
func writeRuntimeConfigFile(path string, file runtimeConfigJSON) error {
	if file.TrustedProxies == nil {
		file.TrustedProxies = []string{}
	}
	encoded, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return err
	}
	temporary, err := os.CreateTemp(filepath.Dir(path), runtimeConfigFile+".*")
	if err != nil {
		return err
	}
	defer os.Remove(temporary.Name())
	_, err = temporary.Write(append(encoded, '\n'))
	if err = errors.Join(err, temporary.Chmod(0o644), temporary.Sync(), temporary.Close()); err != nil {
		return err
	}
	return os.Rename(temporary.Name(), path)
}

func defaultRuntimeConfig() runtimeConfig {
	return runtimeConfig{Listen: "127.0.0.1:5699", TrustedProxies: []netip.Prefix{}, LogLevel: "info"}
}

// resolveRuntimeConfig applies the file, the environment and the command line
// to the defaults, in that order.
func resolveRuntimeConfig(path string, file runtimeConfigJSON, getenv func(string) string, flags runtimeFlags) (runtimeConfig, error) {
	config := defaultRuntimeConfig()
	var err error
	if file.Listen != nil {
		if err := validListen(*file.Listen); err != nil {
			return config, fmt.Errorf("%s: %w", path, err)
		}
		config.Listen = *file.Listen
	}
	if file.SecureCookies != nil {
		config.SecureCookies = *file.SecureCookies
	}
	if file.TrustedProxies != nil {
		if config.TrustedProxies, err = parseTrustedProxies(file.TrustedProxies); err != nil {
			return config, fmt.Errorf("%s: %w", path, err)
		}
	}
	if file.OpenBrowser != nil {
		config.OpenBrowser = *file.OpenBrowser
	}
	if file.LogLevel != nil {
		if _, err := parseLogLevel(*file.LogLevel); err != nil {
			return config, fmt.Errorf("%s: %w", path, err)
		}
		config.LogLevel = *file.LogLevel
	}
	if value := getenv("MUM_LISTEN"); value != "" {
		if err := validListen(value); err != nil {
			return config, fmt.Errorf("MUM_LISTEN: %w", err)
		}
		config.Listen, config.Fixed.Listen = value, "MUM_LISTEN"
	}
	if value := getenv("MUM_SECURE_COOKIES"); value != "" {
		secure, err := strconv.ParseBool(value)
		if err != nil {
			return config, fmt.Errorf("MUM_SECURE_COOKIES must be true or false, got %q", value)
		}
		config.SecureCookies, config.Fixed.SecureCookies = secure, "MUM_SECURE_COOKIES"
	}
	if value := getenv("MUM_TRUSTED_PROXIES"); value != "" {
		if config.TrustedProxies, err = parseTrustedProxies(strings.Split(value, ",")); err != nil {
			return config, fmt.Errorf("MUM_TRUSTED_PROXIES: %w", err)
		}
		config.Fixed.TrustedProxies = "MUM_TRUSTED_PROXIES"
	}
	if value := getenv("MUM_LOG_LEVEL"); value != "" {
		if _, err := parseLogLevel(value); err != nil {
			return config, fmt.Errorf("MUM_LOG_LEVEL: %w", err)
		}
		config.LogLevel, config.Fixed.LogLevel = value, "MUM_LOG_LEVEL"
	}
	if flags.Listen != nil {
		if err := validListen(*flags.Listen); err != nil {
			return config, fmt.Errorf("--listen: %w", err)
		}
		config.Listen, config.Fixed.Listen = *flags.Listen, "--listen"
	}
	if flags.SecureCookies != nil {
		config.SecureCookies, config.Fixed.SecureCookies = *flags.SecureCookies, "--secure-cookies"
	}
	if flags.TrustedProxies != nil {
		if config.TrustedProxies, err = parseTrustedProxies(strings.Split(*flags.TrustedProxies, ",")); err != nil {
			return config, fmt.Errorf("--trusted-proxies: %w", err)
		}
		config.Fixed.TrustedProxies = "--trusted-proxies"
	}
	if flags.LogLevel != nil {
		if _, err := parseLogLevel(*flags.LogLevel); err != nil {
			return config, fmt.Errorf("--log-level: %w", err)
		}
		config.LogLevel, config.Fixed.LogLevel = *flags.LogLevel, "--log-level"
	}
	config.LogLevel = strings.ToLower(strings.TrimSpace(config.LogLevel))
	if config.LogLevel == "" {
		config.LogLevel = "info"
	}
	return config, nil
}

// loadRuntimeConfig reads the settings at start and creates the file on first
// run. Only a new file turns on opening the browser.
func loadRuntimeConfig(dataDir string, getenv func(string) string, flags runtimeFlags) (runtimeConfig, error) {
	path := filepath.Join(dataDir, runtimeConfigFile)
	file, err := readRuntimeConfigFile(path)
	if errors.Is(err, os.ErrNotExist) {
		listen, secure, open := defaultRuntimeConfig().Listen, false, true
		file = runtimeConfigJSON{Listen: &listen, SecureCookies: &secure, TrustedProxies: []string{}, OpenBrowser: &open}
		if err := writeRuntimeConfigFile(path, file); err != nil {
			return defaultRuntimeConfig(), fmt.Errorf("create %s: %w", path, err)
		}
	} else if err != nil {
		return defaultRuntimeConfig(), err
	}
	return resolveRuntimeConfig(path, file, getenv, flags)
}

// restartFields lists what differs between the running and the saved
// settings among those MUM only reads when it starts.
func restartFields(running, saved runtimeConfig) []string {
	fields := []string{}
	if running.Listen != saved.Listen {
		fields = append(fields, "listen")
	}
	if !slices.Equal(running.TrustedProxies, saved.TrustedProxies) {
		fields = append(fields, "trusted_proxies")
	}
	if running.SecureCookies != saved.SecureCookies {
		fields = append(fields, "secure_cookies")
	}
	return fields
}
