#!/usr/bin/env bash
set -euo pipefail

REPO_DIR="$(cd "$(dirname "$0")/.." && pwd)"
WORK_DIR="$(mktemp -d "${TMPDIR:-/tmp}/herdr-start-test.XXXXXX")"
trap 'status=$?; rm -rf "$WORK_DIR"; exit $status' EXIT

# shellcheck source=../relay/common.sh
. "$REPO_DIR/relay/common.sh"
# shellcheck source=lib.sh
. "$REPO_DIR/tests/lib.sh"

unset GH_TOKEN GITHUB_TOKEN
mkdir -p "$WORK_DIR/config"
ensure_relay_test_binary "$WORK_DIR"

# Quick Start must never race an installed background service for the relay
# port. It restarts that service, waits for health, and prints the existing
# endpoint's QR without launching the packaged relay binary.
START_SCRIPT_DIR="$WORK_DIR/start-scripts"
START_HOME="$WORK_DIR/start-home"
START_BIN_DIR="$START_HOME/.local/bin"
START_ENV="$WORK_DIR/config/start.env"
START_SERVICE_LOG="$WORK_DIR/start-service.log"
START_RELAY_LOG="$WORK_DIR/start-relay.log"
mkdir -p "$START_SCRIPT_DIR" "$START_BIN_DIR"
cp "$REPO_DIR/relay/common.sh" "$REPO_DIR/relay/start.sh" "$START_SCRIPT_DIR/"
printf "HERDR_RELAY_TOKEN='start-token'\nHERDR_RELAY_INSTANCE_ID='start-instance'\n" \
    > "$START_ENV"
write_stub "$START_SCRIPT_DIR/setup-link.sh" <<'EOF'
#!/bin/sh
printf '%s\n' 'setup QR printed'
EOF
write_stub "$START_BIN_DIR/systemctl" <<'EOF'
#!/bin/sh
case "$*" in
    "--user is-active --quiet herdr-mobile-relay.service")
        exit 0
        ;;
    "--user restart herdr-mobile-relay.service")
        printf 'restarted\n' > "$START_SERVICE_LOG"
        ;;
    *)
        exit 1
        ;;
esac
EOF
write_stub "$START_BIN_DIR/launchctl" <<'EOF'
#!/bin/sh
case "$1" in
    print) exit 0 ;;
    kickstart) printf 'restarted\n' > "$START_SERVICE_LOG" ;;
    *) exit 1 ;;
esac
EOF
write_stub "$START_BIN_DIR/curl" <<'EOF'
#!/bin/sh
printf '%s\n' '{"status":"ready","inventory":{"state":"ready"},"instance":"start-instance","version":"9.9.9","release_version":"9.9.9","revision":"test-revision","bundle_hash":"test-web","protocol":3}'
EOF
write_stub "$START_BIN_DIR/herdr" <<'EOF'
#!/bin/sh
exit 0
EOF
mkdir -p "$START_BIN_DIR/web"
cp "$REPO_DIR/web/release.json" "$START_BIN_DIR/web/release.json"
printf '%s\n' '{"version":"9.9.9","revision":"test-revision","web_hash":"test-web"}' \
    > "$START_BIN_DIR/release-manifest.json"
write_stub "$START_BIN_DIR/relay-bin" <<'EOF'
#!/bin/sh
case "$1" in
    version) printf '%s\n' '{"version":"9.9.9","revision":"test-revision"}'; exit 0 ;;
    verify-readiness) exec "$HERDR_TEST_RELAY_BIN" "$@" ;;
esac
printf '%s\n' "$*" >> "$START_RELAY_LOG"
exit 1
EOF
export START_SERVICE_LOG START_RELAY_LOG
START_OUTPUT="$(
    HOME="$START_HOME" \
        PATH="$START_BIN_DIR:$PATH" \
        HERDR_RELAY_BIN="$START_BIN_DIR/relay-bin" \
        HERDR_RELAY_ENV="$START_ENV" \
        bash "$START_SCRIPT_DIR/start.sh"
)"
test -f "$START_SERVICE_LOG"
test ! -e "$START_RELAY_LOG"
case "$START_OUTPUT" in
    *"Restarting the installed background relay"*"Background relay ready"*"setup QR printed"*) ;;
    *) echo "Quick Start did not reuse the installed background service" >&2; exit 1 ;;
esac

START_RELEASE="$WORK_DIR/release"
mkdir -p "$START_RELEASE/releases/test" "$WORK_DIR/quick-home" "$WORK_DIR/quick"
ln -s releases/test "$START_RELEASE/current"
cp "$START_ENV" "$WORK_DIR/quick/relay.env"
export START_BIN_DIR START_HOOK_LOG="$WORK_DIR/hooks.log"
export XDG_CACHE_HOME="$WORK_DIR/caller-cache"
write_stub "$START_RELEASE/current/herdr-mobile-relay" <<'EOF'
#!/bin/sh
printf '%s\n' "$*" >> "$START_HOOK_LOG"
echo 'codex: installed'
EOF
write_stub "$START_BIN_DIR/quick-relay" <<'EOF'
#!/bin/sh
case "$1" in
    version) echo '{"backends":["rex"]}' ;;
    setup-fragment|normalize-origin|qr) exec "$HERDR_TEST_RELAY_BIN" "$@" ;;
    serve)
        for _ in $(seq 1 15); do
            [ ! -f "$START_HOOK_LOG" ] || exit 0
            sleep 1
        done
        exit 1 ;;
    *) exit 2 ;;
esac
EOF
write_stub "$START_BIN_DIR/cloudflared" <<'EOF'
#!/bin/sh
echo 'https://fake-quick.trycloudflare.com'
exec sleep 20
EOF
write_stub "$WORK_DIR/bash-env" <<'EOF'
launchctl() { return 1; }
systemctl() { return 1; }
curl() { echo '{"Answer":[]}'; }
cloudflared() { "$START_BIN_DIR/cloudflared" "$@"; }
exec() {
    if [ "$1" = cloudflared ]; then
        shift
        set -- "$START_BIN_DIR/cloudflared" "$@"
    fi
    builtin exec "$@"
}
EOF
status=0
(
    export HOME="$WORK_DIR/quick-home" XDG_CACHE_HOME="$WORK_DIR/quick-cache"
    export BASH_ENV="$WORK_DIR/bash-env" HERDR_PHONE_APP_URL=relay
    export HERDR_RELEASE_ROOT="$START_RELEASE" HERDR_RELAY_BIN="$START_BIN_DIR/quick-relay"
    export HERDR_RELAY_ENV="$WORK_DIR/quick/relay.env" HERDR_RELAY_BACKEND=rex
    unset HERDR_DEV_TUNNEL HERDR_DEV_TRANSPORT HERDR_GATEWAY_URL HERDR_GATEWAY_SELECTION
    bash "$START_SCRIPT_DIR/start.sh"
) > "$WORK_DIR/quick-output" 2>&1 || status=$?
[ "$status" -eq 1 ] || fail "expected Quick Start to report the fake relay exiting"
QUICK_OUTPUT="$(cat "$WORK_DIR/quick-output")"
expect "$QUICK_OUTPUT" 'Relay ready!'
expect "$QUICK_OUTPUT" 'codex: installed'
expect "$QUICK_OUTPUT" 'The relay process stopped.'
[ "$(cat "$START_HOOK_LOG")" = 'agent-hooks install' ]
[ ! -e "$XDG_CACHE_HOME/herdr-mobile-relay-rex" ] || fail "Quick Start wrote to the caller's cache"
[ -f "$WORK_DIR/quick-cache/herdr-mobile-relay-rex/.herdr-mobile-relay-installation" ]

CUSTOM_ROOT_OUTPUT="$(
    export HOME="$WORK_DIR/quick-home" HERDR_RELAY_BACKEND=rex START_HOOK_LOG="$WORK_DIR/custom-root-hooks.log"
    export INSTALL_ROOT="$START_RELEASE" HERDR_RELEASE_ROOT="$WORK_DIR/previous-release"
    install_setup_agent_hooks
)"
expect "$CUSTOM_ROOT_OUTPUT" 'codex: installed'
[ "$(cat "$WORK_DIR/custom-root-hooks.log")" = 'agent-hooks install' ]

echo "start shell tests passed"
