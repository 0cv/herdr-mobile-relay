#!/usr/bin/env bash
set -euo pipefail

usage() {
    echo "Usage: $0 [--except|--first|--retry herdr|hc|rex]" >&2
    exit 2
}

except= retry=
backends=(herdr hc rex)
if [ "$#" -ne 0 ]; then
    [ "$#" -eq 2 ] || usage
    case "$2" in herdr|hc|rex) ;; *) usage ;; esac
    case "$1" in
        --except) except="$2" ;;
        --first|--retry)
            backends=("$2")
            for backend in herdr hc rex; do
                if [ "$backend" != "$2" ]; then backends+=("$backend"); fi
            done
            if [ "$1" = --retry ]; then retry="$2"; fi
            ;;
        *) usage ;;
    esac
fi

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
unset HERDR_RELAY_ENV HERDR_RELAY_BACKEND
# shellcheck source=common.sh
. "$SCRIPT_DIR/common.sh"
require_user_service_context

restartable_service() {
    [ -f "$(relay_service_file)" ] || return 1
    [ "$backend" != "$retry" ] || return 0
    if [ "$(uname -s)" = Darwin ]; then
        local status
        status="$(launchctl print "gui/$(id -u)/$RELAY_LAUNCHD_LABEL" 2>/dev/null)" || return 1
        grep -Eq '^[[:space:]]*state = running[[:space:]]*$' <<< "$status"
    else
        installed_relay_service_active
    fi
}

for backend in "${backends[@]}"; do
    (
        if [ "$backend" = "$except" ]; then
            echo "$backend: skipped (--except)"
        elif ! select_instance "$backend" >/dev/null 2>&1 || ! restartable_service; then
            echo "$backend: skipped (no active service)"
        elif restart_installed_relay_service >/dev/null 2>&1; then
            echo "$backend: restarted"
        else
            echo "$backend: restart failed"
        fi
    )
done
