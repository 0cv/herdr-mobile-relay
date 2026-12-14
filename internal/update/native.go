package update

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	"github.com/0cv/herdr-mobile-relay/internal/childenv"
	relayrelease "github.com/0cv/herdr-mobile-relay/internal/release"
)

const restartScript = "relay/restart-services.sh"

func checkNativeInstall(
	ctx context.Context, job Job, expected relayrelease.Manifest,
	verify func(context.Context, string, relayrelease.Manifest) error,
) (string, relayrelease.Manifest, error) {
	previous, installed, err := loadCurrentRelease(job.ReleaseRoot)
	if err != nil {
		return "", relayrelease.Manifest{}, err
	}
	if err := verify(ctx, job.HealthURL, installed); err != nil {
		return "", relayrelease.Manifest{}, fmt.Errorf("current release does not match the running relay; restart the installed service before updating: %w", err)
	}
	if NewerVersion(installed.Version, expected.Version) {
		return "", relayrelease.Manifest{}, fmt.Errorf("refusing to downgrade the installed release from %s to %s", installed.Version, expected.Version)
	}
	if _, ok := expected.Files[restartScript]; !ok {
		return "", relayrelease.Manifest{}, errors.New("target release has no service restart script")
	}
	return previous, installed, nil
}

func installNative(
	ctx context.Context, job Job, staged stagedRelease,
	verify func(context.Context, string, relayrelease.Manifest) error,
) error {
	expected := staged.Manifest
	previous, installed, err := checkNativeInstall(ctx, job, expected, verify)
	if err != nil {
		return err
	}
	releases := filepath.Dir(previous)
	root := filepath.Dir(releases)

	target := filepath.Join(releases, expected.Version+"-"+expected.Revision+"-"+strings.ReplaceAll(expected.Target, "/", "-"))
	if _, err := os.Lstat(target); errors.Is(err, os.ErrNotExist) {
		if err := os.Rename(filepath.Join(staged.Root, "release"), target); err != nil {
			return fmt.Errorf("install release directory: %w", err)
		}
	} else if err != nil {
		return err
	} else {
		manifest, err := relayrelease.Verify(target, relayrelease.CurrentTarget())
		if err != nil || !reflect.DeepEqual(manifest, expected) {
			return errors.New("existing release directory does not match the verified target")
		}
	}
	if err := relayrelease.Seal(target); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := Activate(root, target); err != nil {
		return err
	}

	if err := restartAndVerify(ctx, target, job, expected, verify, "--first", job.NativeBackend); err != nil {
		if restoreErr := Activate(root, previous); restoreErr != nil {
			return fmt.Errorf("relay update failed: %w; could not reactivate previous release: %v", err, restoreErr)
		}
		if restoreErr := restartAndVerify(context.WithoutCancel(ctx), target, job, installed, verify, "--retry", job.NativeBackend); restoreErr != nil {
			return fmt.Errorf("relay update failed: %w; requesting relay did not return on %s: %v", err, installed.Version, restoreErr)
		}
		return fmt.Errorf("relay update failed: %w; requesting relay rolled back to %s", err, installed.Version)
	}
	if err := PruneOldReleases(root, target, previous); err != nil {
		fmt.Fprintf(os.Stderr, "prune obsolete releases: %v\n", err)
	}
	return nil
}

func loadCurrentRelease(releaseRoot string) (string, relayrelease.Manifest, error) {
	root, err := filepath.EvalSymlinks(releaseRoot)
	if err != nil {
		return "", relayrelease.Manifest{}, err
	}
	current, err := filepath.EvalSymlinks(filepath.Join(root, "current"))
	if err != nil {
		return "", relayrelease.Manifest{}, fmt.Errorf("resolve current release: %w", err)
	}
	if filepath.Dir(current) != filepath.Join(root, "releases") {
		return "", relayrelease.Manifest{}, errors.New("current release is outside the releases directory")
	}
	manifest, err := relayrelease.Load(current)
	return current, manifest, err
}

func restartServices(ctx context.Context, releaseDir string, args ...string) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	command := childenv.Command("bash", append([]string{filepath.Join(releaseDir, restartScript)}, args...)...)
	output, err := runCommandContext(ctx, command)
	fmt.Fprint(os.Stderr, string(output))
	if err != nil {
		fmt.Fprintf(os.Stderr, "restart relay services: %v\n", err)
	}
}
