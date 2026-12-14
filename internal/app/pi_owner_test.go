package app

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/0cv/herdr-mobile-relay/internal/agentroots"
	"github.com/0cv/herdr-mobile-relay/internal/piintegration"
)

func piServicePath(home, platform, backend string) string {
	label := map[string]string{"herdr": "herdr-mobile-relay", "rex": "herdr-mobile-relay-rex", "hc": "herdr-mobile-relay-hc"}[backend]
	if platform == "darwin" {
		return filepath.Join(home, "Library/LaunchAgents/com."+label+".service.plist")
	}
	return filepath.Join(home, ".config/systemd/user", label+".service")
}

func writePiFixture(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
}

func installPiService(t *testing.T, home, backend string) {
	t.Helper()
	writePiFixture(t, piServicePath(home, runtime.GOOS, backend), "")
}

func TestPiIntegrationOwner(t *testing.T) {
	backends := []string{"herdr", "rex", "hc"}
	for _, platform := range []string{"darwin", "linux"} {
		for mask, owner := range []string{"", "herdr", "rex", "herdr", "hc", "herdr", "rex", "herdr"} {
			home := t.TempDir()
			for i, backend := range backends {
				if mask&(1<<i) != 0 {
					writePiFixture(t, piServicePath(home, platform, backend), "")
				}
			}
			for _, backend := range backends {
				for _, service := range []bool{false, true} {
					want := service && backend == owner || !service && owner == "" && backend == "herdr"
					if piIntegrationOwner(home, platform, backend, service) != want {
						t.Errorf("%s installed=%03b backend=%s service=%v want owner=%v", platform, mask, backend, service, want)
					}
				}
			}
		}
		home := t.TempDir()
		dir := filepath.Dir(piServicePath(home, platform, "herdr"))
		if err := os.MkdirAll(filepath.Dir(dir), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(dir, dir); err != nil {
			t.Fatal(err)
		}
		if piIntegrationOwner(home, platform, "herdr", false) || piIntegrationOwner(home, platform, "rex", true) {
			t.Fatal("granted ownership with unreadable service directory")
		}
	}
}

func TestPiIntegrationHandoff(t *testing.T) {
	e := newPiFrameEnv(t)
	s := e.server
	home := s.home
	selectRelay := func(backend, service string) {
		s.cfg.Backend = backend
		t.Setenv("HERDR_RELAY_INSTALLED_SERVICE", service)
	}
	change := func(enabled, allowed bool) {
		t.Helper()
		response := e.piIntegrationFrame(t, map[string]any{"type": "set_pi_integration", "instance": s.piIntegration.Instance(), "enabled": enabled})
		if response["ok"] != allowed || !allowed && response["error"] != "This relay does not manage Pi integration" {
			t.Fatalf("%s change: %v", s.cfg.Backend, response)
		}
	}
	s.hub.SetOnConnect(s.sendConnectionSnapshot)
	snapshot := func(want bool) {
		t.Helper()
		before := s.piIntegration.Status()
		frame := readFrame(t, dialHub(t, s))
		if frame["type"] != "push_config" || slices.Contains(frame["capabilities"].([]any), any("pi_integration")) != want {
			t.Fatalf("%s want switch=%v: %v", s.cfg.Backend, want, frame)
		}
		result := e.piIntegrationFrame(t, map[string]any{"type": "get_pi_integration"})
		data, ok := result["data"].(map[string]any)
		if !ok || result["ok"] != true || data["enabled"] != before.Enabled {
			t.Fatal(result)
		}
		profiles := data["profiles"].([]any)
		if len(profiles) != len(before.Profiles) {
			t.Fatal(profiles)
		}
		for i, profile := range before.Profiles {
			if profiles[i].(map[string]any)["status"] != profile.Status {
				t.Fatalf("profile %d: got %v, want %+v", i, profiles[i], profile)
			}
		}
		if after := s.piIntegration.Status(); !slices.Equal(before.Profiles, after.Profiles) {
			t.Fatalf("report changed profiles: %+v -> %+v", before, after)
		}
	}
	selectRelay("herdr", "")
	snapshot(true)
	change(true, true)
	snapshot(true)
	owned := filepath.Join(home, ".pi/agent/extensions", piintegration.Directory, "index.ts")
	writePiFixture(t, owned, "outdated")
	disabled, refused := t.TempDir(), t.TempDir()
	t.Setenv(agentroots.PiListEnv, disabled+":"+refused)
	foreign := filepath.Join(refused, "extensions", piintegration.Directory, "index.ts")
	writePiFixture(t, foreign, "user file")
	mixed := s.piIntegration.Status().Profiles
	if len(mixed) != 3 || mixed[0].Status != "not installed" || mixed[1].Status != "refused" || mixed[2].Status != "outdated" {
		t.Fatalf("unexpected fixtures: %+v", mixed)
	}
	stale := func() {
		t.Helper()
		change(false, false)
		s.refreshPiIntegration()
		snapshot(false)
		if got := s.piIntegration.Status().Profiles; !slices.Equal(got, mixed) {
			t.Fatalf("former owner changed profiles: %+v", got)
		}
	}
	services := []string{"hc", "rex", "herdr"}
	for _, backend := range services {
		installPiService(t, home, backend)
		stale()
		selectRelay(backend, "1")
		snapshot(true)
	}
	for i := len(services) - 1; i >= 0; i-- {
		if err := os.Remove(piServicePath(home, runtime.GOOS, services[i])); err != nil {
			t.Fatal(err)
		}
		stale()
		if i == 0 {
			selectRelay("herdr", "")
		} else {
			selectRelay(services[i-1], "1")
		}
		snapshot(true)
	}
	installPiService(t, home, "rex")
	stale()
	selectRelay("rex", "1")
	snapshot(true)
	s.refreshPiIntegration()
	profiles := s.piIntegration.Status().Profiles
	if profiles[0] != mixed[0] || profiles[1] != mixed[1] || profiles[2].Status != "up to date" {
		t.Fatalf("owner refresh: %+v", profiles)
	}
	if data, err := os.ReadFile(foreign); err != nil || string(data) != "user file" {
		t.Fatalf("unowned file changed: %q %v", data, err)
	}
}

func TestPiIntegrationServiceChanges(t *testing.T) {
	for _, backend := range []string{"herdr", "rex", "hc"} {
		t.Run(backend, func(t *testing.T) {
			e := newPiFrameEnv(t)
			e.server.cfg.Backend = backend
			installPiService(t, e.server.home, backend)
			t.Setenv("HERDR_RELAY_INSTALLED_SERVICE", "1")
			manager := e.server.piIntegration
			for _, enabled := range []bool{true, false} {
				result := e.piIntegrationFrame(t, map[string]any{"type": "set_pi_integration", "instance": manager.Instance(), "enabled": enabled})
				if result["ok"] != true || manager.Status().Enabled != enabled {
					t.Fatalf("enabled=%v: %v", enabled, result)
				}
			}
		})
	}
}
