#!/usr/bin/env bash
set -euo pipefail

REPO_DIR="$(cd "$(dirname "$0")/.." && pwd)"
WORK_DIR="$(mktemp -d "${TMPDIR:-/tmp}/herdr-configure-app-deploy-test.XXXXXX")"
trap 'status=$?; rm -rf "$WORK_DIR"; exit $status' EXIT

export HERDR_RELAY_BACKEND=herdr
unset HERDR_RELAY_ENV HERDR_GATEWAY_URL
unset GH_TOKEN GITHUB_TOKEN
unset CLOUDFLARE_API_TOKEN CLOUDFLARE_ACCOUNT_ID HERDR_APP_DEPLOY_ATTACH_DOMAIN HERDR_APP_DEPLOY_ORIGIN

# shellcheck source=../relay/common.sh
. "$REPO_DIR/relay/common.sh"
# shellcheck source=lib.sh
. "$REPO_DIR/tests/lib.sh"

# A phone-app origin no Pages project serves used to demand a project that
# could not exist, with no way out but killing the pane.
DEPLOY_HOME="$WORK_DIR/deploy-home"
DEPLOY_BIN="$WORK_DIR/deploy-bin"
DEPLOY_ENV="$DEPLOY_HOME/relay.env"
export HOME="$DEPLOY_HOME" XDG_CONFIG_HOME="$DEPLOY_HOME/config" XDG_CACHE_HOME="$DEPLOY_HOME/cache" PATH="$DEPLOY_BIN:$PATH"
export HERDR_RELAY_BIN="$DEPLOY_BIN/relay-stub" HERDR_APP_DEPLOY_NODE_DIR="$DEPLOY_BIN"
export PAGES_LOG="$WORK_DIR/pages-log" SERVICE_LOG="$WORK_DIR/service-log"
UNIT_DIR="$HOME/.config/systemd/user"
mkdir -p "$UNIT_DIR" "$DEPLOY_BIN"
install_unit() {
    printf 'Environment="HERDR_RELAY_ENV=%s"\n' "$2" > "$UNIT_DIR/herdr-mobile-relay$1.service"
}
install_unit '' "$DEPLOY_ENV"
write_stub "$DEPLOY_BIN/uname" <<'EOF'
#!/bin/sh
echo "${TEST_OS:-Linux}"
EOF
write_stub "$DEPLOY_BIN/launchctl" <<'EOF'
#!/bin/sh
case "$1" in
    print) exit 0 ;;
    kickstart) echo "${3##*/}" >> "$SERVICE_LOG" ;;
    *) exit 1 ;;
esac
EOF
write_stub "$DEPLOY_BIN/systemctl" <<'EOF'
#!/bin/sh
case "$*" in
    *is-active*) [ "$4" != "${INACTIVE:-}" ] ;;
    *show*) [ "$5" = "${STALE_SERVICE:-}" ] && echo 1234 ;;
    *restart*) echo "$3" >> "$SERVICE_LOG"; [ "$3" != "${FAIL_RESTART:-}" ] ;;
    *) exit 1 ;;
esac
EOF
write_stub "$DEPLOY_BIN/mv" <<'EOF'
#!/bin/sh
[ "$2" != "${FAIL_WRITE:-}" ] || exit 1
exec /bin/mv "$@"
EOF
write_stub "$DEPLOY_BIN/sleep" <<'EOF'
#!/bin/sh
exit 0
EOF
printf '{"web_hash":"abc"}\n' > "$DEPLOY_BIN/release-manifest.json"
printf "HERDR_RELAY_TOKEN='deploy-token'\n" > "$DEPLOY_ENV"
write_stub "$DEPLOY_BIN/relay-stub" <<'EOF'
#!/bin/sh
case "$1 $2" in
    "version --json") printf '{"version":"1.2.3","revision":"abcdef"}\n' ;;
    verify-readiness*) grep -q ready && [ -z "${FAIL_READY:-}" ] ;;
    app-deploy-check*)
        [ "$2" = "$HERDR_APP_DEPLOY_ORIGIN" ] && [ "$HERDR_CLOUDFLARE_PAGES_PROJECT" = herdr-0cv ] || exit 1
        if [ -n "${APP_DEPLOY_CHECK_FAIL:-}" ]; then
            echo 'Web bundle hash mismatch' >&2
            exit 1
        fi
        ;;
    "normalize-origin --allow-loopback-http")
        host="${3#https://}"
        printf 'https://%s\n' "${host#http://}"
        ;;
    "pages-projects list") printf '  herdr-0cv (herdr-0cv.pages.dev, app.example.test)\n' ;;
    "pages-projects names") printf 'herdr-0cv\n' ;;
    "pages-projects matching")
        if [ "$3" = "https://app.example.test" ] ||
            { [ -f "$DEPLOY_ATTACHED" ] && [ "$3" = "https://$(cat "$DEPLOY_ATTACHED")" ]; }; then
            printf 'herdr-0cv\n'
        fi
        exit 0
        ;;
    "pages-projects validate")
        test "$3" = herdr-0cv || exit 1
        test "$4" = "https://app.example.test" ||
            { [ -f "$DEPLOY_ATTACHED" ] && [ "$4" = "https://$(cat "$DEPLOY_ATTACHED")" ]; }
        ;;
    *) exit 2 ;;
esac
EOF
write_stub "$DEPLOY_BIN/npx" <<'EOF'
#!/bin/sh
echo list >> "$PAGES_LOG"
if [ -n "${FAIL_PAGES:-}" ]; then
    echo "Wrangler access denied: $CLOUDFLARE_API_TOKEN $CLOUDFLARE_ACCOUNT_ID" >&2
    exit 1
fi
if [ -n "${TOKEN_ONLY:-}" ]; then
    [ "$CLOUDFLARE_API_TOKEN" = "$TOKEN_ONLY" ] && [ -z "$CLOUDFLARE_ACCOUNT_ID" ] || exit 1
elif [ -n "${EXPECT_TRANSFER:-}" ]; then
    [ "$CLOUDFLARE_API_TOKEN:$CLOUDFLARE_ACCOUNT_ID" = 'source-secret:source-account' ] || exit 1
fi
printf '{}\n'
EOF
write_stub "$DEPLOY_BIN/node" <<'EOF'
#!/bin/sh
[ "$1" = --version ] && { echo "v26.1.0"; exit 0; }
exit 0
EOF
# Stands in for the Cloudflare API: records the attach request and reports the
# domain as served from then on.
write_stub "$DEPLOY_BIN/curl" <<'EOF'
#!/bin/sh
for argument in "$@"; do
    case "$argument" in
        */readyz) echo ready; exit 0 ;;
        */client/v4/accounts)
            [ "$CLOUDFLARE_API_TOKEN" = test-token ] || exit 1
            echo '{"id":"0123456789abcdef0123456789abcdef"}'
            exit 0
            ;;
        *"/pages/projects/"*"/domains")
            printf '%s\n' "$argument" > "$DEPLOY_ATTACH_LOG"
            ;;
        '{"name":"'*)
            printf '%s' "$argument" | sed 's/.*"name":"//;s/".*//' > "$DEPLOY_ATTACHED"
            ;;
    esac
done
printf '{"success":true}\n'
EOF
chmod 700 "$DEPLOY_BIN/npx"
DEPLOY_ATTACHED="$WORK_DIR/attached-domain"
DEPLOY_ATTACH_LOG="$WORK_DIR/attach-url"
export DEPLOY_ATTACHED DEPLOY_ATTACH_LOG
cp "$REPO_DIR/relay/configure-app-deploy.sh" "$REPO_DIR/relay/common.sh" "$WORK_DIR/"

write_stub "$WORK_DIR/service.sh" <<'EOF'
#!/bin/sh
[ "$1" = install ] || exit 1
echo "install $HERDR_RELAY_BACKEND" >> "$SERVICE_LOG"
[ "${FAIL_RESTART:-}" != "herdr-mobile-relay-$HERDR_RELAY_BACKEND.service" ]
EOF

run_configure_app_deploy() {
    : > "$SERVICE_LOG"
    printf '%b' "$1" | HERDR_RELAY_ENV="$DEPLOY_ENV" bash "$WORK_DIR/configure-app-deploy.sh" 2>&1
}

expect_service_install() {
    printf 'install herdr\n' | diff -u - "$SERVICE_LOG"
}

DEPLOY_OUTPUT="$(run_configure_app_deploy 'unserved.example.test\nq\n' || true)"
test ! -s "$SERVICE_LOG"
case "$DEPLOY_OUTPUT" in
    *"No Pages project above serves https://unserved.example.test"*"Configuration cancelled."*) ;;
    *)
        echo "app deploy did not explain or escape an unservable origin" >&2
        printf '%s\n' "$DEPLOY_OUTPUT" >&2
        exit 1
        ;;
esac
if grep -q 'HERDR_CLOUDFLARE_PAGES_PROJECT' "$DEPLOY_ENV"; then
    echo "a cancelled app deploy configuration still wrote to relay.env" >&2
    exit 1
fi

# Correcting the origin at that second chance has to get past the origin problem
# and reach the project question, which is itself escapable. Prompts are
# invisible here because bash prints them only to a terminal, so the evidence is
# what the run did: it stopped at the project step without complaining about the
# origin again, and wrote nothing.
DEPLOY_OUTPUT="$(run_configure_app_deploy 'unserved.example.test\napp.example.test\nq\n' || true)"
test ! -s "$SERVICE_LOG"
reject "$DEPLOY_OUTPUT" "No Pages project serves https://app.example.test either"
expect "$DEPLOY_OUTPUT" "Configuration cancelled."
if grep -q 'HERDR_CLOUDFLARE_PAGES_PROJECT' "$DEPLOY_ENV"; then
    echo "escaping the project question still wrote to relay.env" >&2
    exit 1
fi

# The whole point of the flow: a matching origin and project are recorded.
HERDR_CLOUDFLARE_PAGES_BRANCH=ignored run_configure_app_deploy 'app.example.test\nherdr-0cv\nn\n' >/dev/null
expect_service_install
test "$(env_file_value "$DEPLOY_ENV" HERDR_CLOUDFLARE_PAGES_BRANCH)" = main
test "$(env_file_value "$DEPLOY_ENV" HERDR_APP_DEPLOY_ORIGIN)" = "https://app.example.test"
test "$(env_file_value "$DEPLOY_ENV" HERDR_CLOUDFLARE_PAGES_PROJECT)" = "herdr-0cv"
test "$(cat "$(dirname "$DEPLOY_ENV")/phone-app-origin-configured")" = "https://app.example.test"
printf 'https://relay.example.test\n' > "$(dirname "$DEPLOY_ENV")/phone-app-origin"
run_configure_app_deploy '\nherdr-0cv\nn\n' >/dev/null
expect_service_install
test "$(cat "$(dirname "$DEPLOY_ENV")/phone-app-origin-configured")" = "https://app.example.test"
test "$(cat "$(dirname "$DEPLOY_ENV")/phone-app-origin")" = "https://relay.example.test"

# With a token, the action attaches the domain itself instead of sending the
# person to the dashboard, and then records the configuration it just made
# possible.
printf "HERDR_RELAY_TOKEN='deploy-token'\n" > "$DEPLOY_ENV"
rm -f "$DEPLOY_ATTACHED" "$DEPLOY_ATTACH_LOG"
printf 'CLOUDFLARE_API_TOKEN=test-token\n' >> "$DEPLOY_ENV"
TOKEN_ONLY=test-token HERDR_APP_DEPLOY_ATTACH_DOMAIN=true \
    run_configure_app_deploy 'new.example.test\nherdr-0cv\nn\n' >/dev/null
expect_service_install
test "$(cat "$DEPLOY_ATTACHED" 2>/dev/null)" = "new.example.test" ||
    { echo "the domain was never sent to Cloudflare" >&2; exit 1; }
case "$(cat "$DEPLOY_ATTACH_LOG" 2>/dev/null)" in
    *"/accounts/0123456789abcdef0123456789abcdef/pages/projects/herdr-0cv/domains") ;;
    *)
        echo "the attach request went to the wrong endpoint" >&2
        cat "$DEPLOY_ATTACH_LOG" >&2 || true
        exit 1
        ;;
esac
test "$(env_file_value "$DEPLOY_ENV" HERDR_APP_DEPLOY_ORIGIN)" = "https://new.example.test"

# Without a token it must not pretend: it says what to set, and changes nothing.
printf "HERDR_RELAY_TOKEN='deploy-token'\n" > "$DEPLOY_ENV"
rm -f "$DEPLOY_ATTACHED" "$DEPLOY_ATTACH_LOG"
DEPLOY_OUTPUT="$(
    CLOUDFLARE_API_TOKEN=shell-only CLOUDFLARE_ACCOUNT_ID=shell-account HERDR_APP_DEPLOY_ATTACH_DOMAIN=true \
        run_configure_app_deploy 'other.example.test\nq\n' || true
)"
test ! -s "$SERVICE_LOG"
expect "$DEPLOY_OUTPUT" "set CLOUDFLARE_API_TOKEN in"
[ ! -e "$DEPLOY_ATTACHED" ] ||
    { echo "a domain was attached without a token" >&2; exit 1; }

export HERDR_RELAY_BACKEND=rex
REX_ENV="$HOME/custom rex/relay.env"
CORE_ENV="$XDG_CONFIG_HOME/herdr-mobile-relay-hc/relay.env"
mkdir -p "${REX_ENV%/*}" "${CORE_ENV%/*}" "$XDG_CONFIG_HOME/herdr-mobile-relay-rex"
: > "$XDG_CONFIG_HOME/herdr-mobile-relay-rex/relay.env"
script="$WORK_DIR/configure-app-deploy.sh"
output="$(bash "$script" </dev/null 2>&1 || true)"
expect "$output" 'Install the stable relay service'
install_unit -rex "$REX_ENV"
install_unit -hc "$CORE_ENV"
printf 'HERDR_RELAY_BACKEND=hc\nHERDR_APP_DEPLOY_ORIGIN=https://other.example.test\n' > "$CORE_ENV"
core_before="$(cksum "$CORE_ENV")"
origin=https://app.example.test
source_settings="HERDR_RELAY_INSTANCE_ID=test
HERDR_APP_DEPLOY_ORIGIN=$origin
HERDR_CLOUDFLARE_PAGES_PROJECT=herdr-0cv
HERDR_CLOUDFLARE_PAGES_BRANCH=production
HERDR_APP_DEPLOY_NPX=/missing
HERDR_APP_DEPLOY_NODE_DIR=/missing
CLOUDFLARE_API_TOKEN=source-secret
CLOUDFLARE_ACCOUNT_ID=source-account"
printf '%s\n' "$source_settings" > "$DEPLOY_ENV"
printf '%s\n' "$origin" > "$HOME/phone-app-origin-configured"
rex_origin="${REX_ENV%/*}/phone-app-origin-configured"
reset_rex() {
    printf 'HERDR_RELAY_BACKEND=rex\nHERDR_RELAY_INSTANCE_ID=rex-test\n' > "$REX_ENV"
    (select_instance rex && ensure_relay_env "$REX_ENV")
    echo https://old.example.test > "$rex_origin"
    : > "$SERVICE_LOG"
    : > "$PAGES_LOG"
}
reset_rex
interactive() {
    python3 - "$script" "$1" <<'PY'
import os, pty, subprocess, sys
master, slave = pty.openpty()
p = subprocess.Popen(['bash', sys.argv[1]], stdin=slave, stderr=subprocess.STDOUT)
os.write(master, sys.argv[2].encode().decode('unicode_escape').encode() + b'\x04')
sys.exit(p.wait(timeout=15))
PY
}

failed_move() {
    local before
    before="$(cksum "$REX_ENV" "$DEPLOY_ENV" "$rex_origin")"
    if output="$(interactive "$1")"; then echo 'unexpected move success' >&2; exit 1; fi
    reject "$output" source-secret
    reject "$output" source-account
    reject "$output" 'Moved ownership'
    test "$before" = "$(cksum "$REX_ENV" "$DEPLOY_ENV" "$rex_origin")"
}
move='app.example.test\n\n\nn\n'
for answer in 'n\n' 'q\n' ''; do
    failed_move "app.example.test\n$answer"
    expect "$output" 'Move ownership? [Y/n]'
    expect "$output" 'Move cancelled'
done
output="$(printf 'app.example.test\ny\n\nn\n' | bash "$script" 2>&1 || true)"
expect "$output" 'interactive terminal'
test ! -s "$PAGES_LOG"
test ! -s "$SERVICE_LOG"
failed_move 'unserved.example.test\napp.example.test\nn\n'
expect "$output" 'Move cancelled'
printf 'list\n' | diff -u - "$PAGES_LOG"
printf 'HERDR_APP_DEPLOY_ORIGIN=https://different.example.test\n' >> "$REX_ENV"
failed_move "$move"
expect "$output" 'already owns'
reset_rex
printf 'CLOUDFLARE_API_TOKEN=dest-secret\nCLOUDFLARE_ACCOUNT_ID=dest-account\n' >> "$REX_ENV"
failed_move "$move"
expect "$output" 'Conflicting'
reject "$output" dest-secret
test ! -s "$PAGES_LOG"
reset_rex
export EXPECT_TRANSFER=1
FAIL_PAGES=1 failed_move "$move"
expect "$output" 'could not list Pages projects'
expect "$output" 'Wrangler access denied:'
test ! -s "$SERVICE_LOG"
for failure in FAIL_RESTART FAIL_READY; do
    reset_rex
    export "$failure=herdr-mobile-relay-rex.service"
    failed_move "$move"
    unset "$failure"
    expect "$output" 'Restoring'
    printf 'install rex\ninstall rex\n' | diff -u - "$SERVICE_LOG"
done
reset_rex
APP_DEPLOY_CHECK_FAIL=1 failed_move "$move"
expect "$output" 'Web bundle hash mismatch'
expect "$output" 'Restoring'
printf 'install rex\ninstall rex\n' | diff -u - "$SERVICE_LOG"
reset_rex
FAIL_WRITE="$(canonical_file_path "$rex_origin")" failed_move "$move"
expect "$output" 'Restoring'
printf 'install rex\ninstall rex\n' | diff -u - "$SERVICE_LOG"
test -z "$(find "${rex_origin%/*}" -name 'phone-app-origin-configured.tmp.*')"
reset_rex
output="$(FAIL_WRITE="$DEPLOY_ENV" interactive "$move" || true)"
expect "$output" 'Rerun Configure App Deployment on Rex'
reject "$output" 'Moved ownership'
test "$(env_file_value "$REX_ENV" CLOUDFLARE_API_TOKEN)" = source-secret
test "$(cat "$rex_origin")" = "$origin"
test "$(cat "$DEPLOY_ENV")" = "$source_settings"
: > "$SERVICE_LOG"
output="$(INACTIVE=herdr-mobile-relay.service interactive '\n\n\nn\n')"
expect "$output" 'Move ownership? [Y/n]'
expect "$output" 'CLOUDFLARE_API_TOKEN and CLOUDFLARE_ACCOUNT_ID'
expect "$output" 'Moved ownership'
reject "$output" source-secret
printf 'install rex\n' | diff -u - "$SERVICE_LOG"
test "$(cat "$DEPLOY_ENV")" = HERDR_RELAY_INSTANCE_ID=test
test "$(cat "$HOME/phone-app-origin-configured")" = "$origin"
test "$(env_file_value "$REX_ENV" CLOUDFLARE_ACCOUNT_ID)" = source-account
reset_rex
printf '%s\n' "${source_settings%$'\n'CLOUDFLARE_ACCOUNT_ID=*}" > "$DEPLOY_ENV"
output="$(INACTIVE=herdr-mobile-relay-rex.service TOKEN_ONLY=source-secret interactive "$move")"
expect "$output" 'Credentials to move: CLOUDFLARE_API_TOKEN.'
expect "$output" 'Production branch: production'
test "$(env_file_value "$REX_ENV" HERDR_CLOUDFLARE_PAGES_BRANCH)" = production
expect "$output" 'Moved ownership'
printf 'install rex\nherdr-mobile-relay.service\n' | diff -u - "$SERVICE_LOG"
test "$(env_file_value "$REX_ENV" CLOUDFLARE_API_TOKEN)" = source-secret
test -z "$(env_file_value "$REX_ENV" CLOUDFLARE_ACCOUNT_ID)"
test "$(cat "$DEPLOY_ENV")" = HERDR_RELAY_INSTANCE_ID=test
reset_rex
printf 'CLOUDFLARE_API_TOKEN=source-secret\nHERDR_CLOUDFLARE_PAGES_BRANCH=live\n' >> "$REX_ENV"
printf 'HERDR_APP_DEPLOY_ORIGIN=%s\nCLOUDFLARE_ACCOUNT_ID=source-account\n' "$origin" > "$DEPLOY_ENV"
output="$(interactive "$move")"
expect "$output" 'Credentials to move: CLOUDFLARE_ACCOUNT_ID.'
expect "$output" 'Production branch: live'
test "$(env_file_value "$REX_ENV" HERDR_CLOUDFLARE_PAGES_BRANCH)" = live
test "$(env_file_value "$REX_ENV" CLOUDFLARE_API_TOKEN)" = source-secret
test "$(env_file_value "$REX_ENV" CLOUDFLARE_ACCOUNT_ID)" = source-account
test ! -s "$DEPLOY_ENV"
for failure in FAIL_RESTART STALE_SERVICE; do
    reset_rex
    printf '%s\n' "$source_settings" > "$DEPLOY_ENV"
    export "$failure=herdr-mobile-relay.service"
    output="$(interactive "$move" || true)"
    unset "$failure"
    expect "$output" 'Restart the Herdr TUI relay service'
    reject "$output" 'Moved ownership'
    test "$(cat "$DEPLOY_ENV")" = HERDR_RELAY_INSTANCE_ID=test
done
test "$(cksum "$CORE_ENV")" = "$core_before"
test -z "$(find "$HOME" -type f \( -name '*.bak*' -o -name '.relay-env.*' -o -name '*.tmp.*' \))"
test "$(grep -rl source-secret "$HOME")" = "$REX_ENV"
export TEST_OS=Darwin HERDR_RELAY_BACKEND=hc
mkdir -p "$HOME/Library/LaunchAgents"
for backend in rex hc; do
    file="$REX_ENV"
    if [ "$backend" = hc ]; then file="$CORE_ENV"; fi
    printf '<key>HERDR_RELAY_ENV</key>\n<string>%s</string>\n' "$file" \
        > "$HOME/Library/LaunchAgents/com.herdr-mobile-relay-$backend.service.plist"
done
printf 'HERDR_RELAY_BACKEND=hc\nHERDR_RELAY_INSTANCE_ID=hc-test\n' > "$CORE_ENV"
: > "$SERVICE_LOG"
output="$(interactive "$move")"
expect "$output" 'Moved ownership of https://app.example.test from Rex to herdr-core.'
printf 'install hc\ncom.herdr-mobile-relay-rex.service\n' | diff -u - "$SERVICE_LOG"
test "$(env_file_value "$CORE_ENV" CLOUDFLARE_API_TOKEN)" = source-secret
test -z "$(env_file_value "$REX_ENV" HERDR_APP_DEPLOY_ORIGIN)"
test "$(cat "$rex_origin")" = "$origin"
test "$(grep -rl source-secret "$HOME")" = "$CORE_ENV"
echo "configure-app-deploy shell tests passed"
