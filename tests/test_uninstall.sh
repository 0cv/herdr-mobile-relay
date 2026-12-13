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

write_unit() {
    printf 'Environment="HERDR_RELAY_ENV=%s/relay.env"\n' "$2" > "$1"
}

refuse_uninstall() {
    cp -R "$HOME" "$WORK_DIR/before"
    if bash "$SCRIPT_DIR/uninstall.sh" <<< y > "$WORK_DIR/refused" 2>&1; then
        echo "expected refusal: $1" >&2; exit 1
    fi
    grep -Fq "$1" "$WORK_DIR/refused"
    diff -r "$HOME" "$WORK_DIR/before"
    rm -r "$WORK_DIR/before"
    test ! -s "$FAKE_LOG"
}

: > "$FAKE_LOG"
for backend in hc rex; do
for order in installed offline; do
    export HOME="$WORK_DIR/$backend-$order" HERDR_RELEASE_ROOT="$WORK_DIR/$backend-$order/releases"
    export XDG_CONFIG_HOME="$HOME/.config" XDG_CACHE_HOME="$HOME/.cache"
    mkdir -p "$HERDR_RELEASE_ROOT" "$HOME/.config/systemd/user"
    for target in "$HERDR_RELEASE_ROOT" "$XDG_CONFIG_HOME/herdr-mobile-relay" "$XDG_CACHE_HOME/herdr-mobile-relay"; do
        mkdir -p "$target"
        printf 'product=herdr-mobile-relay\nroot=%s\n' "$(cd "$target" && pwd -P)" > "$target/.herdr-mobile-relay-installation"
        chmod 600 "$target/.herdr-mobile-relay-installation"
    done
    printf 'TUI env sentinel\n' > "$XDG_CONFIG_HOME/herdr-mobile-relay/keep"
    unit="$HOME/.config/systemd/user/herdr-mobile-relay.service"
    native="$XDG_CONFIG_HOME/herdr-mobile-relay-$backend"
    write_unit "$unit" "$XDG_CONFIG_HOME/herdr-mobile-relay"
    if [ "$order" = installed ]; then
        write_unit "$HOME/.config/systemd/user/herdr-mobile-relay-$backend.service" "$native"
    fi
    HERDR_RELAY_BACKEND="$backend" bash -c '. "$1"; ensure_relay_env "$HERDR_RELAY_ENV"' _ "$SCRIPT_DIR/common.sh"
    cp "$native/relay.env" "$WORK_DIR/non-owner"
    printf 'HERDR_APP_DEPLOY_ORIGIN=https://app.example.test\nCLOUDFLARE_API_TOKEN=secret\n' >> "$native/relay.env"
    HERDR_RELAY_BACKEND="$backend" refuse_uninstall 'Cloudflare → Configure App Deployment'
    cp "$WORK_DIR/non-owner" "$native/relay.env"
    if [ "$backend" = rex ]; then
        for parent in "$native" "$XDG_CACHE_HOME/herdr-mobile-relay-rex"; do
            mkdir "$parent/tui"
            printf 'HERDR_RELAY_TOKEN=paired\n' > "$parent/tui/relay.env"
            write_unit "$unit" "$parent/tui"
            HERDR_RELAY_BACKEND=rex refuse_uninstall "protected path $parent/tui"
            rm -r "$parent/tui"
        done
        write_unit "$unit" "$XDG_CONFIG_HOME/herdr-mobile-relay"
    fi
    printf 'y\n' | HERDR_RELAY_BACKEND="$backend" bash "$SCRIPT_DIR/uninstall.sh" > "$WORK_DIR/core-uninstall"
    test -d "$HERDR_RELEASE_ROOT"
    test ! -e "$XDG_CONFIG_HOME/herdr-mobile-relay-$backend"
    test ! -e "$XDG_CACHE_HOME/herdr-mobile-relay-$backend"
    grep -Fx 'TUI env sentinel' "$XDG_CONFIG_HOME/herdr-mobile-relay/keep"
    grep -Fq "$XDG_CONFIG_HOME/herdr-mobile-relay/relay.env" "$unit"
    case "$backend" in
        rex) grep -Fxq 'Remove only the Rex relay' "$WORK_DIR/core-uninstall" ;;
        hc) grep -Fxq 'Remove only the herdr-core relay' "$WORK_DIR/core-uninstall" ;;
    esac
    if grep -Eq 'Removing Herdr plugin|full uninstall' "$WORK_DIR/core-uninstall"; then exit 1; fi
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
write_unit "$units/herdr-mobile-relay-rex.service" "$rex"
printf 'HERDR_RELAY_TOKEN=paired\n' > "$rex/relay.env"
printf 'voice\n' > "$cache/speech/voice"
touch "$cache/unknown"
mark_dir() {
    mkdir -p "$1"
    printf 'product=herdr-mobile-relay\nroot=%s\n' "$(cd "$1" && pwd -P)" > "$1/.herdr-mobile-relay-installation"
    chmod 600 "$1/.herdr-mobile-relay-installation"
}
mark_dir "$rex"
mark_dir "$HOME/custom-rex"
printf 'HERDR_RELAY_BACKEND=rex\n' > "$HOME/custom-rex/relay.env"
write_unit "$units/herdr-mobile-relay-rex.service" "$HOME/custom-rex"
HERDR_RELAY_BACKEND=rex HERDR_RELAY_ENV="$rex/relay.env" refuse_uninstall 'different relay configuration'
HERDR_RELAY_BACKEND=rex bash "$SCRIPT_DIR/uninstall.sh" <<< y > "$WORK_DIR/removed"
test ! -e "$HOME/custom-rex"
test ! -e "$units/herdr-mobile-relay-rex.service"
grep -Fxq 'HERDR_RELAY_TOKEN=paired' "$rex/relay.env"
write_unit "$units/herdr-mobile-relay-rex.service" "$rex"
mark_dir "$config"
mark_dir "$cache"
write_unit "$unit" "$config"
cp "$unit" "$WORK_DIR/unit"
printf 'HERDR_RELAY_TOKEN=tui\n' > "$config/relay.env"
mkdir "$config/rex" "$config/releases"
cp "$rex/relay.env" "$config/rex/relay.env"
write_unit "$units/herdr-mobile-relay-rex.service" "$config/rex"
refuse_uninstall "protected path $config/rex"
write_unit "$units/herdr-mobile-relay-rex.service" "$rex"
HERDR_RELEASE_ROOT="$config/releases" refuse_uninstall "protected path $config/releases"
mark_dir "$config/cache/herdr-mobile-relay"
mkdir "$config/cache/herdr-mobile-relay/speech"
XDG_CACHE_HOME="$config/cache" refuse_uninstall "protected path $config/cache/herdr-mobile-relay/speech"
printf 'HERDR_APP_DEPLOY_ORIGIN=https://app.example.test\nHERDR_CLOUDFLARE_PAGES_PROJECT=phone\nCLOUDFLARE_API_TOKEN=secret\nCLOUDFLARE_ACCOUNT_ID=account\n' > "$config/relay.env"
printf 'HERDR_TAILSCALE_PORT=8443\n' >> "$config/relay.env"
refuse_uninstall 'Cloudflare → Configure App Deployment'
grep -v '^HERDR_TAILSCALE_PORT=' "$config/relay.env" >> "$rex/relay.env"
cp "$rex/relay.env" "$WORK_DIR/paired"
printf 'HERDR_TAILSCALE_PORT=8443\n' > "$config/relay.env"
refuse_uninstall 'Tailscale → Turn Always on Tailscale Off'
bash "$SCRIPT_DIR/tailscale-off.sh" > "$WORK_DIR/off"
grep -q 'tailscale off --port 8443' "$FAKE_LOG"
test ! -e "$unit"
if bash "$SCRIPT_DIR/uninstall.sh" <<< y > "$WORK_DIR/refused" 2>&1; then exit 1; fi
grep -q 'HERDR_PLUGIN_CONFIG_DIR or HERDR_RELAY_ENV' "$WORK_DIR/refused"
HERDR_PLUGIN_CONFIG_DIR="$config" bash "$SCRIPT_DIR/uninstall.sh" <<< y > "$WORK_DIR/removed"
test ! -e "$config"
grep -Fxq 'plugin uninstall herdr-mobile-relay.events' "$HOME/plugin.log"
rm "$HOME/plugin.log"
: > "$FAKE_LOG"
mark_dir "$config"
cp "$WORK_DIR/unit" "$unit"
touch "$config/stable-setup.json"
refuse_uninstall 'Cloudflare → Remove Stable Tunnel'
mv "$config/stable-setup.json" "$HOME/custom-state.json"
HERDR_STABLE_STATE_FILE="$HOME/custom-state.json" refuse_uninstall 'Cloudflare → Remove Stable Tunnel'
printf "CLOUDFLARED_CONFIG='%s/manual.yml'\n" "$HOME" > "$config/relay.env"
printf 'credentials-file: "%s/credentials.json"\n' "$config" > "$HOME/manual.yml"
printf 'tunnel secret\n' > "$config/credentials.json"
refuse_uninstall "Move it and update credentials-file in $HOME/manual.yml first."
mv "$config/credentials.json" "$HOME/credentials.json"
printf 'credentials-file: credentials.json\n' > "$HOME/manual.yml"
mkdir "$cache"/{conversation-history,claude-history,uploads,audit}
touch "$cache"/{activity.jsonl,triage-state.json,triage-state.json.tmp,.activity.jsonl.1.tmp}
bash "$SCRIPT_DIR/uninstall.sh" <<< n > "$WORK_DIR/cancel"
grep -q 'Cancelled' "$WORK_DIR/cancel"
cmp "$unit" "$WORK_DIR/unit"
bash "$SCRIPT_DIR/uninstall.sh" <<< y > "$WORK_DIR/removed"
grep -Fq 'stays in your Cloudflare account' "$WORK_DIR/removed"
grep -Fq "$HOME/manual.yml" "$WORK_DIR/removed"
grep -Fxq 'credentials-file: credentials.json' "$HOME/manual.yml"
grep -Fxq 'tunnel secret' "$HOME/credentials.json"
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
mkdir "$config/cloudflare"
printf 'manual tunnel\n' > "$config/cloudflare/config.yml"
printf "CLOUDFLARED_CONFIG='%s/cloudflare/config.yml'\n" "$config" > "$config/relay.env"
cp -R "$config" "$WORK_DIR/before-tunnel"
if HERDR_PLUGIN_CONFIG_DIR="$config" bash "$SCRIPT_DIR/uninstall.sh" <<< y > "$WORK_DIR/refused" 2>&1; then
    echo "removed a config dir holding the manual tunnel config" >&2; exit 1
fi
grep -Fq "protected path $config/cloudflare/config.yml" "$WORK_DIR/refused"
diff -r "$config" "$WORK_DIR/before-tunnel"
rm -r "$config" "$WORK_DIR/before-tunnel"
mark_dir "$config"
mkdir "$config/cloudflared"
printf 'credentials-file: %s/rex.json\n' "$HOME" > "$config/cloudflared/rex.yml"
printf "CLOUDFLARED_CONFIG='%s/cloudflared/rex.yml'\n" "$config" >> "$rex/relay.env"
HERDR_PLUGIN_CONFIG_DIR="$config" refuse_uninstall "update CLOUDFLARED_CONFIG in $rex/relay.env"
printf 'credentials-file: %s/cloudflared/rex.json\n' "$config" > "$HOME/rex.yml"
printf 'tunnel secret\n' > "$config/cloudflared/rex.json"
cp "$WORK_DIR/paired" "$rex/relay.env"
printf "CLOUDFLARED_CONFIG='%s/rex.yml'\n" "$HOME" >> "$rex/relay.env"
HERDR_PLUGIN_CONFIG_DIR="$config" refuse_uninstall "update credentials-file in $HOME/rex.yml"
mv "$config/cloudflared/rex.json" "$HOME/rex.json"
printf 'credentials-file: rex.json\n' > "$HOME/rex.yml"
HERDR_PLUGIN_CONFIG_DIR="$config" bash "$SCRIPT_DIR/uninstall.sh" <<< y > "$WORK_DIR/removed"
test ! -e "$config"
grep -Fxq 'tunnel secret' "$HOME/rex.json"
cp "$WORK_DIR/paired" "$rex/relay.env"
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
grep -Fq "$rex/relay.env" "$units/herdr-mobile-relay-rex.service"
cmp "$rex/relay.env" "$WORK_DIR/paired"
export HOME="$WORK_DIR/explicit-full" HERDR_RELAY_BACKEND=herdr
export XDG_CONFIG_HOME="$HOME/.config" XDG_CACHE_HOME="$HOME/.cache" HERDR_RELEASE_ROOT="$HOME/releases"
mkdir -p "$HOME/.config/systemd/user"
mark_dir "$HERDR_RELEASE_ROOT"
mark_dir "$XDG_CONFIG_HOME/herdr-mobile-relay"
printf 'default\n' > "$XDG_CONFIG_HOME/herdr-mobile-relay/keep"
PATH="$FAKE_BIN:/usr/bin:/bin" HERDR_RELAY_ENV="$HOME/missing/relay.env" bash "$SCRIPT_DIR/uninstall.sh" <<< y > "$WORK_DIR/explicit-full.out"
grep -Fxq default "$XDG_CONFIG_HOME/herdr-mobile-relay/keep"
test ! -e "$HERDR_RELEASE_ROOT"
echo "uninstall shell tests passed"
