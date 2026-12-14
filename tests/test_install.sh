#!/bin/sh
set -eu

REPO_DIR=$(CDPATH='' cd "${0%/*}/.." && pwd)
WORK_DIR=$(mktemp -d "${TMPDIR:-/tmp}/herdr-install-test.XXXXXX")
trap 'status=$?; rm -rf "$WORK_DIR"; exit $status' EXIT INT TERM
go_tool="$(go env GOROOT)/bin/go"

# Load the installer functions without executing main.
sed '$d' "$REPO_DIR/install.sh" > "$WORK_DIR/install-functions.sh"
# shellcheck source=/dev/null
. "$WORK_DIR/install-functions.sh"

(
    export HOME="$WORK_DIR/home" XDG_CONFIG_HOME="$WORK_DIR/config" XDG_CACHE_HOME="$WORK_DIR/cache"
    export HERDR_PLUGIN_CONFIG_DIR="$WORK_DIR/tui" HERDR_RELAY_BACKEND=rex
    unset HERDR_RELAY_ENV
    resolve_install_roots
    test "$config_root" = "$XDG_CONFIG_HOME/herdr-mobile-relay-rex"
    test "$cache_root" = "$XDG_CACHE_HOME/herdr-mobile-relay-rex"
    HERDR_RELAY_ENV="$WORK_DIR/custom/relay.env"
    resolve_install_roots
    test "$config_root" = "$WORK_DIR/custom"
    if (HERDR_RELAY_BACKEND=invalid resolve_install_roots); then exit 1; fi
)

release_json='{
  "assets": [{
    "url": "https://api.github.com/repos/0cv/herdr-mobile-relay/releases/assets/123",
    "name": "herdr-mobile-relay_0.9.0_linux_amd64.tar.gz",
    "uploader": {
      "url": "https://api.github.com/users/0cv"
    }
  }, {
    "url": "https://api.github.com/repos/0cv/herdr-mobile-relay/releases/assets/124",
    "name": "checksums.txt",
    "uploader": {
      "url": "https://api.github.com/users/0cv"
    }
  }]
}'

archive_url=$(resolve_asset_url "$release_json" "herdr-mobile-relay_0.9.0_linux_amd64.tar.gz")
checksum_url=$(resolve_asset_url "$release_json" "checksums.txt")
test "$archive_url" = "https://api.github.com/repos/0cv/herdr-mobile-relay/releases/assets/123"
test "$checksum_url" = "https://api.github.com/repos/0cv/herdr-mobile-relay/releases/assets/124"

commit_json='{"sha":"0123456789abcdef0123456789abcdef01234567","commit":{"tree":{"sha":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}}}'
test "$(resolve_tag_revision "$commit_json")" = "0123456789abcdef0123456789abcdef01234567"

sentinel_root="$WORK_DIR/custom-root"
write_install_sentinel "$sentinel_root"
canonical_root=$(CDPATH='' cd "$sentinel_root" && pwd -P)
grep -Fx 'product=herdr-mobile-relay' "$sentinel_root/.herdr-mobile-relay-installation" >/dev/null
grep -Fx "root=$canonical_root" "$sentinel_root/.herdr-mobile-relay-installation" >/dev/null

sentinel_target="$WORK_DIR/sentinel-target"
mv "$sentinel_root/.herdr-mobile-relay-installation" "$sentinel_target"
ln -s "$sentinel_target" "$sentinel_root/.herdr-mobile-relay-installation"
if (write_install_sentinel "$sentinel_root") 2>/dev/null; then
    echo "write_install_sentinel accepted a symlinked ownership sentinel" >&2
    exit 1
fi
rm "$sentinel_root/.herdr-mobile-relay-installation"
mv "$sentinel_target" "$sentinel_root/.herdr-mobile-relay-installation"

chmod 644 "$sentinel_root/.herdr-mobile-relay-installation"
if (write_install_sentinel "$sentinel_root") 2>/dev/null; then
    echo "write_install_sentinel accepted a public ownership sentinel" >&2
    exit 1
fi
chmod 600 "$sentinel_root/.herdr-mobile-relay-installation"
ln "$sentinel_root/.herdr-mobile-relay-installation" "$WORK_DIR/hard-linked-sentinel"
if (write_install_sentinel "$sentinel_root") 2>/dev/null; then
    echo "write_install_sentinel accepted a hard-linked ownership sentinel" >&2
    exit 1
fi
rm "$WORK_DIR/hard-linked-sentinel"
write_install_sentinel "$sentinel_root"

unowned_root="$WORK_DIR/unowned"
mkdir -p "$unowned_root"
printf 'personal data\n' > "$unowned_root/keep.txt"
if (write_install_sentinel "$unowned_root") 2>/dev/null; then
    echo "write_install_sentinel claimed a nonempty unowned directory" >&2
    exit 1
fi
[ -f "$unowned_root/keep.txt" ]
[ ! -e "$unowned_root/.herdr-mobile-relay-installation" ]

legacy_home="$WORK_DIR/legacy-home"
legacy_release="$legacy_home/.local/share/herdr-mobile-relay"
legacy_config="$legacy_home/.config/herdr-mobile-relay"
legacy_cache="$legacy_home/.cache/herdr-mobile-relay"
mkdir -p "$legacy_config/device-auth" "$legacy_config/push"
printf "HERDR_RELAY_TOKEN='legacy-token'\nHERDR_RELAY_INSTANCE_ID='legacy-instance'\n" > "$legacy_config/relay.env"
printf 'https://app.example.test\n' > "$legacy_config/phone-app-origin-configured"
printf '{"schema_version":1,"credentials":[]}\n' > "$legacy_config/device-auth/devices.json"
printf '[]\n' > "$legacy_config/push/subscriptions.json"
printf '{"state":"failed"}\n' > "$legacy_config/update-state.json"
printf '{"state":"idle"}\n' > "$legacy_config/app-deploy-state.json"
printf 'private-token\n' > "$legacy_config/github-token"
chmod 600 "$legacy_config/github-token"
HOME="$legacy_home"
prepare_install_roots "$legacy_release" "$legacy_config" "$legacy_cache"
test -f "$legacy_config/.herdr-mobile-relay-installation"
test -f "$legacy_cache/.herdr-mobile-relay-installation"
grep -F legacy-token "$legacy_config/relay.env" >/dev/null
test "$(cat "$legacy_config/phone-app-origin-configured")" = "https://app.example.test"
test "$(cat "$legacy_config/device-auth/devices.json")" = '{"schema_version":1,"credentials":[]}'
grep -F failed "$legacy_config/update-state.json" >/dev/null
grep -F idle "$legacy_config/app-deploy-state.json" >/dev/null

symlink_config="$WORK_DIR/symlink-config"
mkdir -p "$symlink_config"
printf "HERDR_RELAY_TOKEN='legacy-token'\n" > "$symlink_config/relay.env"
ln -s "$legacy_config/relay.env" "$symlink_config/linked.env"
if (write_install_sentinel "$symlink_config" config) 2>/dev/null; then
    echo "write_install_sentinel accepted a symlinked legacy config" >&2
    exit 1
fi
test ! -e "$symlink_config/.herdr-mobile-relay-installation"

timeout_started=$(date +%s)
if run_with_timeout 1 sleep 3; then
    echo "run_with_timeout did not time out" >&2
    exit 1
fi
timeout_finished=$(date +%s)
test "$((timeout_finished - timeout_started))" -lt 3

signal_downloader="$WORK_DIR/signal-downloader"
for signal_kind in wget curl; do
    signal_bin="$WORK_DIR/signal-bin-$signal_kind"
    mkdir -p "$signal_bin"
    for signal_command in awk dirname find head mktemp rm sed sleep tar tr uname; do
        ln -s "$(command -v "$signal_command")" "$signal_bin/$signal_command"
    done
    ln -s "$signal_downloader" "$signal_bin/$signal_kind"
done
cat > "$signal_downloader" <<'EOF'
#!/bin/sh
output=-
url=
case "${0##*/}" in
    wget)
        for arg do
            case "$arg" in
                --output-document=*) output=${arg#--output-document=} ;;
                *) url=$arg ;;
            esac
        done
        ;;
    curl)
        expect_output=0
        for arg do
            if [ "$expect_output" -eq 1 ]; then
                output=$arg
                expect_output=0
                continue
            fi
            case "$arg" in
                --output) expect_output=1 ;;
                --output=*) output=${arg#--output=} ;;
                *) url=$arg ;;
            esac
        done
        ;;
    *)
        exit 1
        ;;
esac
hang() {
    printf '%s\n' "$$" > "$DOWNLOAD_PID_FILE"
    trap 'exit 143' INT TERM
    while :; do
        sleep 1
    done
}
case "$url" in
    *commits/*)
        if [ "$DOWNLOAD_HANG_STAGE" = commits ]; then
            hang
        fi
        data='{"sha":"0123456789abcdef0123456789abcdef01234567"}'
        ;;
    *checksums.txt)
        data='placeholder'
        ;;
    *tar.gz)
        if [ "$DOWNLOAD_HANG_STAGE" = archive ]; then
            hang
        fi
        data=placeholder
        ;;
    *)
        exit 1
        ;;
esac
if [ "$output" = "-" ]; then
    printf '%s' "$data"
else
    printf '%s\n' "$data" > "$output"
fi
EOF
chmod 700 "$signal_downloader"

run_signal_install() {
    signal_kind=$1
    signal_stage=$2
    signal_root="$WORK_DIR/signal-$signal_kind-$signal_stage"
    signal_bin="$WORK_DIR/signal-bin-$signal_kind"
    signal_tmp="$signal_root/tmp"
    signal_home="$signal_root/home"
    signal_pid_file="$signal_root/downloader.pid"
    signal_log="$signal_root/install.log"
    mkdir -p "$signal_tmp" "$signal_home"
    (
        PATH="$signal_bin" \
        HOME="$signal_home" \
        TMPDIR="$signal_tmp" \
        VERSION=1.2.3 \
        DOWNLOAD_HANG_STAGE="$signal_stage" \
        DOWNLOAD_PID_FILE="$signal_pid_file" \
        /bin/sh "$REPO_DIR/install.sh" >"$signal_log" 2>&1
    ) &
    signal_installer_pid=$!
    signal_wait=0
    while [ ! -s "$signal_pid_file" ] && [ "$signal_wait" -lt 10 ]; do
        sleep 1
        signal_wait=$((signal_wait + 1))
    done
    if [ ! -s "$signal_pid_file" ]; then
        cat "$signal_log" >&2 || true
        kill "$signal_installer_pid" 2>/dev/null || true
        wait "$signal_installer_pid" 2>/dev/null || true
        echo "installer signal test did not reach $signal_kind $signal_stage download" >&2
        return 1
    fi
    signal_downloader_pid=$(cat "$signal_pid_file")
    kill -TERM "$signal_installer_pid"
    if wait "$signal_installer_pid"; then
        signal_status=0
    else
        signal_status=$?
    fi
    if [ "$signal_status" -ne 143 ]; then
        cat "$signal_log" >&2 || true
        echo "installer did not exit with SIGTERM status: $signal_status" >&2
        return 1
    fi
    if kill -0 "$signal_downloader_pid" 2>/dev/null; then
        kill -KILL "$signal_downloader_pid" 2>/dev/null || true
        echo "installer left the $signal_kind downloader running" >&2
        return 1
    fi
    test -z "$(find "$signal_tmp" -mindepth 1 -maxdepth 1 -print -quit)"
}

run_signal_install wget commits
run_signal_install wget archive
run_signal_install curl commits
run_signal_install curl archive

(
    export HOME="$WORK_DIR/version-home" XDG_CONFIG_HOME="$WORK_DIR/version-config" XDG_CACHE_HOME="$WORK_DIR/version-cache"
    export INSTALL_ROOT="$WORK_DIR/version-install" BIN_DIR="$WORK_DIR/version-bin" WORK_DIR
    unset VERSION ALLOW_DOWNGRADE HERDR_RELAY_ENV HERDR_PLUGIN_CONFIG_DIR HERDR_RELAY_BACKEND
    resolve_install_roots
    prepare_install_roots "$INSTALL_ROOT" "$config_root" "$cache_root"

    mkdir -p "$WORK_DIR/bundle" "$INSTALL_ROOT/releases/previous"
    previous_manifest="$INSTALL_ROOT/releases/previous/release-manifest.json"
    ln -s releases/previous "$INSTALL_ROOT/current"
    cat > "$WORK_DIR/bundle/herdr-mobile-relay" <<'EOF'
#!/bin/sh
case "$1" in
    verify-release|seal-release|prune-releases) exit 0 ;;
    activate-release) ln -sfn "$3" "$2/current" ;;
    *) exit 1 ;;
esac
EOF
    chmod +x "$WORK_DIR/bundle/herdr-mobile-relay"
    cat > "$WORK_DIR/reinstall.sh" <<'EOF'
. "$WORK_DIR/install-functions.sh"
herdr_download_token=
fetch_json() { printf '{"sha":"%040d"}\n' 0; }
fetch() {
    case "$1" in
        */checksums.txt)
            printf '{\n  "version": "%s",\n  "revision": "%040d"\n}\n' "$version" 0 > "$WORK_DIR/bundle/release-manifest.json"
            tar -czf "$WORK_DIR/bundle.tar.gz" -C "$WORK_DIR/bundle" .
            printf '%s  %s\n' "$(sha256_file "$WORK_DIR/bundle.tar.gz")" "$archive" > "$2"
            ;;
        *) cp "$WORK_DIR/bundle.tar.gz" "$2" ;;
    esac
}
main "$@"
EOF
    printf '{"schema":1,"version":"1.10.0","revision":"fixture","target":"linux/amd64","files":{"herdr-mobile-relay":"fixture"}}\n' > "$previous_manifest"
    if sh "$WORK_DIR/reinstall.sh" 1.9.9 > "$WORK_DIR/refusal" 2>&1; then exit 1; fi
    grep -F 'could not determine the current release version' "$WORK_DIR/refusal"
    test "$(readlink "$INSTALL_ROOT/current")" = releases/previous

    printf '{\n  "version": "1.10.0"\n}\n' > "$previous_manifest"
    if sh "$WORK_DIR/reinstall.sh" 1.9.9 > "$WORK_DIR/refusal" 2>&1; then exit 1; fi
    grep -F 'refusing to downgrade from 1.10.0 to 1.9.9' "$WORK_DIR/refusal"
    test "$(readlink "$INSTALL_ROOT/current")" = releases/previous

    cat > "$WORK_DIR/old-worker.go" <<'EOF'
package main
import ("os"; "os/exec"; "syscall")
func main() {
    lock, err := os.OpenFile(os.Args[1], os.O_CREATE|os.O_RDWR, 0600)
    if err != nil { panic(err) }
    defer lock.Close()
    if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil { panic(err) }
    cmd := exec.Command("sh", os.Args[2:]...)
    cmd.Stderr = os.Stderr
    if err := cmd.Run(); err != nil { panic(err) }
}
EOF
    GOTOOLCHAIN=local "$go_tool" run "$WORK_DIR/old-worker.go" "$INSTALL_ROOT/update.lock" "$WORK_DIR/reinstall.sh" 1.10.0
    grep -F '"version": "1.10.0"' "$INSTALL_ROOT/current/release-manifest.json"
    printf '{"version":"1.10.0"}\n' > "$INSTALL_ROOT/current/release-manifest.json"
    ALLOW_DOWNGRADE=1 sh "$WORK_DIR/reinstall.sh" 1.9.9
    grep -F '"version": "1.9.9"' "$INSTALL_ROOT/current/release-manifest.json"
    ALLOW_DOWNGRADE=1 sh "$WORK_DIR/reinstall.sh"
    grep -F "\"version\": \"$RELEASE_VERSION\"" "$INSTALL_ROOT/current/release-manifest.json"
)

echo "install shell tests passed"
