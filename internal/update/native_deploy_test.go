package update

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	relayrelease "github.com/0cv/herdr-mobile-relay/internal/release"
)

func TestNativeStagedDeploymentUsesRelayEnvironment(t *testing.T) {
	_, job := writeWorkerTestJob(t)
	job.NativeBackend, job.HerdrBin = "rex", ""
	job.DeployAppFirst, job.ExpectedAppOrigin = true, "https://app.example.test"
	stage := workerTestStagedRelease(t, job)
	dir := filepath.Join(stage.Root, "release")
	web := filepath.Join(dir, "web")
	if err := os.CopyFS(web, os.DirFS("../../web")); err != nil {
		t.Fatal(err)
	}
	descriptor, err := relayrelease.LoadWebDescriptor(os.DirFS(web))
	if err != nil {
		t.Fatal(err)
	}
	job.TargetVersion = descriptor.Version
	writeWorkerTestRelease(t, dir, job.TargetVersion, job.TargetRevision)
	if err := writeJSONAtomic(filepath.Join(web, "version.json"), map[string]string{"version": job.TargetVersion, "revision": job.TargetRevision}); err != nil {
		t.Fatal(err)
	}
	stage.Manifest, err = relayrelease.Build(dir, job.TargetVersion, job.TargetRevision, relayrelease.CurrentTarget())
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	for name, data := range map[string]string{
		"relay.env": "CLOUDFLARE_API_TOKEN=fixture-token\nCLOUDFLARE_ACCOUNT_ID=fixture-account\n",
		"node":      "#!/bin/sh\nexit 1\n",
		"npx": `#!/bin/sh
if [ "$CLOUDFLARE_API_TOKEN:$CLOUDFLARE_ACCOUNT_ID" = fixture-token:fixture-account ]; then
  printf '%s' "$5" > published-path
fi
exit 1
`,
	} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(data), 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HERDR_RELAY_ENV", filepath.Join(bin, "relay.env"))
	t.Setenv("CLOUDFLARE_API_TOKEN", "")
	t.Setenv("CLOUDFLARE_ACCOUNT_ID", "")
	t.Setenv("HERDR_APP_DEPLOY_ORIGIN", job.ExpectedAppOrigin)
	t.Setenv("HERDR_CLOUDFLARE_PAGES_PROJECT", "phone")
	t.Setenv("HERDR_CLOUDFLARE_PAGES_BRANCH", "main")
	t.Setenv("HERDR_APP_DEPLOY_NPX", filepath.Join(bin, "npx"))
	t.Setenv("HERDR_APP_DEPLOY_NODE_DIR", bin)
	if err := deployStagedApp(t.Context(), job, stage); err == nil || !strings.Contains(err.Error(), "Wrangler deployment failed") {
		t.Fatalf("deployment: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(filepath.Dir(job.StatePath), "wrangler", "published-path"))
	if err != nil || string(got) != web {
		t.Fatalf("staged web path %q, %v", got, err)
	}
}

func TestNativeAppFirstValidation(t *testing.T) {
	_, job := writeWorkerTestJob(t)
	job.HerdrBin, job.DeployAppFirst = "", true
	for _, backend := range []string{"hc", "rex"} {
		job.NativeBackend = backend
		for _, origin := range []string{"https://app.example.test", "", "http://app.example.test", "https://app.example.test/path", "https://app.example.test/"} {
			job.ExpectedAppOrigin = origin
			if err := validateJob(job); (err == nil) != (origin == "https://app.example.test") {
				t.Errorf("%s origin %q: %v", backend, origin, err)
			}
		}
	}
}

func TestNativeAppFirstStopsBeforeInstallation(t *testing.T) {
	for _, backend := range []string{"hc", "rex"} {
		for _, tc := range []struct {
			name, wantError     string
			checks, deployments int
		}{
			{"identity mismatch", "does not match the running relay", 1, 0},
			{"downgrade", "refusing to downgrade", 1, 0},
			{"missing script", "no service restart script", 1, 0},
			{"publication failed", "deploy target app before relay: public verification failed", 1, 1},
			{"release changed", "app published and verified; relay installation failed: refusing to downgrade", 2, 1},
		} {
			t.Run(backend+"/"+tc.name, func(t *testing.T) {
				path, job := writeWorkerTestJob(t)
				job.NativeBackend, job.HerdrBin = backend, ""
				job.DeployAppFirst, job.ExpectedAppOrigin = true, "https://app.example.test"
				if err := writeJSONAtomic(path, job); err != nil {
					t.Fatal(err)
				}
				version := "1.2.3"
				if tc.name == "downgrade" {
					version = "1.2.5"
				}
				releases := filepath.Join(job.ReleaseRoot, "releases")
				activate := func() {
					t.Helper()
					dir := filepath.Join(releases, version)
					writeWorkerTestRelease(t, dir, version, currentTestRevision)
					if err := Activate(job.ReleaseRoot, dir); err != nil {
						t.Fatal(err)
					}
				}
				activate()
				checks, deployments := 0, 0
				worker := Worker{
					Prepare: func(context.Context, Job) (stagedRelease, error) {
						stage := workerTestStagedRelease(t, job)
						if tc.name != "missing script" {
							stage.Manifest.Files = map[string]string{restartScript: "hash"}
						}
						return stage, nil
					},
					Verify: func(_ context.Context, url string, installed relayrelease.Manifest) error {
						checks++
						if url != job.HealthURL || installed.Version != version || installed.WebHash == "" {
							t.Fatalf("unexpected verification: %s %+v", url, installed)
						}
						if tc.name == "identity mismatch" {
							return errors.New("wrong bundle hash")
						}
						return nil
					},
					Deploy: func(context.Context, Job, stagedRelease) error {
						deployments++
						if checks != 1 || tc.deployments == 0 {
							t.Fatalf("unexpected deployment after %d checks", checks)
						}
						if tc.name == "publication failed" {
							return errors.New("public verification failed")
						}
						version = "1.2.5"
						activate()
						return nil
					},
				}
				runErr := worker.Run(t.Context(), path)
				state, err := readState(job.StatePath)
				if runErr == nil || err != nil || state.State != "failed" || !strings.Contains(state.Error, tc.wantError) || checks != tc.checks || deployments != tc.deployments {
					t.Fatalf("run %v, state %+v (%v), checks %d, deployments %d", runErr, state, err, checks, deployments)
				}
				if _, current, err := loadCurrentRelease(job.ReleaseRoot); err != nil || current.Version != version {
					t.Fatalf("current release: %+v, %v", current, err)
				}
			})
		}
	}
}
