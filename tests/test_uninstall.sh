#!/usr/bin/env bash
set -euo pipefail

REPO_DIR="$(cd "$(dirname "$0")/.." && pwd)"
WORK_DIR="$(mktemp -d "${TMPDIR:-/tmp}/herdr-uninstall-test.XXXXXX")"
trap 'status=$?; rm -rf "$WORK_DIR"; exit $status' EXIT
SCRIPT_DIR="$WORK_DIR/relay"
mkdir -p "$SCRIPT_DIR"
cp "$REPO_DIR"/relay/{uninstall,common,uninstall-systemd-user-service,service,tailscale-off}.sh "$SCRIPT_DIR/"
FAKE_BIN="$WORK_DIR/bin"
mkdir -p "$FAKE_BIN"
cat > "$FAKE_BIN/systemctl" <<'EOF'
#!/bin/sh
case "$*" in *is-active*) exit 1 ;; esac
exit 0
EOF
cat > "$FAKE_BIN/herdr" <<'EOF'
#!/bin/sh
case "$*" in
    'plugin config-dir herdr-mobile-relay.events') printf '%s\n' "${PLUGIN_DIR:-}" ;;
    'plugin uninstall herdr-mobile-relay.events') echo "$*" >> "$HOME/plugin.log"; test "${FAIL_PLUGIN:-}" != 1 ;;
    *) exit 1 ;;
esac
EOF
cat > "$FAKE_BIN/uname" <<'EOF'
#!/bin/sh
printf 'Linux\n'
EOF
cat > "$FAKE_BIN/relay" <<'EOF'
#!/bin/sh
printf '%s\n' "$*" >> "$FAKE_LOG"
[ "${FAIL_OFF:-}" != 1 ]
EOF
chmod 700 "$FAKE_BIN/systemctl" "$FAKE_BIN/herdr" "$FAKE_BIN/uname" "$FAKE_BIN/relay"
export PATH="$FAKE_BIN:$PATH"

TEST_HOME="$WORK_DIR/home"
RELEASE_ROOT="$TEST_HOME/custom/releases-root"
CONFIG_HOME="$TEST_HOME/custom/config"
CACHE_HOME="$TEST_HOME/custom/cache"
mkdir -p "$RELEASE_ROOT/releases" \
    "$CONFIG_HOME/herdr-mobile-relay" \
    "$CACHE_HOME/herdr-mobile-relay/claude-history"
touch "$CONFIG_HOME/herdr-mobile-relay/relay.env"
for target in "$RELEASE_ROOT" "$CONFIG_HOME/herdr-mobile-relay" "$CACHE_HOME/herdr-mobile-relay"; do
    canonical="$(cd "$target" && pwd -P)"
    printf 'product=herdr-mobile-relay\nroot=%s\n' "$canonical" > "$target/.herdr-mobile-relay-installation"
    chmod 600 "$target/.herdr-mobile-relay-installation"
done
mkdir -p "$RELEASE_ROOT/releases/sealed/web"
printf 'sealed release\n' > "$RELEASE_ROOT/releases/sealed/web/index.html"
chmod a-w "$RELEASE_ROOT/releases/sealed" "$RELEASE_ROOT/releases/sealed/web"

output="$(
    printf 'n\n' |
        HOME="$TEST_HOME" \
        HERDR_RELEASE_ROOT="$RELEASE_ROOT" \
        XDG_CONFIG_HOME="$CONFIG_HOME" \
        XDG_CACHE_HOME="$CACHE_HOME" \
        bash "$SCRIPT_DIR/uninstall.sh"
)"
grep -F "Cancelled." <<<"$output" >/dev/null
test -d "$RELEASE_ROOT"

outside="$WORK_DIR/outside"
mkdir -p "$outside/releases"
if printf 'n\n' |
    HOME="$TEST_HOME" \
    HERDR_RELEASE_ROOT="$outside" \
    XDG_CONFIG_HOME="$CONFIG_HOME" \
    XDG_CACHE_HOME="$CACHE_HOME" \
    bash "$SCRIPT_DIR/uninstall.sh" >/dev/null 2>&1; then
    echo "uninstall accepted a release root outside HOME" >&2
    exit 1
fi

wrong="$TEST_HOME/unrelated"
mkdir -p "$wrong/releases"
touch "$wrong/relay.env"
if printf 'n\n' |
    HOME="$TEST_HOME" \
    HERDR_RELEASE_ROOT="$wrong" \
    XDG_CONFIG_HOME="$CONFIG_HOME" \
    XDG_CACHE_HOME="$CACHE_HOME" \
    bash "$SCRIPT_DIR/uninstall.sh" >/dev/null 2>&1; then
    echo "uninstall accepted generic markers in an unrelated in-home directory" >&2
    exit 1
fi

SOURCE_CHECKOUT="$TEST_HOME/source-checkout"
mkdir -p "$SOURCE_CHECKOUT/relay"
printf "HERDR_RELAY_TOKEN='source-token'\n" > "$SOURCE_CHECKOUT/relay/.env"
printf 'source file\n' > "$SOURCE_CHECKOUT/relay/keep.txt"

printf "HERDR_TAILSCALE_PORT='8443'\n" > "$CONFIG_HOME/herdr-mobile-relay/relay.env"
export FAKE_LOG="$WORK_DIR/off.log"
if ! output="$(printf 'y\n' |
    HOME="$TEST_HOME" HERDR_RELAY_BIN="$FAKE_BIN/relay" FAIL_OFF=1 \
    HERDR_RELEASE_ROOT="$RELEASE_ROOT" \
    HERDR_PLUGIN_CONFIG_DIR="$CONFIG_HOME/herdr-mobile-relay" \
    XDG_CACHE_HOME="$CACHE_HOME" \
    bash "$SCRIPT_DIR/uninstall.sh" 2>&1)"; then
    echo "full uninstall stopped on failed off: $output" >&2; exit 1
fi
grep -q 'tailscale serve --https=8443 off' <<< "$output"
test "$(grep -c 'tailscale off --port 8443' "$FAKE_LOG")" -eq 1
test ! -e "$RELEASE_ROOT"
test ! -e "$CONFIG_HOME/herdr-mobile-relay"
test ! -e "$CACHE_HOME/herdr-mobile-relay"
test -f "$SOURCE_CHECKOUT/relay/.env"
test -f "$SOURCE_CHECKOUT/relay/keep.txt"

mkdir -p "$RELEASE_ROOT" "$CONFIG_HOME/herdr-mobile-relay" "$CACHE_HOME/herdr-mobile-relay"
for target in "$RELEASE_ROOT" "$CONFIG_HOME/herdr-mobile-relay" "$CACHE_HOME/herdr-mobile-relay"; do
    canonical="$(cd "$target" && pwd -P)"
    printf 'product=herdr-mobile-relay\nroot=%s\n' "$canonical" > "$target/.herdr-mobile-relay-installation"
    chmod 600 "$target/.herdr-mobile-relay-installation"
done
printf "HERDR_TAILSCALE_PORT='8443'\n" > "$CONFIG_HOME/herdr-mobile-relay/relay.env"
: > "$FAKE_LOG"
printf 'y\n' |
    HOME="$TEST_HOME" HERDR_RELAY_BIN="$FAKE_BIN/relay" \
    HERDR_RELEASE_ROOT="$RELEASE_ROOT" \
    HERDR_PLUGIN_CONFIG_DIR="$CONFIG_HOME/herdr-mobile-relay" \
    XDG_CACHE_HOME="$CACHE_HOME" \
    bash "$SCRIPT_DIR/uninstall.sh" > /dev/null
test "$(grep -c 'tailscale off --port 8443' "$FAKE_LOG")" -eq 1
test ! -e "$CONFIG_HOME/herdr-mobile-relay"

for backend in hc rex; do
for order in backend-first tui-first; do
    export HOME="$WORK_DIR/$backend-$order" HERDR_RELEASE_ROOT="$WORK_DIR/$backend-$order/releases"
    export XDG_CONFIG_HOME="$HOME/.config" XDG_CACHE_HOME="$HOME/.cache"
    mkdir -p "$HERDR_RELEASE_ROOT" "$HOME/.config/systemd/user"
    for target in "$HERDR_RELEASE_ROOT" "$XDG_CONFIG_HOME/herdr-mobile-relay" "$XDG_CACHE_HOME/herdr-mobile-relay"; do
        mkdir -p "$target"
        printf 'product=herdr-mobile-relay\nroot=%s\n' "$(cd "$target" && pwd -P)" > "$target/.herdr-mobile-relay-installation"
        chmod 600 "$target/.herdr-mobile-relay-installation"
    done
    printf 'TUI env sentinel\n' > "$XDG_CONFIG_HOME/herdr-mobile-relay/keep"
    printf 'TUI unit sentinel\n' > "$HOME/.config/systemd/user/herdr-mobile-relay.service"
    printf 'core unit\n' > "$HOME/.config/systemd/user/herdr-mobile-relay-$backend.service"
    HERDR_RELAY_BACKEND="$backend" bash -c '. "$1"; ensure_relay_env "$HERDR_RELAY_ENV"' _ "$SCRIPT_DIR/common.sh"
    if [ "$order" = tui-first ]; then
        if printf 'y\n' | bash "$SCRIPT_DIR/uninstall.sh" > "$WORK_DIR/refused" 2>&1; then
            echo "TUI uninstall removed a shared release" >&2; exit 1
        fi
        grep -q 'HERDR_PLUGIN_CONFIG_DIR or HERDR_RELAY_ENV' "$WORK_DIR/refused"
        rm "$XDG_CONFIG_HOME/herdr-mobile-relay-$backend/relay.env"
    fi
    printf 'y\n' | HERDR_RELAY_BACKEND="$backend" bash "$SCRIPT_DIR/uninstall.sh" > "$WORK_DIR/core-uninstall"
    test -d "$HERDR_RELEASE_ROOT"
    test ! -e "$XDG_CONFIG_HOME/herdr-mobile-relay-$backend"
    test ! -e "$XDG_CACHE_HOME/herdr-mobile-relay-$backend"
    grep -Fx 'TUI env sentinel' "$XDG_CONFIG_HOME/herdr-mobile-relay/keep"
    grep -Fx 'TUI unit sentinel' "$HOME/.config/systemd/user/herdr-mobile-relay.service"
    if grep -q 'Removing Herdr plugin' "$WORK_DIR/core-uninstall"; then exit 1; fi
    printf 'y\n' | bash "$SCRIPT_DIR/uninstall.sh" > /dev/null
    test ! -e "$HERDR_RELEASE_ROOT"
done
done
export HOME="$WORK_DIR/partial" HERDR_RELAY_BACKEND=herdr HERDR_RELAY_BIN="$FAKE_BIN/relay"
export XDG_CONFIG_HOME="$HOME/.config" XDG_CACHE_HOME="$HOME/.cache" HERDR_RELEASE_ROOT="$HOME/releases"
units="$HOME/.config/systemd/user"
unit="$units/herdr-mobile-relay.service"
rex="$XDG_CONFIG_HOME/herdr-mobile-relay-rex"
config="$HOME/custom plugin"
cache="$XDG_CACHE_HOME/herdr-mobile-relay"
link="$HOME/.local/bin/herdr-mobile-relay"
mkdir -p "$units" "$rex" "$HERDR_RELEASE_ROOT" "$HOME/.local/bin" "$cache/speech" "$config"
ln -s "$HERDR_RELEASE_ROOT/herdr-mobile-relay" "$link"
touch "$HERDR_RELEASE_ROOT/herdr-mobile-relay"
printf 'Rex service\n' > "$units/herdr-mobile-relay-rex.service"
printf 'HERDR_RELAY_TOKEN=paired\n' > "$rex/relay.env"
printf 'voice\n' > "$cache/speech/voice"
touch "$cache/unknown"
mark_dir() {
    mkdir -p "$1"
    printf 'product=herdr-mobile-relay\nroot=%s\n' "$(cd "$1" && pwd -P)" > "$1/.herdr-mobile-relay-installation"
    chmod 600 "$1/.herdr-mobile-relay-installation"
}
mark_dir "$config"
mark_dir "$cache"
printf 'Environment="HERDR_RELAY_ENV=%s/relay.env"\n' "$config" > "$unit"
cp "$unit" "$WORK_DIR/unit"
: > "$FAKE_LOG"
refuse_tui() {
    cp -R "$config" "$WORK_DIR/before"
    if bash "$SCRIPT_DIR/uninstall.sh" <<< y > "$WORK_DIR/refused" 2>&1; then
        echo "expected refusal: $1" >&2; exit 1
    fi
    grep -Fq "$1" "$WORK_DIR/refused"
    diff -r "$config" "$WORK_DIR/before"
    rm -r "$WORK_DIR/before"
    cmp "$unit" "$WORK_DIR/unit"
    test ! -s "$FAKE_LOG"
    test ! -e "$HOME/plugin.log"
}
printf 'HERDR_APP_DEPLOY_ORIGIN=https://app.example.test\nHERDR_CLOUDFLARE_PAGES_PROJECT=phone\nCLOUDFLARE_API_TOKEN=secret\nCLOUDFLARE_ACCOUNT_ID=account\n' > "$config/relay.env"
printf 'HERDR_TAILSCALE_PORT=8443\n' >> "$config/relay.env"
refuse_tui 'Cloudflare → Configure App Deployment'
grep -v '^HERDR_TAILSCALE_PORT=' "$config/relay.env" >> "$rex/relay.env"
cp "$rex/relay.env" "$WORK_DIR/paired"
printf 'HERDR_TAILSCALE_PORT=8443\n' > "$config/relay.env"
refuse_tui 'Tailscale → Turn Always on Tailscale Off'
bash "$SCRIPT_DIR/tailscale-off.sh" > "$WORK_DIR/off"
grep -q 'tailscale off --port 8443' "$FAKE_LOG"
test ! -e "$unit"
HERDR_PLUGIN_CONFIG_DIR="$config" bash "$SCRIPT_DIR/uninstall.sh" <<< y > "$WORK_DIR/removed"
test ! -e "$config"
grep -Fxq 'plugin uninstall herdr-mobile-relay.events' "$HOME/plugin.log"
rm "$HOME/plugin.log"
: > "$FAKE_LOG"
mark_dir "$config"
cp "$WORK_DIR/unit" "$unit"
touch "$config/stable-setup.json"
refuse_tui 'Cloudflare → Remove Stable Tunnel'
rm "$config/stable-setup.json"
printf 'CLOUDFLARED_CONFIG=recorded\n' > "$config/relay.env"
refuse_tui 'Cloudflare → Remove Stable Tunnel'
rm "$config/relay.env"
mkdir "$cache"/{conversation-history,claude-history,uploads,audit}
touch "$cache"/{activity.jsonl,triage-state.json,triage-state.json.tmp,.activity.jsonl.1.tmp}
bash "$SCRIPT_DIR/uninstall.sh" <<< n > "$WORK_DIR/cancel"
grep -q 'Cancelled' "$WORK_DIR/cancel"
cmp "$unit" "$WORK_DIR/unit"
bash "$SCRIPT_DIR/uninstall.sh" <<< y > "$WORK_DIR/removed"
test ! -e "$config"
test ! -e "$unit"
for entry in conversation-history claude-history uploads audit activity.jsonl triage-state.json triage-state.json.tmp .activity.jsonl.1.tmp; do
    test ! -e "$cache/$entry"
done
if HERDR_PLUGIN_CONFIG_DIR="$cache" bash "$SCRIPT_DIR/uninstall.sh" <<< y > "$WORK_DIR/refused" 2>&1; then exit 1; fi
mark_dir "$HOME/linked"
touch "$HOME/linked/keep"
ln -s "$HOME/linked" "$config"
HERDR_PLUGIN_CONFIG_DIR="$config/" bash "$SCRIPT_DIR/uninstall.sh" <<< y > "$WORK_DIR/removed"
test ! -L "$config"
test -f "$HOME/linked/keep"
mkdir "$config"
touch "$config/keep"
if HERDR_PLUGIN_CONFIG_DIR="$config" bash "$SCRIPT_DIR/uninstall.sh" <<< y > "$WORK_DIR/refused" 2>&1; then exit 1; fi
grep -q 'HERDR_PLUGIN_CONFIG_DIR or HERDR_RELAY_ENV' "$WORK_DIR/refused"
test -f "$config/keep"
mark_dir "$config"
PLUGIN_DIR="$config" bash "$SCRIPT_DIR/uninstall.sh" <<< y > "$WORK_DIR/removed"
test ! -e "$config"
mark_dir "$config"
if FAIL_PLUGIN=1 HERDR_PLUGIN_CONFIG_DIR="$config" bash "$SCRIPT_DIR/uninstall.sh" <<< y > "$WORK_DIR/manual" 2>&1; then exit 1; fi
grep -Fq 'herdr plugin uninstall herdr-mobile-relay.events' "$WORK_DIR/manual"
mark_dir "$config"
rm "$FAKE_BIN/herdr"
PATH="$FAKE_BIN:/usr/bin:/bin" HERDR_RELAY_ENV="$config/relay.env" bash "$SCRIPT_DIR/uninstall.sh" <<< y > "$WORK_DIR/manual"
grep -Fq 'herdr plugin uninstall herdr-mobile-relay.events' "$WORK_DIR/manual"
test ! -e "$config"
test -L "$link"
test -f "$link"
test -f "$cache/.herdr-mobile-relay-installation"
test -f "$cache/unknown"
grep -Fxq voice "$cache/speech/voice"
grep -Fxq 'Rex service' "$units/herdr-mobile-relay-rex.service"
cmp "$rex/relay.env" "$WORK_DIR/paired"
echo "uninstall shell tests passed"
