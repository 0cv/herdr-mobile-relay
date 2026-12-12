package update

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	relayrelease "github.com/0cv/herdr-mobile-relay/internal/release"
)

func TestNativeWorker(t *testing.T) {
	for _, outcome := range []string{"succeeded", "rolled back", "did not return", "unsafe rollback", "stalled sibling", "app published then rolled back"} {
		t.Run(outcome, func(t *testing.T) {
			jobPath, job := writeWorkerTestJob(t)
			job.NativeBackend, job.HerdrBin = "hc", ""
			if outcome == "app published then rolled back" {
				job.DeployAppFirst, job.ExpectedAppOrigin = true, "https://app.example.test"
			}
			if err := writeJSONAtomic(jobPath, job); err != nil {
				t.Fatal(err)
			}
			releases := filepath.Join(job.ReleaseRoot, "releases")
			previous, older := filepath.Join(releases, "previous"), filepath.Join(releases, "older")
			writeWorkerTestRelease(t, previous, "1.2.3", currentTestRevision)
			writeWorkerTestRelease(t, older, "1.2.2", currentTestRevision)
			if err := Activate(job.ReleaseRoot, previous); err != nil {
				t.Fatal(err)
			}
			stage := filepath.Join(releases, ".update-test")
			dir := filepath.Join(stage, "release")
			writeWorkerTestRelease(t, dir, job.TargetVersion, job.TargetRevision)
			t.Setenv("CURRENT_LINK", filepath.Join(job.ReleaseRoot, "current"))
			restarts := filepath.Join(t.TempDir(), "restarts")
			t.Setenv("RESTART_LOG", restarts)
			script := `printf '%s %s %s\n' "$1" "$2" "$(readlink "$CURRENT_LINK")" >> "$RESTART_LOG"
if [ "${STALL_SIBLING:-}" = 1 ]; then exec sleep 60; fi
exit 1
`
			if err := os.WriteFile(filepath.Join(dir, restartScript), []byte(script), 0o700); err != nil {
				t.Fatal(err)
			}
			manifest, err := relayrelease.Build(dir, job.TargetVersion, job.TargetRevision, relayrelease.CurrentTarget())
			if err != nil {
				t.Fatal(err)
			}
			target := filepath.Join(releases, manifest.Version+"-"+manifest.Revision+"-"+strings.ReplaceAll(manifest.Target, "/", "-"))
			t.Cleanup(func() { _ = makeReleaseDirectoriesWritable(target) })
			if outcome == "unsafe rollback" {
				if err := os.Rename(dir, target); err != nil {
					t.Fatal(err)
				}
				if err := Activate(job.ReleaseRoot, target); err != nil {
					t.Fatal(err)
				}
			}
			ctx := t.Context()
			if outcome == "stalled sibling" {
				t.Setenv("STALL_SIBLING", "1")
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, time.Second)
				defer cancel()
			}
			checks, publications := 0, 0
			retrying := false
			worker := Worker{
				Prepare: func(context.Context, Job) (stagedRelease, error) {
					return stagedRelease{Root: stage, Manifest: manifest}, nil
				},
				Deploy: func(_ context.Context, _ Job, staged stagedRelease) error {
					if checks != 1 || staged.Root != stage || staged.Manifest.WebHash != manifest.WebHash {
						t.Fatalf("unexpected publication after %d checks: %+v", checks, staged)
					}
					publications++
					return nil
				},
				Verify: func(ctx context.Context, healthURL string, identity relayrelease.Manifest) error {
					link, err := os.Readlink(filepath.Join(job.ReleaseRoot, "current"))
					if err != nil || healthURL != job.HealthURL || (identity.Version == job.TargetVersion) != (filepath.Base(link) == filepath.Base(target)) {
						t.Fatalf("health check: %q, %s, %q, %v", healthURL, identity.Version, link, err)
					}
					checks++
					if outcome == "unsafe rollback" && identity.Version == job.TargetVersion {
						return errors.New("still running 1.2.3")
					}
					if err := ctx.Err(); err != nil {
						return err
					}
					if !retrying && checks > 1 && (outcome == "did not return" || (strings.HasSuffix(outcome, "rolled back") && identity.Version == job.TargetVersion)) {
						return errors.New("unhealthy relay")
					}
					return nil
				},
			}
			runErr := worker.Run(ctx, jobPath)
			state, err := readState(job.StatePath)
			if outcome == "unsafe rollback" {
				_, restartErr := os.Stat(restarts)
				if runErr == nil || err != nil || state.State != "failed" ||
					!strings.Contains(state.Error, "current release does not match the running relay") ||
					checks != 1 || !errors.Is(restartErr, os.ErrNotExist) {
					t.Fatalf("unsafe rollback: %v, %+v, read %v, restart %v", runErr, state, err, restartErr)
				}
				return
			}
			if outcome == "stalled sibling" && !errors.Is(ctx.Err(), context.DeadlineExceeded) {
				t.Fatal("restart did not use up the worker deadline")
			}
			wantRestarts := "--first hc " + filepath.Join("releases", filepath.Base(target)) + "\n"
			_, pruneErr := os.Stat(older)
			if outcome == "succeeded" || outcome == "stalled sibling" {
				if runErr != nil || err != nil || state.State != "succeeded" || !errors.Is(pruneErr, os.ErrNotExist) {
					t.Fatalf("update: %v, %+v, read %v, prune %v", runErr, state, err, pruneErr)
				}
			} else {
				wantError := outcome
				if job.DeployAppFirst {
					if publications != 1 || checks != 4 || !strings.Contains(state.Error, "app published and verified; relay installation failed") {
						t.Fatalf("publications %d, checks %d, state %+v", publications, checks, state)
					}
					wantError = "rolled back"
				}
				if runErr == nil || err != nil || state.State != "failed" || !strings.Contains(state.Error, wantError) || pruneErr != nil {
					t.Fatalf("rollback: %v, %+v, read %v, prune %v", runErr, state, err, pruneErr)
				}
				wantRestarts += "--retry hc releases/previous\n"
			}
			if got, err := os.ReadFile(restarts); err != nil || string(got) != wantRestarts {
				t.Fatalf("restarts = %q, err = %v; want %q", got, err, wantRestarts)
			}
			if _, err := os.Stat(previous); err != nil {
				t.Fatalf("previous release: %v", err)
			}
			if job.DeployAppFirst {
				retrying, checks = true, 0
				if err := writeJSONAtomic(jobPath, job); err != nil {
					t.Fatal(err)
				}
				if err := worker.Run(ctx, jobPath); err != nil {
					t.Fatalf("retry after rollback: %v", err)
				}
			}
		})
	}
}
