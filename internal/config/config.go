package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/0cv/herdr-mobile-relay/internal/rex"
)

// Accepted HERDR_GATEWAY_SELECTION values.
const (
	// GatewaySelectionOrdered registers with the first healthy entry in
	// configured order: an explicit list is a priority, not a preference.
	GatewaySelectionOrdered = "ordered"
	// GatewaySelectionLatency ranks healthy entries by measured round trip. It
	// only fits interchangeable endpoints, such as the community gateway list.
	GatewaySelectionLatency = "latency"
)

type Config struct {
	Backend           string
	Host              string
	Port              int
	PluginPort        int
	Token             string
	InstanceID        string
	AllowedOrigins    []string
	WebRoot           string
	HerdrBin          string
	SocketPath        string
	PollInterval      float64
	IdleQuestionProbe bool
	RuntimeDir        string
	LogFormat         string
	LogLevel          slog.Level
	ReleaseRoot       string

	GatewayURLs []string
	// GatewayRegistrationToken is the optional self-hosted registration secret.
	GatewayRegistrationToken string
	// GatewaySelection is how the transport picks among GatewayURLs: "ordered"
	// registers with the first healthy entry in configured order, "latency"
	// with the lowest-latency healthy one. The loader normalises it, so no
	// reader validates it again.
	GatewaySelection    string
	WebRTCUDPPort       int
	ForceRelayTransport bool
	PortMappingEnabled  bool
	// RearmBootstrap starts every process with an empty device list and a fresh
	// one-use bootstrap invitation. Only the quick-tunnel flow sets it: its app
	// origin changes each launch, so no enrolled credential can be presented again.
	RearmBootstrap bool

	CacheDir   string
	ConfigHome string
}

func Load() (*Config, error) {
	cfg := &Config{
		Backend:           envOr("HERDR_RELAY_BACKEND", "herdr"),
		Host:              envOr("HERDR_RELAY_HOST", "127.0.0.1"),
		Port:              envIntOr("HERDR_RELAY_PORT", 8375),
		PluginPort:        envIntOr("HERDR_RELAY_PLUGIN_PORT", 8376),
		Token:             os.Getenv("HERDR_RELAY_TOKEN"),
		InstanceID:        os.Getenv("HERDR_RELAY_INSTANCE_ID"),
		WebRoot:           os.Getenv("HERDR_WEB_ROOT"),
		HerdrBin:          os.Getenv("HERDR_BIN"),
		SocketPath:        os.Getenv("HERDR_SOCKET_PATH"),
		PollInterval:      envFloatOr("HERDR_RELAY_POLL_INTERVAL", 2.0),
		IdleQuestionProbe: envBoolOr("HERDR_RELAY_IDLE_QUESTION_PROBE", true),
		LogFormat:         envOr("HERDR_RELAY_LOG_FORMAT", "text"),

		WebRTCUDPPort:       envIntOr("HERDR_WEBRTC_UDP_PORT", 0),
		ForceRelayTransport: envBoolOr("HERDR_TRANSPORT_FORCE_RELAY", false),
		PortMappingEnabled:  envBoolOr("HERDR_REACHABILITY_PORT_MAPPING", true),
		RearmBootstrap:      envBoolOr("HERDR_RELAY_REARM_BOOTSTRAP", false),
	}

	logLevel, err := parseLogLevel(os.Getenv("HERDR_RELAY_LOG_LEVEL"))
	if err != nil {
		return nil, err
	}
	cfg.LogLevel = logLevel

	if origins := os.Getenv("HERDR_ALLOWED_ORIGINS"); origins != "" {
		for _, o := range strings.Split(origins, ",") {
			if trimmed := strings.TrimSpace(o); trimmed != "" {
				cfg.AllowedOrigins = append(cfg.AllowedOrigins, trimmed)
			}
		}
	}

	// HERDR_GATEWAY_URL is an ordered candidate list. The relay probes the
	// entries concurrently; HERDR_GATEWAY_SELECTION decides what the order
	// means. A single value is one entry and behaves exactly as it always did.
	cfg.GatewayURLs = parseGatewayURLs(os.Getenv("HERDR_GATEWAY_URL"))
	cfg.GatewayRegistrationToken = os.Getenv("HERDR_GATEWAY_REGISTRATION_TOKEN")
	cfg.GatewaySelection = parseGatewaySelection(os.Getenv("HERDR_GATEWAY_SELECTION"))

	cfg.ConfigHome = envOr("XDG_CONFIG_HOME", filepath.Join(homeDir(), ".config"))
	cacheHome := envOr("XDG_CACHE_HOME", filepath.Join(homeDir(), ".cache"))
	dataHome := envOr("XDG_DATA_HOME", filepath.Join(homeDir(), ".local", "share"))
	cfg.ReleaseRoot = os.Getenv("HERDR_RELEASE_ROOT")
	if cfg.ReleaseRoot == "" {
		cfg.ReleaseRoot = InstalledReleaseRoot()
	}
	if cfg.ReleaseRoot == "" {
		cfg.ReleaseRoot = filepath.Join(dataHome, "herdr-mobile-relay")
	}

	if cfg.SocketPath == "" {
		cfg.SocketPath = filepath.Join(cfg.ConfigHome, "herdr", "herdr.sock")
	}

	cfg.RuntimeDir = resolveRuntimeDir(cfg.ConfigHome)
	cfg.CacheDir = filepath.Join(cacheHome, "herdr-mobile-relay")
	if cfg.Backend == "hc" {
		cfg.SocketPath = coreSocketPath(filepath.Join("/run/user", strconv.Itoa(os.Getuid())))
		cfg.Port = envIntOr("HERDR_RELAY_PORT", 8377)
		cfg.PluginPort = envIntOr("HERDR_RELAY_PLUGIN_PORT", 8378)
		cfg.RuntimeDir = filepath.Join(cfg.ConfigHome, "herdr-mobile-relay-hc")
		if env := os.Getenv("HERDR_RELAY_ENV"); env != "" {
			cfg.RuntimeDir = filepath.Dir(env)
		}
		cfg.CacheDir = filepath.Join(cacheHome, "herdr-mobile-relay-hc")
	}
	if cfg.Backend == "rex" {
		socket, err := rex.Socket()
		if err != nil {
			return nil, err
		}
		cfg.SocketPath = socket
		cfg.Port = envIntOr("HERDR_RELAY_PORT", 8379)
		cfg.PluginPort = envIntOr("HERDR_RELAY_PLUGIN_PORT", 8380)
		cfg.RuntimeDir = filepath.Join(cfg.ConfigHome, "herdr-mobile-relay-rex")
		if env := os.Getenv("HERDR_RELAY_ENV"); env != "" {
			cfg.RuntimeDir = filepath.Dir(env)
		}
		cfg.CacheDir = filepath.Join(cacheHome, "herdr-mobile-relay-rex")
	}

	if cfg.WebRoot == "" {
		cfg.WebRoot = defaultWebRoot()
	}

	if cfg.HerdrBin == "" {
		cfg.HerdrBin = findHerdrBin()
	}

	if err := cfg.validate(); err != nil {
		return nil, err
	}

	return cfg, nil
}

// TUI reports the Herdr TUI relay, which alone manages updates, app deploys and
// the Pi integration.
func (c *Config) TUI() bool {
	return c.Backend != "hc" && c.Backend != "rex"
}

func (c *Config) Addr() string {
	return net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
}

func (c *Config) validate() error {
	if c.Backend != "herdr" && c.Backend != "hc" && c.Backend != "rex" {
		return fmt.Errorf("invalid HERDR_RELAY_BACKEND %q: want herdr, hc or rex", c.Backend)
	}
	if c.Token == "" && c.Host != "127.0.0.1" && c.Host != "::1" && c.Host != "localhost" {
		return fmt.Errorf("refusing to bind tokenless relay to non-loopback address %s", c.Host)
	}
	if c.Token != "" && len(c.Token) != 32 {
		return errors.New("relay key must be exactly 32 bytes")
	}
	if c.Port < 1 || c.Port > 65535 {
		return fmt.Errorf("invalid port %d", c.Port)
	}
	for _, gateway := range c.GatewayURLs {
		parsed, err := url.Parse(gateway)
		if err != nil || parsed.Host == "" || (parsed.Scheme != "ws" && parsed.Scheme != "wss") {
			return fmt.Errorf("invalid gateway url %q: want ws:// or wss:// base url", gateway)
		}
	}
	if len(c.GatewayURLs) > 0 && c.Token == "" {
		return fmt.Errorf("gateway url requires a relay key: the gateway path derives its credentials from it")
	}
	return nil
}

func coreSocketPath(userRuntimeDir string) string {
	for _, key := range []string{"HC_SOCKET_PATH", "HC_SOCKET"} {
		if socket := os.Getenv(key); socket != "" {
			return socket
		}
	}
	session := envOr("HC_SESSION", "default")
	if dir := os.Getenv("XDG_RUNTIME_DIR"); dir != "" {
		return filepath.Join(dir, "herdr-core", session+".sock")
	}
	if info, err := os.Stat(userRuntimeDir); err == nil && info.IsDir() {
		return filepath.Join(userRuntimeDir, "herdr-core", session+".sock")
	}
	stateHome := envOr("XDG_STATE_HOME", filepath.Join(homeDir(), ".local", "state"))
	return filepath.Join(stateHome, "herdr-core", session, session+".sock")
}

func resolveRuntimeDir(configHome string) string {
	if env := os.Getenv("HERDR_RELAY_ENV"); env != "" {
		return filepath.Dir(env)
	}
	if dir := os.Getenv("HERDR_PLUGIN_CONFIG_DIR"); dir != "" {
		return dir
	}
	return filepath.Join(configHome, "herdr-mobile-relay")
}

func defaultWebRoot() string {
	exe, err := os.Executable()
	if err != nil {
		return "web"
	}
	if root := InstalledReleaseRoot(); root != "" {
		if resolved, resolveErr := filepath.EvalSymlinks(exe); resolveErr == nil {
			return filepath.Join(filepath.Dir(resolved), "web")
		}
		return filepath.Join(filepath.Dir(exe), "web")
	}
	return filepath.Join(filepath.Dir(filepath.Dir(exe)), "web")
}

func InstalledReleaseRoot() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	resolved, err := filepath.EvalSymlinks(exe)
	if err != nil {
		resolved = exe
	}
	releaseDir := filepath.Dir(resolved)
	releasesDir := filepath.Dir(releaseDir)
	if filepath.Base(releasesDir) != "releases" {
		return ""
	}
	root := filepath.Dir(releasesDir)
	current := filepath.Join(root, "current")
	if _, err := os.Lstat(current); err != nil {
		return ""
	}
	return root
}

func findHerdrBin() string {
	candidates := []string{
		filepath.Join(homeDir(), ".local", "bin", "herdr"),
		"/opt/homebrew/bin/herdr",
		"/usr/local/bin/herdr",
		"/home/linuxbrew/.linuxbrew/bin/herdr",
		"/home/linuxbrew/.linuxbrew/opt/herdr/bin/herdr",
	}
	if p, err := lookPath("herdr"); err == nil {
		return p
	}
	for _, c := range candidates {
		if info, err := os.Stat(c); err == nil && !info.IsDir() {
			return c
		}
	}
	return "herdr"
}

func lookPath(name string) (string, error) {
	pathEnv := os.Getenv("PATH")
	for _, dir := range filepath.SplitList(pathEnv) {
		p := filepath.Join(dir, name)
		if info, err := os.Stat(p); err == nil && !info.IsDir() && info.Mode()&0111 != 0 {
			return p, nil
		}
	}
	return "", fmt.Errorf("%s not found in PATH", name)
}

func homeDir() string {
	h, err := os.UserHomeDir()
	if err != nil {
		return "/tmp"
	}
	return h
}

// parseGatewayURLs splits the ordered gateway list. Empty entries are dropped
// so a trailing comma or a stray space in a hand-edited env file configures a
// working relay instead of a phantom gateway.
func parseGatewayURLs(raw string) []string {
	var urls []string
	for _, entry := range strings.Split(raw, ",") {
		if trimmed := strings.TrimRight(strings.TrimSpace(entry), "/"); trimmed != "" {
			urls = append(urls, trimmed)
		}
	}
	return urls
}

// parseGatewaySelection normalises the selection rule. Only the community
// gateway list is a set of interchangeable endpoints where latency ranking is
// the point; a hand-listed gateway is a choice the relay must honour, so
// absent, empty and unrecognised values all mean configured order.
func parseGatewaySelection(raw string) string {
	if strings.ToLower(strings.TrimSpace(raw)) == GatewaySelectionLatency {
		return GatewaySelectionLatency
	}
	return GatewaySelectionOrdered
}

func parseLogLevel(raw string) (slog.Level, error) {
	switch normalized := strings.ToLower(strings.TrimSpace(raw)); normalized {
	case "", "info":
		return slog.LevelInfo, nil
	case "debug":
		return slog.LevelDebug, nil
	case "warn":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return 0, fmt.Errorf("invalid HERDR_RELAY_LOG_LEVEL %q: want debug, info, warn, or error", raw)
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envIntOr(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return fallback
}

func envBoolOr(key string, fallback bool) bool {
	if v := os.Getenv(key); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
	}
	return fallback
}

func envFloatOr(key string, fallback float64) float64 {
	if v := os.Getenv(key); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return f
		}
	}
	return fallback
}
