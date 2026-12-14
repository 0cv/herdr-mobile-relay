package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/0cv/herdr-mobile-relay/internal/appdeploy"
	"github.com/0cv/herdr-mobile-relay/internal/protocol"
	"github.com/0cv/herdr-mobile-relay/internal/release"
)

func TestNativeAppDeployment(t *testing.T) {
	const origin = "https://app.example.test"
	root := t.TempDir()
	web := filepath.Join(root, "web")
	if err := os.CopyFS(web, os.DirFS("../../web")); err != nil {
		t.Fatal(err)
	}
	descriptor, err := release.LoadWebDescriptor(os.DirFS(web))
	if err != nil {
		t.Fatal(err)
	}
	writeJSON := func(path string, value any) {
		t.Helper()
		data, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	const revision = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	writeJSON(filepath.Join(web, "version.json"), map[string]string{"version": descriptor.Version, "revision": revision})
	hash, err := release.WebHashFS(os.DirFS(web))
	if err != nil {
		t.Fatal(err)
	}
	writeJSON(filepath.Join(root, release.ManifestName), release.Manifest{
		Schema: release.ManifestSchema, Version: descriptor.Version, Revision: revision,
		Target: release.CurrentTarget(), WebHash: hash, Files: map[string]string{"web/version.json": "unused"},
	})
	for _, name := range []string{"node", "npx", "launchctl", "systemd-run"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", root)
	t.Setenv("HERDR_RELAY_INSTALLED_SERVICE", "1")
	t.Setenv("HERDR_APP_DEPLOY_NPX", filepath.Join(root, "npx"))
	t.Setenv("HERDR_APP_DEPLOY_NODE_DIR", root)
	t.Setenv("HERDR_CLOUDFLARE_PAGES_BRANCH", "main")
	for _, backend := range []string{"hc", "rex"} {
		for _, tc := range []struct{ name, origin, project string }{
			{"absent", "", ""}, {"partial", origin, ""}, {"configured", origin, "phone"},
		} {
			t.Run(backend+"/"+tc.name, func(t *testing.T) {
				s := nativeTestServer(t, backend)
				t.Setenv("HERDR_APP_DEPLOY_ORIGIN", tc.origin)
				t.Setenv("HERDR_CLOUDFLARE_PAGES_PROJECT", tc.project)
				s.appDeployM = appdeploy.NewManager(s.cfg.RuntimeDir, web, descriptor.Version, revision)
				caps := s.effectiveCapabilitiesFor(s.herdrC.CapabilityStatus())
				if slices.Contains(caps, "app_deploy") != (tc.name == "configured") || s.appDeployM.Required() != (tc.name != "absent") {
					t.Fatalf("capabilities %v, deployment %+v", caps, s.appDeployM.State())
				}
				if tc.name == "absent" {
					return
				}
				conn, client := connectedClient(t, s)
				request := protocol.Inbound{Type: "install_update", RequestID: "install", ExpectedOrigin: origin}
				if tc.name == "configured" {
					request.ExpectedOrigin = "https://other.example.test"
				}
				s.handleUpdate(t.Context(), client, request)
				if got := readFrame(t, conn); got["phase"] != "failed" || got["error"] != s.appDeployM.ValidateOrigin(request.ExpectedOrigin).Error() {
					t.Fatalf("install: %v", got)
				}
				if tc.name == "configured" {
					s.handleUpdate(t.Context(), client, protocol.Inbound{Type: "deploy_app_update", RequestID: "deploy", ExpectedOrigin: origin, ExpectedVersion: descriptor.Version, ExpectedRevision: revision})
					got := readFrame(t, conn)
					if got["type"] == "app_deploy_status" {
						got = readFrame(t, conn)
					}
					if got["phase"] != "scheduled" {
						t.Fatalf("deploy: %v", got)
					}
				}
			})
		}
	}
}
