#!/usr/bin/env bash
set -euo pipefail

REPO_DIR="$(cd "$(dirname "$0")/.." && pwd)"
WORK="$(mktemp -d "${TMPDIR:-/tmp}/herdr-restart-test.XXXXXX")"
trap 'rm -rf "$WORK"' EXIT
export HOME="$WORK/home" XDG_CONFIG_HOME="$WORK/config" PATH="$WORK/bin:$PATH" LOG="$WORK/restarts"
export HERDR_RELAY_ENV="$WORK/inherited.env" HERDR_RELAY_BACKEND=rex PLATFORM
printf 'HERDR_RELAY_BACKEND=rex\n' > "$HERDR_RELAY_ENV"
units="$HOME/.config/systemd/user"
agents="$HOME/Library/LaunchAgents"
mkdir -p "$units" "$agents" "$WORK/bin"
printf '#!/bin/sh\necho "$PLATFORM"\n' > "$WORK/bin/uname"
printf '#!/bin/sh\necho 501\n' > "$WORK/bin/id"
for tool in systemctl launchctl; do
    cat > "$WORK/bin/$tool" <<'EOF'
#!/bin/sh
[ "${HERDR_RELAY_ENV:-}" != "${HOME%/*}/inherited.env" ] || exit 1
case "$*" in
    '--user is-active --quiet '*|'print '*)
        case "$*" in *herdr-mobile-relay-rex.service) exit 1 ;; esac
        state=${SERVICE_STATE:-active}
        if [ "$PLATFORM" = Darwin ]; then
            if [ "$state" = active ]; then state=running; else state="not running"; fi
            printf '\tstate = %s\n' "$state"
        else
            [ "$state" = active ]
        fi
        ;;
    '--user restart '*|'kickstart -k '*) printf '%s\n' "$3" | sed 's@.*/@@;s/^com\.//' >> "$LOG" ;;
    *) exit 1 ;;
esac
EOF
done
chmod +x "$WORK/bin/"*
for suffix in '' -hc -rex; do
    printf 'checkout service\n' > "$units/herdr-mobile-relay$suffix.service"
    printf 'checkout service\n' > "$agents/com.herdr-mobile-relay$suffix.service.plist"
done

for PLATFORM in Linux Darwin; do
    : > "$LOG"
    output="$(bash "$REPO_DIR/relay/restart-services.sh")"
    test "$(<"$LOG")" = $'herdr-mobile-relay.service\nherdr-mobile-relay-hc.service'
    test "$output" = $'herdr: restarted\nhc: restarted\nrex: skipped (no active service)'

    : > "$LOG"
    bash "$REPO_DIR/relay/restart-services.sh" --except herdr
    test "$(<"$LOG")" = herdr-mobile-relay-hc.service

    : > "$LOG"
    bash "$REPO_DIR/relay/restart-services.sh" --first hc
    test "$(<"$LOG")" = $'herdr-mobile-relay-hc.service\nherdr-mobile-relay.service'

    for state in inactive failed; do
        : > "$LOG"
        SERVICE_STATE="$state" bash "$REPO_DIR/relay/restart-services.sh" --first hc
        test ! -s "$LOG"

        SERVICE_STATE="$state" bash "$REPO_DIR/relay/restart-services.sh" --retry hc
        test "$(<"$LOG")" = herdr-mobile-relay-hc.service
    done
done

rm "$units/herdr-mobile-relay-hc.service" "$agents/com.herdr-mobile-relay-hc.service.plist"
for PLATFORM in Linux Darwin; do
    : > "$LOG"
    bash "$REPO_DIR/relay/restart-services.sh" --except herdr
    test ! -s "$LOG"
done

echo 'restart services shell tests passed'
