#!/usr/bin/env bash

set +x

private_owned_file() {
    local file_identity
    [ -f "$1" ] && [ ! -L "$1" ] || return 1
    file_identity=$(stat -c '%u:%a:%h' "$1" 2>/dev/null) ||
        file_identity=$(stat -f '%u:%Lp:%l' "$1" 2>/dev/null) || return 1
    [ "$file_identity" = "$(id -u):600:1" ]
}

systemd_quoted() {
    local value="$1"
    case "$value" in *[!a-zA-Z0-9_./:=+-]*) ;; *) printf '%s' "$value"; return ;; esac
    value=${value//\\/\\\\}
    value=${value//\"/\\\"}
    value=${value//%/%%}
    if [ "${2:-}" = exec ]; then value=${value//\$/\$\$}; fi
    case "$value" in *$'\n'*|*$'\r'*) return 1 ;; esac
    printf '"%s"' "$value"
}

systemd_field() {
    local file="$1" key="$2" line value
    while IFS= read -r line || [ -n "$line" ]; do
        case "$line" in "$key="*) ;; *) continue ;; esac
        value=${line#*=}
        case "$value" in
            \"*\") value=${value#\"}; value=${value%\"} ;;
            \"*) return 1 ;;
        esac
        value=${value//\\\"/\"}
        value=${value//\\\\/\\}
        value=${value//%%/%}
        if [ "$key" = ExecStart ]; then value=${value//\$\$/\$}; fi
        if [ "$key" = Environment ]; then
            case "$value" in HERDR_RELAY_ENV=*) value=${value#HERDR_RELAY_ENV=} ;; *) continue ;; esac
        fi
        printf '%s\n' "$value"
        return 0
    done < "$file"
    return 1
}

relay_release_root() {
    printf '%s\n' "${INSTALL_ROOT:-${HERDR_RELEASE_ROOT:-${XDG_DATA_HOME:-$HOME/.local/share}/herdr-mobile-relay}}"
}


state_command() {
    "$(relay_binary)" stable-state "$@"
}

state_get() {
    state_command get "$STATE_FILE" "$1"
}

state_update() {
    state_command update "$STATE_FILE" "$@"
}

wait_for_exit() {
    local pid="$1"
    local attempts="$2"
    local attempt
    for ((attempt = 0; attempt < attempts; attempt++)); do
        if ! kill -0 "$pid" 2>/dev/null; then
            wait "$pid" 2>/dev/null || true
            return 0
        fi
        sleep 1
    done
    kill -KILL "$pid" 2>/dev/null || true
    wait "$pid" 2>/dev/null || true
}

relay_binary() {
    local binary
    local common_dir
    local packaged_binary

    common_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
    packaged_binary="$(dirname "$common_dir")/herdr-mobile-relay"
    if [ -f "$(dirname "$common_dir")/release-manifest.json" ] &&
       [ -x "$packaged_binary" ]; then
        binary="$packaged_binary"
    else
        binary="${HERDR_RELAY_BIN:-$(relay_release_root)/current/herdr-mobile-relay}"
    fi
    if [ ! -x "$binary" ]; then
        echo "✗ Verified relay release is unavailable: $binary" >&2
        echo "  Reinstall the exact plugin version; production launchers do not build or fall back." >&2
        return 1
    fi
    printf '%s\n' "$binary"
}

install_setup_agent_hooks() {
    case "$HERDR_RELAY_BACKEND" in hc|rex) ;; *) return 0 ;; esac

    local binary
    binary="$(relay_release_root)/current/herdr-mobile-relay"
    if [ ! -f "$binary" ] || [ ! -x "$binary" ]; then
        echo 'To enable Conversation for Codex, OpenCode, Omp, Cursor, Qoder and agy, run "herdr-mobile-relay agent-hooks install" from an installed release.'
        return 0
    fi
    if ! "$binary" agent-hooks install; then
        echo '⚠ Relay setup succeeded, but agent hook installation failed. Retry with herdr-mobile-relay agent-hooks install.' >&2
    fi
}

relay_backend_name() {
    case "$HERDR_RELAY_BACKEND" in
        hc) echo herdr-core ;;
        rex) echo Rex ;;
        *) echo "the Herdr TUI" ;;
    esac
}

# Older releases may silently serve the TUI instead of the requested backend.
# A missing release passes here: setup installs one, and later steps report it.
require_backend_release() {
    local binary identity

    [ "$HERDR_RELAY_BACKEND" != herdr ] || return 0
    binary="$(relay_binary 2>/dev/null)" || return 0
    identity="$("$binary" version --json 2>/dev/null)" || identity=""
    case "$identity" in
        *'"backends":'*"\"$HERDR_RELAY_BACKEND\""*) return 0 ;;
    esac
    echo "✗ The installed relay release ($(json_string_field "$identity" version)) cannot serve $(relay_backend_name)." >&2
    if [ "$HERDR_RELAY_BACKEND" = rex ]; then
        echo "  Install the latest release first (herdr plugin install 0cv/herdr-mobile-relay, or install.sh), then retry." >&2
        return 1
    fi
    echo "  Install 0.25.0 or newer first (herdr plugin install 0cv/herdr-mobile-relay, or install.sh), then retry." >&2
    return 1
}

# The plugin is installed from a git clone, so its verified release belongs to
# the repository that checkout points at: a fork or a private canary installs
# its own bundle instead of this project's. Anything that is not a plain GitHub
# owner/repo fails, leaving the installer's compiled default in place.
release_repository() {
    local checkout="$1"
    local url
    local owner_repo

    command -v git >/dev/null 2>&1 || return 1
    url="$(git -C "$checkout" remote get-url origin 2>/dev/null)" || return 1
    case "$url" in
        *github.com[:/]*) owner_repo="${url##*github.com}" ;;
        *) return 1 ;;
    esac
    owner_repo="${owner_repo#[:/]}"
    owner_repo="${owner_repo%.git}"
    case "$owner_repo" in
        */*/* | /* | */ | *[!A-Za-z0-9._/-]*) return 1 ;;
        */*) printf '%s\n' "$owner_repo" ;;
        *) return 1 ;;
    esac
}

# Resolves a key a person named at a prompt. Keys live in ~/.ssh, so a bare
# name means one of those, not a file in whatever directory the setup menu was
# started from; an explicit path, absolute or relative, is taken as typed.
ssh_key_path() {
    local entered="$1"
    local candidate

    [ -n "$entered" ] || return 1
    candidate="${entered/#\~/$HOME}"
    if [ -r "$candidate" ] && [ ! -d "$candidate" ]; then
        printf '%s\n' "$candidate"
        return 0
    fi
    case "$candidate" in
        */*) return 1 ;;
    esac
    candidate="$HOME/.ssh/$entered"
    [ -r "$candidate" ] && [ ! -d "$candidate" ] || return 1
    printf '%s\n' "$candidate"
}

relay_env_file() {
    local script_dir="$1"
    local config_dir
    local plugin_env

    if [ -n "${HERDR_RELAY_ENV:-}" ]; then
        printf '%s\n' "$HERDR_RELAY_ENV"
        return
    fi
    if [ -z "${HERDR_PLUGIN_CONFIG_DIR:-}" ]; then
        printf '%s/.env\n' "$script_dir"
        return
    fi

    config_dir="$HERDR_PLUGIN_CONFIG_DIR"
    plugin_env="$config_dir/relay.env"
    mkdir -p "$config_dir"
    chmod 700 "$config_dir"
    if [ ! -f "$plugin_env" ] && [ -f "$script_dir/.env" ]; then
        umask 077
        cp "$script_dir/.env" "$plugin_env"
        chmod 600 "$plugin_env"
    fi
    if [ ! -d "$config_dir/push" ] && [ -d "$script_dir/push" ]; then
        umask 077
        cp -R "$script_dir/push" "$config_dir/push"
        chmod -R go-rwx "$config_dir/push"
    fi
    printf '%s\n' "$plugin_env"
}

canonical_file_path() {
    local path="$1"
    local directory
    local filename

    directory="$(dirname "$path")"
    filename="$(basename "$path")"
    if [ -d "$directory" ]; then
        directory="$(cd "$directory" && pwd -P)"
    fi
    printf '%s/%s\n' "${directory%/}" "$filename"
}
yaml_scalar() {
    local key="$1"
    local config="$2"
    local value

    value="$(sed -nE "s/^[[:space:]]*-?[[:space:]]*${key}:[[:space:]]*([^#]+).*/\\1/p" "$config" | head -1)"
    value="$(printf '%s' "$value" | sed 's/[[:space:]]*$//')"
    value="${value#\"}"
    value="${value%\"}"
    value="${value#\'}"
    value="${value%\'}"
    printf '%s\n' "$value"
}

expand_config_path() {
    local path="$1"
    local config="$2"

    case "$path" in
        \~/*) path="$HOME/${path#\~/}" ;;
        \$HOME/*) path="$HOME/${path#\$HOME/}" ;;
        /*) ;;
        *) path="$(dirname "$config")/$path" ;;
    esac
    canonical_file_path "$path"
}
normalize_hostname() {
    local hostname

    hostname="$(printf '%s' "$1" | tr '[:upper:]' '[:lower:]')"
    hostname="${hostname#https://}"
    hostname="${hostname#wss://}"
    hostname="${hostname%%/*}"
    printf '%s\n' "${hostname%.}"
}

valid_hostname() {
    local hostname="$1"
    local old_ifs
    local label

    [ "${#hostname}" -le 253 ] || return 1
    case "$hostname" in
        ""|.*|*.|*..*|*[!A-Za-z0-9.-]*) return 1 ;;
    esac
    old_ifs="$IFS"
    IFS=.
    # shellcheck disable=SC2086
    set -- $hostname
    IFS="$old_ifs"
    for label in "$@"; do
        [ "${#label}" -le 63 ] || return 1
        case "$label" in
            ""|-*|*-) return 1 ;;
        esac
    done
}

read_cloudflared_relay_config() {
    local config="$1"
    local expected_port="$2"
    local configured_tunnel
    local credentials_value
    local service_url
    local origin

    if [ ! -r "$config" ]; then
        echo "✗ Cloudflare tunnel config is not readable: $config" >&2
        return 1
    fi
    if ! cloudflared tunnel --config "$config" ingress validate; then
        echo "✗ cloudflared rejected the ingress syntax in $config." >&2
        return 1
    fi

    configured_tunnel="$(yaml_scalar tunnel "$config")"
    credentials_value="$(yaml_scalar credentials-file "$config")"
    CONFIG_HOST="$(yaml_scalar hostname "$config")"
    service_url="$(yaml_scalar service "$config")"
    if [ -z "$configured_tunnel" ]; then
        echo "✗ No tunnel identifier found in $config." >&2
        return 1
    fi
    if [ -z "$credentials_value" ]; then
        echo "✗ No credentials-file found in $config." >&2
        return 1
    fi
    if [ -z "$CONFIG_HOST" ] || ! valid_hostname "$CONFIG_HOST"; then
        echo "✗ No valid ingress hostname found in $config." >&2
        return 1
    fi
    if [[ "$service_url" != http://* ]]; then
        echo "✗ The first ingress origin in $config is not an HTTP loopback service." >&2
        return 1
    fi
    origin="${service_url#http://}"
    origin="${origin%%/*}"
    case "$origin" in
        "127.0.0.1:$expected_port"|"localhost:$expected_port") ;;
        *)
            echo "✗ Ingress origin $service_url does not match HERDR_RELAY_PORT=$expected_port." >&2
            return 1
            ;;
    esac

    CREDENTIALS_PATH="$(expand_config_path "$credentials_value" "$config")"
    if [ ! -r "$CREDENTIALS_PATH" ]; then
        echo "✗ Tunnel credentials are not readable: $CREDENTIALS_PATH" >&2
        return 1
    fi
    TUNNEL_UUID="$("$(relay_binary)" stable-state credential-id "$CREDENTIALS_PATH")"
    if [[ "$configured_tunnel" =~ ^[0-9a-fA-F-]{36}$ ]] &&
       [ "$(printf '%s' "$configured_tunnel" | tr '[:upper:]' '[:lower:]')" != "$TUNNEL_UUID" ]; then
        echo "✗ Config tunnel $configured_tunnel does not match credentials for $TUNNEL_UUID." >&2
        return 1
    fi
    TUNNEL_NAME="$configured_tunnel"
}

# The origin certificate cloudflared should manage tunnels with: an explicit
# TUNNEL_ORIGIN_CERT wins, then the config's own origincert, then cloudflared's
# default location. A path is always printed even when nothing is there to read,
# because the callers differ on what an unreadable certificate means — setup
# skips its existence check, teardown refuses.
cloudflared_origin_cert() {
    local config="$1"
    local certificate_value

    if [ -n "${TUNNEL_ORIGIN_CERT:-}" ]; then
        printf '%s\n' "$TUNNEL_ORIGIN_CERT"
        return
    fi
    certificate_value="$(yaml_scalar origincert "$config")"
    if [ -n "$certificate_value" ]; then
        expand_config_path "$certificate_value" "$config"
        return
    fi
    printf '%s\n' "$HOME/.cloudflared/cert.pem"
}

cloudflare_cert_zone_name() {
    local origin_cert="$1"
    local payload
    local zone_id
    local api_token

    [ -r "$origin_cert" ] || return 1
    payload="$(
        sed -n '/BEGIN ARGO TUNNEL TOKEN/,/END ARGO TUNNEL TOKEN/p' "$origin_cert" |
            sed '1d;$d' | tr -d '\n' | base64 -d 2>/dev/null
    )" || return 1
    zone_id="$(printf '%s' "$payload" | sed -n 's/.*"zoneID":"\([^"]*\)".*/\1/p')"
    api_token="$(printf '%s' "$payload" | sed -n 's/.*"apiToken":"\([^"]*\)".*/\1/p')"
    [ -n "$zone_id" ] && [ -n "$api_token" ] || return 1
    curl --fail --silent --show-error --max-time 10 \
        -H "Authorization: Bearer $api_token" \
        "https://api.cloudflare.com/client/v4/zones/$zone_id" 2>/dev/null |
        sed -n 's/.*"result":{"id":"[^"]*","name":"\([^"]*\)".*/\1/p' | head -1
}

relogin_for_cloudflare_zone() {
    local origin_cert="$1"
    local zone="$2"
    local backup="$origin_cert.$(date +%Y%m%d%H%M%S)"

    echo "▸ Signing in to Cloudflare for $zone."
    echo "  The current certificate is kept as $backup."
    mv "$origin_cert" "$backup" || return 1
    if ! cloudflared tunnel login; then
        mv -f "$backup" "$origin_cert"
        echo "✗ Sign-in did not finish; the previous certificate is back." >&2
        return 1
    fi
    if [ ! -r "$origin_cert" ]; then
        mv -f "$backup" "$origin_cert"
        echo "✗ Sign-in produced no certificate; the previous one is back." >&2
        return 1
    fi
}

dns_has_record() {
    local hostname="$1"
    local record_type
    local response
    shift
    [ "$#" -gt 0 ] || set -- A AAAA CNAME

    for record_type in "$@"; do
        if ! response="$(curl -fsS --max-time 5 -H 'accept: application/dns-json' \
            "https://cloudflare-dns.com/dns-query?name=$hostname&type=$record_type" 2>/dev/null)"; then
            return 2
        fi
        if printf '%s' "$response" | grep -q '"Answer"'; then
            return 0
        fi
    done
    return 1
}

hostname_in_zone() {
    case "$1" in
        "$2" | *".$2") return 0 ;;
    esac
    return 1
}

ensure_hostname_in_cloudflare_zone() {
    local hostname="$1"
    local origin_cert="$2"
    local cert_zone
    local confirmation

    cert_zone="$(cloudflare_cert_zone_name "$origin_cert" || true)"
    if [ -z "$cert_zone" ]; then
        echo "▸ The Cloudflare login domain could not be read; the created route will be verified exactly."
        return 0
    fi
    if hostname_in_zone "$hostname" "$cert_zone"; then
        return 0
    fi

    echo ""
    echo "✗ The current Cloudflare login authorizes $cert_zone, not $hostname." >&2
    echo "  Continuing would create $hostname.$cert_zone instead." >&2
    case "${HERDR_STABLE_RELOGIN:-}" in
        1|true) confirmation="y" ;;
        0|false) confirmation="n" ;;
        *)
            if [ ! -t 0 ]; then
                confirmation="n"
            else
                read -r -p "Sign in to Cloudflare for ${hostname#*.} now? [Y/n] " confirmation ||
                    confirmation=""
            fi
            ;;
    esac
    case "$confirmation" in
        ""|y|Y|yes|YES) ;;
        *)
            echo "  Run 'cloudflared tunnel login' and pick the zone that owns" >&2
            echo "  $hostname, then run this again." >&2
            return 1
            ;;
    esac

    relogin_for_cloudflare_zone "$origin_cert" "${hostname#*.}" || return 1
    cert_zone="$(cloudflare_cert_zone_name "$origin_cert" || true)"
    if [ -z "$cert_zone" ] || ! hostname_in_zone "$hostname" "$cert_zone"; then
        echo "✗ The new Cloudflare login still does not authorize $hostname." >&2
        return 1
    fi
    echo "✓ Cloudflare authorized $cert_zone."
}

cloudflare_routed_hostname() {
    printf '%s\n' "$1" |
        sed -n 's/.*Added CNAME \([^ ]*\) which will route.*/\1/p;s/.*INF \([^ ]*\) is already configured.*/\1/p' |
        head -1
}

relay_service_file() {
    case "$(uname -s)" in
        Linux) printf '%s\n' "$HOME/.config/systemd/user/$RELAY_SYSTEMD_LABEL" ;;
        Darwin) printf '%s\n' "$HOME/Library/LaunchAgents/$RELAY_LAUNCHD_LABEL.plist" ;;
        *) return 1 ;;
    esac
}

other_relay_installed() {
    local suffix RELAY_SYSTEMD_LABEL RELAY_LAUNCHD_LABEL
    for suffix in '' -hc -rex; do
        [ "$suffix" != "$RELAY_INSTANCE_SUFFIX" ] || continue
        RELAY_SYSTEMD_LABEL="herdr-mobile-relay$suffix.service"
        RELAY_LAUNCHD_LABEL="com.$RELAY_SYSTEMD_LABEL"
        if [ -f "$(relay_service_file)" ]; then
            return 0
        fi
    done
    return 1
}

guard_deployment_owner() {
    local env_file service_env origin
    other_relay_installed || return 0
    service_env="$(installed_service_env_file)" || return 1
    for env_file in "$service_env" "$1"; do
        [ -f "$env_file" ] || continue
        if [ ! -r "$env_file" ]; then
            echo "Cannot check deployment settings in $env_file" >&2
            return 1
        fi
        origin="$(env_file_value "$env_file" HERDR_APP_DEPLOY_ORIGIN)" || return 1
        if [ -n "$origin" ]; then
            echo "This relay publishes the phone app. Run Cloudflare → Configure App Deployment on another relay first." >&2
            return 1
        fi
        [ "$env_file" != "$1" ] || break
    done
}

teardown_env_file() {
    local script_dir="$1" env_file="${HERDR_RELAY_ENV:-}"
    if [ -z "$env_file" ]; then
        env_file="${HERDR_PLUGIN_CONFIG_DIR:-}/relay.env"
        if [ -z "${HERDR_PLUGIN_CONFIG_DIR:-}" ] || [ ! -f "$env_file" ]; then
            env_file="$script_dir/.env"
        fi
    fi
    guard_deployment_owner "$env_file" || return 1
    relay_env_file "$script_dir"
}

relay_transport() {
    local env_file="$1"

    if [ -n "$(env_file_value "$env_file" HERDR_TAILSCALE_PORT)" ]; then
        echo tailscale
    elif [ -n "$(gateway_urls "$env_file")" ]; then
        echo gateway
    else
        echo cloudflare
    fi
}

installed_service_env_file() {
    local service_file

    case "$(uname -s)" in
        Linux)
            service_file="$(relay_service_file)"
            if [ -r "$service_file" ]; then
                systemd_field "$service_file" Environment
            fi
            ;;
        Darwin)
            service_file="$(relay_service_file)"
            if [ -r "$service_file" ]; then
                awk '
                    /<key>HERDR_RELAY_ENV<\/key>/ { found = 1; next }
                    found && /<string>/ {
                        sub(/^.*<string>/, "")
                        sub(/<\/string>.*$/, "")
                        gsub(/&quot;/, "\"")
                        gsub(/&apos;/, sprintf("%c", 39))
                        gsub(/&lt;/, "<")
                        gsub(/&gt;/, ">")
                        gsub(/&amp;/, "\\&")
                        print
                        exit
                    }
                ' "$service_file"
            fi
            ;;
    esac
}

select_instance() {
    local backend="$1"

    if [ "$backend" != herdr ]; then
        unset HERDR_RELAY_ENV HERDR_PLUGIN_CONFIG_DIR HERDR_RELAY_PORT HERDR_RELAY_PLUGIN_PORT \
            HERDR_TAILSCALE_PORT HERDR_GATEWAY_URL HERDR_GATEWAY_SELECTION CLOUDFLARED_CONFIG \
            HERDR_BIN HERDR_BIN_PATH HERDR_SOCKET_PATH
    fi
    export HERDR_RELAY_BACKEND="$backend"
    resolve_relay_instance
}

backend_service_env_file() (
    local service file
    unset HERDR_RELAY_ENV HERDR_PLUGIN_CONFIG_DIR HERDR_RELAY_PORT HERDR_GATEWAY_URL
    select_instance "$1" || return 1
    service="$(relay_service_file)" || return 1
    [ -f "$service" ] || return 0
    file="$(installed_service_env_file)" || file=""
    if [ -z "$file" ]; then
        echo "Cannot determine the configuration path from $service." >&2
        return 1
    fi
    printf '%s\n' "$file"
)

adopt_installed_service_env() {
    local service_env

    [ -z "${HERDR_RELAY_ENV:-}" ] || return 0
    service_env="$(installed_service_env_file)" || return 1
    [ -n "$service_env" ] || return 0
    export HERDR_RELAY_ENV="$service_env"
    if [ "${1:-}" = announce ]; then
        echo "Reusing the installed relay configuration:"
        echo "  $service_env"
        echo ""
    fi
}

update_launchd_release_paths() {
    local plist="$1"
    local service_wrapper="$2"
    local work_dir="$3"
    local env_file="$4"
    local plist_buddy="${HERDR_PLIST_BUDDY:-/usr/libexec/PlistBuddy}"

    [ -x "$plist_buddy" ] || {
        echo "PlistBuddy is unavailable: $plist_buddy" >&2
        return 1
    }
    "$plist_buddy" -c "Set :ProgramArguments:0 $service_wrapper" "$plist"
    "$plist_buddy" -c "Set :WorkingDirectory $work_dir" "$plist"
    "$plist_buddy" -c "Set :EnvironmentVariables:HERDR_RELAY_ENV $env_file" "$plist"
}

require_user_service_context() {
    if [ "$(id -u)" -ne 0 ]; then
        return
    fi

    echo "Refusing to manage the Herdr Mobile Relay user service as root." >&2
    echo "Run the command again as the signed-in macOS or Linux user, without sudo." >&2
    return 1
}

launchd_service_loaded() {
    local service_target="$1"
    launchctl print "$service_target" >/dev/null 2>&1
}

reload_launchd_service_definition() {
    local plist="$1"
    local label="$2"
    local domain="gui/$(id -u)"
    local service_target="$domain/$label"
    local attempt
    local unloaded=false
    local bootstrapped=false

    require_user_service_context || return 1
    [ -f "$plist" ] && [ ! -L "$plist" ] || {
        echo "Cannot reload launchd service: plist is not a regular file: $plist" >&2
        return 1
    }
    if command -v plutil >/dev/null 2>&1; then
        plutil -lint "$plist" >/dev/null || {
            echo "Cannot reload launchd service: plist validation failed: $plist" >&2
            return 1
        }
    fi

    # A migration changes ProgramArguments, WorkingDirectory, and the relay
    # environment. Unload the plist using the form used by the legacy service
    # installer, then wait until launchd has actually removed its cached job.
    if launchd_service_loaded "$service_target"; then
        if ! launchctl bootout "$domain" "$plist"; then
            launchctl bootout "$service_target" || {
                echo "Could not unload launchd service $service_target" >&2
                return 1
            }
        fi
        for attempt in 1 2 3 4 5 6 7 8 9 10; do
            if ! launchd_service_loaded "$service_target"; then
                unloaded=true
                break
            fi
            sleep 1
        done
        if [ "$unloaded" != true ]; then
            echo "Timed out waiting for launchd to unload $service_target" >&2
            return 1
        fi
    fi

    # launchd can briefly reject bootstrap while completing a bootout. Retry
    # the registration, accepting success only when the exact job is loaded.
    for attempt in 1 2 3 4 5; do
        if [ "$attempt" -eq 5 ]; then
            if launchctl bootstrap "$domain" "$plist"; then
                bootstrapped=true
            fi
        elif launchctl bootstrap "$domain" "$plist" >/dev/null 2>&1; then
            bootstrapped=true
        fi
        if [ "$bootstrapped" = true ] ||
           launchd_service_loaded "$service_target"; then
            bootstrapped=true
            break
        fi
        sleep 1
    done
    if [ "$bootstrapped" != true ]; then
        echo "Could not bootstrap launchd service $service_target" >&2
        return 1
    fi

    launchctl enable "$service_target"
    launchctl kickstart -k "$service_target"
}

installed_relay_service_active() {
    case "$(uname -s)" in
        Darwin)
            launchd_service_loaded "gui/$(id -u)/$RELAY_LAUNCHD_LABEL"
            ;;
        Linux)
            command -v systemctl >/dev/null 2>&1 &&
                systemctl --user is-active --quiet "$RELAY_SYSTEMD_LABEL"
            ;;
        *)
            return 1
            ;;
    esac
}

restart_installed_relay_service() {
    case "$(uname -s)" in
        Darwin)
            launchctl kickstart -k "gui/$(id -u)/$RELAY_LAUNCHD_LABEL"
            ;;
        Linux)
            systemctl --user restart "$RELAY_SYSTEMD_LABEL"
            ;;
        *)
            return 1
            ;;
    esac
}

assert_service_env_matches() {
    local resolved_env
    local service_env

    resolved_env="$(canonical_file_path "$1")"
    service_env="$(installed_service_env_file)"
    if [ -z "$service_env" ]; then
        return
    fi
    service_env="$(canonical_file_path "$service_env")"
    if [ "$resolved_env" = "$service_env" ]; then
        return
    fi

    echo "✗ Refusing to use a different relay configuration than the installed service." >&2
    echo "  This command resolved: $resolved_env" >&2
    echo "  Installed service uses: $service_env" >&2
    echo "  Run the matching Herdr plugin action, or explicitly set:" >&2
    echo "  HERDR_RELAY_ENV=$service_env" >&2
    return 1
}

# A pane invoked straight from herdr has to hold the terminal open long enough
# to be read. Under the setup menu it must not: the menu pauses once on the way
# back, so a second prompt here would cost two keystrokes to return.
pause_before_close() {
    [ "${HERDR_SETUP_MENU:-}" != 1 ] || return 0
    if [ -t 0 ]; then
        echo ""
        read -r -p "Press Enter to close this pane." _answer
    fi
}

# Wrangler refuses to start on an older Node, and npx only says so after a long
# download, so every candidate below is version-checked before it is offered.
NODE_MIN_MAJOR=22

node_major_version() {
    local reported
    reported="$("$1" --version 2>/dev/null)" || return 1
    reported="${reported#v}"
    reported="${reported%%.*}"
    case "$reported" in
        '' | *[!0-9]*) return 1 ;;
    esac
    printf '%s\n' "$reported"
}

# Plugin panes inherit herdr's environment, not an interactive shell's, so a
# node installed by nvm, fnm, volta, or asdf is invisible here even though the
# person's own terminal finds it: the manager's PATH entry comes from a shell rc
# this process never sources. Look where those managers actually put it, prefer
# a "current" link over a pinned version so a node upgrade does not strand the
# recording, and honour what a previous run already recorded.
node_bin_dir() {
    local env_file="${1:-}"
    local candidate
    local major
    local recorded=""
    local on_path=""

    if [ -n "$env_file" ] && [ -f "$env_file" ]; then
        recorded="$(env_file_value "$env_file" HERDR_APP_DEPLOY_NODE_DIR)"
        recorded="${recorded:-${HERDR_APP_DEPLOY_NODE_DIR:-}}"
    fi
    if on_path="$(command -v node 2>/dev/null)"; then
        on_path="$(dirname "$on_path")"
    fi
    for candidate in \
        "$recorded" \
        "$on_path" \
        "${NVM_DIR:-$HOME/.nvm}/current/bin" \
        "${FNM_DIR:-$HOME/.local/share/fnm}/aliases/default/bin" \
        "$HOME/.volta/bin" \
        "$HOME/.asdf/shims" \
        "$(ls -d "${NVM_DIR:-$HOME/.nvm}"/versions/node/*/bin 2>/dev/null | sort -V | tail -1)" \
        /opt/homebrew/bin \
        /usr/local/bin \
        "$HOME/.local/bin" \
        /usr/bin; do
        case "$candidate" in
            /*) ;;
            *) continue ;;
        esac
        [ -x "$candidate/node" ] && [ -x "$candidate/npx" ] || continue
        major="$(node_major_version "$candidate/node")" || continue
        [ "$major" -ge "$NODE_MIN_MAJOR" ] || continue
        printf '%s\n' "$candidate"
        return 0
    done
    return 1
}

# A menu reads as a wall of text when the choice and its explanation carry the
# same weight. Bold the choice, but only when a terminal will render it: piped
# output stays plain for logs and tests, and NO_COLOR is honoured.
menu_item() {
    local key="$1"
    local title="$2"

    if [ -t 1 ] && [ -z "${NO_COLOR:-}" ]; then
        printf '  \033[1m%s. %s\033[0m\n' "$key" "$title"
        return 0
    fi
    printf '  %s. %s\n' "$key" "$title"
}

generate_random_id() {
    local label="$1"
    local removed_characters="$2"

    if command -v openssl >/dev/null 2>&1; then
        openssl rand -hex 16
        return
    fi
    if command -v uuidgen >/dev/null 2>&1; then
        uuidgen | tr '[:upper:]' '[:lower:]' | tr -d "$removed_characters"
        return
    fi
    echo "Cannot generate a relay $label: install openssl or uuidgen." >&2
    return 1
}

generate_token() {
    generate_random_id token '-'
}

generate_instance_id() {
    generate_random_id "instance ID" ''
}

env_file_value() {
    local env_file="$1"
    local key="$2"

    if [ ! -f "$env_file" ]; then
        return
    fi
    (
        unset "$key"
        set -a
        # shellcheck source=/dev/null
        . "$env_file"
        set +a
        printf '%s\n' "${!key-}"
    )
}

set_env_value_atomic() {
    local env_file="$1"
    local key="$2"
    local value="$3"

    case "$value" in
        *"'"*)
            echo "Cannot write $key: single quotes are not supported in relay environment values." >&2
            return 1
            ;;
    esac

    rewrite_env_value_atomic "$env_file" "$key" "$value"
}

rewrite_env_value_atomic() {
    local env_file="$1"
    local key="$2"
    local directory
    local temp_file

    directory="$(dirname "$env_file")"
    mkdir -p "$directory"
    temp_file="$(mktemp "$directory/.relay-env.XXXXXX")"
    if [ -f "$env_file" ]; then
        grep -v "^${key}=" "$env_file" > "$temp_file" || true
    fi
    if [ "$#" -eq 3 ]; then
        printf "%s='%s'\n" "$key" "$3" >> "$temp_file"
    fi
    chmod 600 "$temp_file"
    mv "$temp_file" "$env_file"
}

remove_env_value_if_equals_atomic() {
    local env_file="$1"
    local key="$2"
    local expected="$3"
    local current

    if [ ! -f "$env_file" ]; then
        return
    fi
    current="$(env_file_value "$env_file" "$key")"
    if [ "$current" != "$expected" ]; then
        return
    fi

    rewrite_env_value_atomic "$env_file" "$key"
}

remove_env_value_atomic() {
    local env_file="$1"
    local key="$2"

    if [ ! -f "$env_file" ] || ! grep -q "^${key}=" "$env_file"; then
        return
    fi
    rewrite_env_value_atomic "$env_file" "$key"
}

persist_github_token() {
    local env_file="$1"
    local token_file
    local temp_file
    local release_token="${2:-${GH_TOKEN:-}}"

    if [ -z "$release_token" ]; then
        return 0
    fi
    token_file="$(dirname "$env_file")/github-token"
    temp_file="$(mktemp "$(dirname "$env_file")/.github-token.XXXXXX")"
    printf '%s\n' "$release_token" > "$temp_file"
    chmod 600 "$temp_file"
    mv "$temp_file" "$token_file"
    set_env_value_atomic "$env_file" HERDR_GITHUB_TOKEN_FILE "$token_file"
}

append_env_default() {
    local env_file="$1"
    local key="$2"
    local value="$3"

    if grep -q "^${key}=" "$env_file"; then
        return
    fi
    set_env_value_atomic "$env_file" "$key" "$value"
}

ensure_relay_env() {
    local env_file="$1"
    local cloudflared_config="${2:-}"
    local release_token="${3:-${GH_TOKEN:-${GITHUB_TOKEN:-}}}"
    # The raw release token lives only in the private token file from here on,
    # so no child of this shell (npx, wrangler, node, cloudflared) inherits it.
    unset GH_TOKEN GITHUB_TOKEN

    if [ "$HERDR_RELAY_BACKEND" != herdr ]; then
        umask 077
        prepare_core_directory "$(dirname "$env_file")"
        prepare_core_directory "${XDG_CACHE_HOME:-$HOME/.cache}/$RELAY_INSTANCE_NAME"
    fi
    if [ ! -f "$env_file" ]; then
        umask 077
        touch "$env_file"
        echo "Created $env_file"
    fi

    chmod 600 "$env_file"
    if [ -z "$(env_file_value "$env_file" HERDR_RELAY_TOKEN)" ]; then
        set_env_value_atomic "$env_file" HERDR_RELAY_TOKEN "$(generate_token)"
    fi
    if [ -z "$(env_file_value "$env_file" HERDR_RELAY_INSTANCE_ID)" ]; then
        set_env_value_atomic "$env_file" HERDR_RELAY_INSTANCE_ID "$(generate_instance_id)"
    fi
    if [ -n "$cloudflared_config" ]; then
        append_env_default "$env_file" CLOUDFLARED_CONFIG "$cloudflared_config"
    fi
    if [ "$HERDR_RELAY_BACKEND" != herdr ]; then
        append_env_default "$env_file" HERDR_RELAY_BACKEND "$HERDR_RELAY_BACKEND"
        append_env_default "$env_file" HERDR_RELAY_PORT "$HERDR_RELAY_PORT"
        append_env_default "$env_file" HERDR_RELAY_PLUGIN_PORT "$HERDR_RELAY_PLUGIN_PORT"
        local key keys=(HC_SOCKET_PATH HC_SOCKET HC_SESSION)
        if [ "$HERDR_RELAY_BACKEND" = rex ]; then keys=(REX_SERVER); fi
        for key in "${keys[@]}"; do
            if [ "${!key+x}" = x ]; then
                append_env_default "$env_file" "$key" "${!key}"
            fi
        done
        append_env_default "$env_file" XDG_CACHE_HOME "${XDG_CACHE_HOME:-$HOME/.cache}"
        append_env_default "$env_file" XDG_CONFIG_HOME "${XDG_CONFIG_HOME:-$HOME/.config}"
    else
        persist_github_token "$env_file" "$release_token"
    fi
}

load_relay_env() {
    local env_file="$1"
    if [ ! -f "$env_file" ]; then
        return
    fi
    local recorded
    recorded="$(env_file_value "$env_file" HERDR_RELAY_BACKEND)"
    if [ -n "$recorded" ] && [ "$recorded" != "$HERDR_RELAY_BACKEND" ]; then
        echo "HERDR_RELAY_BACKEND disagrees with $env_file." >&2
        return 1
    fi
    set -a
    # shellcheck source=/dev/null
    . "$env_file"
    set +a
    resolve_relay_instance
}

require_positive_integer() {
    case "$1" in
        ""|*[!0-9]*|0)
            echo "$2 must be a positive integer." >&2
            return 1
            ;;
    esac
}

wait_for_relay_health() {
    local port="${1:-$RELAY_DEFAULT_PORT}"
    local attempts="${2:-15}"
    local delay="${3:-1}"
    local health
    local attempt
    local expected_instance="${4:-${HERDR_RELAY_INSTANCE_ID:-}}"
    local expected_version="${5:-}"
    local expected_revision="${6:-}"
    local expected_web_hash="${7:-}"
    local binary identity manifest manifest_json
    binary="$(relay_binary)" || return 1
    if [ -z "$expected_version" ] || [ -z "$expected_revision" ]; then
        identity="$("$binary" version --json)" || return 1
        expected_version="$(json_string_field "$identity" version)"
        expected_revision="$(json_string_field "$identity" revision)"
    fi
    if [ -z "$expected_web_hash" ]; then
        manifest="$(dirname "$binary")/release-manifest.json"
        if [ ! -f "$manifest" ] || [ ! -r "$manifest" ]; then
            echo "✗ Relay release identity manifest is missing or unreadable: $manifest" >&2
            echo "  Reinstall the verified relay release before checking readiness." >&2
            return 1
        fi
        if ! manifest_json="$(cat "$manifest" 2>/dev/null)"; then
            echo "✗ Relay release identity manifest is unreadable: $manifest" >&2
            return 1
        fi
        expected_web_hash="$(json_string_field "$manifest_json" web_hash)"
        if [ -z "$expected_web_hash" ]; then
            echo "✗ Relay release identity manifest has no non-empty web_hash: $manifest" >&2
            echo "  Reinstall the verified relay release before checking readiness." >&2
            return 1
        fi
    fi
    [ -n "$expected_instance" ] && [ -n "$expected_version" ] && [ -n "$expected_revision" ] && [ -n "$expected_web_hash" ] || return 1

    if ! command -v curl >/dev/null 2>&1; then
        echo "curl is required to verify relay health." >&2
        return 1
    fi

    require_positive_integer "$attempts" "Health-check attempts" || return 1

    for ((attempt = 1; attempt <= attempts; attempt++)); do
        if health="$(curl -fsS --max-time 2 "http://127.0.0.1:$port/readyz" 2>/dev/null)" &&
           printf '%s\n' "$health" | "$binary" verify-readiness "$expected_instance" "$expected_version" "$expected_revision" "$expected_web_hash" 2>/dev/null; then
            printf '%s\n' "$health"
            return 0
        fi
        if [ "$attempt" -lt "$attempts" ]; then
            sleep "$delay"
        fi
    done

    if [ "$HERDR_RELAY_BACKEND" = hc ]; then
        echo "Start herdr-app or run hc server start for the selected HC_SESSION, then retry." >&2
    elif [ "$HERDR_RELAY_BACKEND" = rex ]; then
        echo "Open Rex and check REX_SERVER, then retry." >&2
    fi
    return 1
}

json_string_field() {
    local json="$1"
    local key="$2"
    printf '%s\n' "$json" |
        sed -n "s/.*\"$key\"[[:space:]]*:[[:space:]]*\"\\([^\"]*\\)\".*/\\1/p" |
        head -1
}

# Reads the relay's own /healthz gateway object, which reports
# {"enabled":bool,"registered":bool,"relay_id":"...","clients":int}. Only the
# registered flag is echoed; the relay id stays out of terminal output.
gateway_registration_state() {
    local health="$1"
    printf '%s\n' "$health" |
        tr -d ' \t\n' |
        sed -n 's/.*"gateway":{\([^}]*\)}.*/\1/p' |
        sed -n 's/.*"registered":\([a-z]*\).*/\1/p' |
        head -1
}

# Blocks until the relay reports a live gateway registration, so the QR is only
# printed for a relay the phone can actually reach.
wait_for_gateway_registration() {
    local port="${1:-$RELAY_DEFAULT_PORT}"
    local attempts="${2:-30}"
    local delay="${3:-1}"
    local attempt
    local health

    if ! command -v curl >/dev/null 2>&1; then
        echo "curl is required to verify the gateway registration." >&2
        return 1
    fi

    require_positive_integer "$attempts" "Gateway registration attempts" || return 1

    for ((attempt = 1; attempt <= attempts; attempt++)); do
        if health="$(curl -fsS --max-time 2 "http://127.0.0.1:$port/healthz" 2>/dev/null)"; then
            if [ "$(gateway_registration_state "$health")" = "true" ]; then
                return 0
            fi
        fi
        if [ "$attempt" -lt "$attempts" ]; then
            sleep "$delay"
        fi
    done

    return 1
}

verify_relay_release_health() {
    local health="$1"
    local expected_version="$2"
    local expected_revision="$3"
    local expected_web_hash="$4"

    local expected_instance="${5:-${HERDR_RELAY_INSTANCE_ID:-}}"
    local binary
    binary="$(relay_binary)" || return 1
    printf '%s\n' "$health" | "$binary" verify-readiness "$expected_instance" "$expected_version" "$expected_revision" "$expected_web_hash"
}

wait_for_relay_release_health() {
    local port="$1"
    local attempts="$2"
    local delay="$3"
    local expected_version="$4"
    local expected_revision="$5"
    local expected_web_hash="$6"
    local expected_instance="${7:-${HERDR_RELAY_INSTANCE_ID:-}}"

    [ -n "$expected_version" ] &&
        [ -n "$expected_revision" ] &&
        [ -n "$expected_web_hash" ] || {
            echo "Exact release health verification requires version, revision, and web hash." >&2
            return 1
        }

    require_positive_integer "$attempts" "Health-check attempts" || return 1
    wait_for_relay_health "$port" "$attempts" "$delay" "$expected_instance" "$expected_version" "$expected_revision" "$expected_web_hash"
}

# Unlike readiness, identity does not need Herdr, herdr-core or Rex to be running.
# Empty expected values accept any reported value.
wait_for_relay_identity() {
    local binary="$1" port="$2" instance="$3" version="$4" revision="$5" web_hash="$6"
    local health attempt

    [ -n "$instance" ] || return 1
    for ((attempt = 1; attempt <= 30; attempt++)); do
        if health="$(curl -fsS --max-time 2 "http://127.0.0.1:$port/healthz" 2>/dev/null)" &&
           printf '%s\n' "$health" | "$binary" verify-identity "$instance" "$version" "$revision" "$web_hash" 2>/dev/null; then
            printf '%s\n' "$health"
            return 0
        fi
        [ "$attempt" -eq 30 ] || sleep 1
    done
    return 1
}

report_inventory_failure() {
    local health
    echo "Herdr agent inventory is unavailable or the installed relay identity does not match." >&2
    health="$(curl -fsS --max-time 2 "http://127.0.0.1:$1/healthz" 2>/dev/null)" || return 0
    if [ "$(json_string_field "$health" error_code)" = protocol_mismatch ]; then
        echo "Run: herdr server live-handoff" >&2
    fi
}

# Pass "identity" to accept the public route while Herdr, herdr-core or Rex is stopped.
verify_public_readiness() {
    local env_file="$1" health="$2" check="${3:-readiness}"
    local config hostname public attempt binary path=readyz
    if [ "$check" = identity ]; then
        path=healthz
    fi
    [ "$(relay_transport "$env_file")" = cloudflare ] || return 0
    config="$(env_file_value "$env_file" CLOUDFLARED_CONFIG)"
    [ -n "$config" ] || return 0
    [ -f "$config" ] || return 1
    hostname="$(yaml_scalar hostname "$config")"
    valid_hostname "$hostname" || return 1
    binary="$(relay_binary)" || return 1
    for ((attempt = 1; attempt <= 15; attempt++)); do
        if public="$(curl -fsS --proto '=https' --max-time 5 "https://$hostname/$path" 2>/dev/null)" &&
           printf '%s\n' "$public" | "$binary" "verify-$check" \
               "$(json_string_field "$health" instance)" "$(json_string_field "$health" release_version)" \
               "$(json_string_field "$health" revision)" "$(json_string_field "$health" bundle_hash)"; then
            return 0
        fi
        [ "$attempt" -eq 15 ] || sleep 1
    done
    echo "Public health identity did not match the intended relay, or the public endpoint is unavailable; local service readiness is separate." >&2
    return 1
}

host_label() {
    hostname -s 2>/dev/null || hostname 2>/dev/null || echo relay
}

relay_host_label() {
    if [ "$HERDR_RELAY_BACKEND" = hc ]; then
        printf '%s (core)\n' "$(host_label)"
        return
    elif [ "$HERDR_RELAY_BACKEND" = rex ]; then
        printf '%s (rex)\n' "$(host_label)"
        return
    fi
    host_label
}

# The token passes through argv only for the short-lived compiled helper.
build_setup_fragment() {
    "$(relay_binary)" setup-fragment "$1" "$2" "${3:-}"
}

# The configured blind gateway base URLs as a comma-separated candidate list —
# the same shape HERDR_GATEWAY_URL takes. The relay measures healthy candidates
# concurrently; configured order breaks close ties and is the fallback when no
# probe succeeds. Empty means the relay keeps using a Cloudflare tunnel.
gateway_urls() {
    local env_file="${1:-${HERDR_RELAY_ENV:-}}"
    local raw="${HERDR_GATEWAY_URL:-}"
    local old_ifs
    local list=""
    local entry

    if [ -z "$raw" ] && [ -n "$env_file" ]; then
        raw="$(env_file_value "$env_file" HERDR_GATEWAY_URL)"
    fi
    old_ifs="$IFS"
    IFS=','
    # shellcheck disable=SC2086
    set -- $raw
    IFS="$old_ifs"
    for entry in "$@"; do
        # A URL never contains whitespace, so dropping all of it is the same as
        # trimming what a hand-edited env file leaves around a comma.
        entry="$(printf '%s' "$entry" | tr -d '[:space:]')"
        entry="${entry%/}"
        if [ -n "$entry" ]; then
            list="${list:+$list,}$entry"
        fi
    done
    printf '%s\n' "$list"
}

# The configured tie-break leader used by setup and service scripts. The live
# relay advertises its selected entry separately through status.
gateway_url() {
    local list

    list="$(gateway_urls "${1:-}")"
    printf '%s\n' "${list%%,*}"
}

# The gateway candidates this project operates for the community. They are
# compiled in so the free shared path costs a user no hostname, no account, and
# no typing: picking it in the chooser is the whole setup. The value has the
# same comma-separated shape as HERDR_GATEWAY_URL. An operator points elsewhere
# with HERDR_COMMUNITY_GATEWAY_URL; an explicitly empty value means "no
# community gateway", which is how a test or fork switches the option off.
HERDR_COMMUNITY_GATEWAY_DEFAULT="wss://gw1.herdr-mobile.dev,wss://gw2.herdr-mobile.dev"

community_gateway_url() {
    if [ "${HERDR_COMMUNITY_GATEWAY_URL+set}" = "set" ]; then
        printf '%s\n' "$HERDR_COMMUNITY_GATEWAY_URL"
        return
    fi
    printf '%s\n' "$HERDR_COMMUNITY_GATEWAY_DEFAULT"
}

# Canonicalizes anything a person might reasonably type — gw.example.com,
# https://gw.example.com, wss://gw.example.com — into the wss:// base URL the
# relay and the QR fragment use. It reuses the compiled origin normalizer, so a
# gateway URL is held to the same rules as the phone app origin: no
# credentials, no path, no query, no fragment.
normalize_gateway_url() {
    local input="$1"
    local origin

    case "$input" in
        wss://*) input="https://${input#wss://}" ;;
        ws://*) input="http://${input#ws://}" ;;
    esac
    if ! origin="$("$(relay_binary)" normalize-origin --allow-loopback-http "$input")"; then
        return 1
    fi
    case "$origin" in
        https://*) printf 'wss://%s\n' "${origin#https://}" ;;
        http://*) printf 'ws://%s\n' "${origin#http://}" ;;
        *) return 1 ;;
    esac
}

# Canonicalizes and deduplicates a comma-separated candidate list. One invalid
# entry rejects the choice: silently dropping a typo would make the advertised
# disaster-recovery path look configured when it is not.
normalize_gateway_urls() {
    local raw="$1"
    local old_ifs
    local entry
    local normalized
    local list=""

    old_ifs="$IFS"
    IFS=','
    # shellcheck disable=SC2086
    set -- $raw
    IFS="$old_ifs"
    for entry in "$@"; do
        entry="$(printf '%s' "$entry" | tr -d '[:space:]')"
        if ! normalized="$(normalize_gateway_url "$entry")"; then
            return 1
        fi
        case ",$list," in
            *,"$normalized",*) ;;
            *) list="${list:+$list,}$normalized" ;;
        esac
    done
    [ -n "$list" ] || return 1
    printf '%s\n' "$list"
}

# Builds the editable default shown after an operator supplies or deploys their
# own gateway. Their entries stay first; the project gateways are cold
# fallbacks, and normalization removes a community entry that is already theirs.
gateway_subscription_defaults() {
    local own="$1"
    local community

    community="$(community_gateway_url)"
    normalize_gateway_urls "$own${community:+,$community}"
}

# Every own-gateway path ends here. Showing the complete candidate list makes
# the fallback policy an explicit operator choice instead of hiding it behind a
# yes/no prompt or requiring prior knowledge of the community hostnames.
prompt_gateway_subscriptions() {
    local defaults
    local entered
    local normalized

    if ! defaults="$(normalize_gateway_urls "$1")"; then
        return 1
    fi
    while true; do
        if [ "${HERDR_GATEWAY_SUBSCRIPTIONS+set}" = "set" ]; then
            entered="$HERDR_GATEWAY_SUBSCRIPTIONS"
        else
            echo "" >&2
            echo "Gateways this relay and phone may use, in priority order:" >&2
            printf '%s\n' "$defaults" | tr ',' '\n' | sed 's/^/  /' >&2
            read -r -p "Gateways to subscribe to, comma-separated [keep this list]: " entered ||
                entered=""
        fi
        entered="${entered:-$defaults}"
        if normalized="$(normalize_gateway_urls "$entered")"; then
            printf '%s\n' "$normalized"
            return 0
        fi
        echo "✗ Enter one or more gateway hostnames or ws:// / wss:// origins." >&2
        [ "${HERDR_GATEWAY_SUBSCRIPTIONS+set}" != "set" ] || return 1
    done
}

# The HTTPS base for the gateway's own endpoints: /healthz, /probe.
gateway_http_base() {
    case "$1" in
        wss://*) printf 'https://%s\n' "${1#wss://}" ;;
        ws://*) printf 'http://%s\n' "${1#ws://}" ;;
        *) printf '%s\n' "$1" ;;
    esac
}

# Confirms a gateway is actually answering before its URL is written into the
# relay environment, so a typo or a dead host fails during setup rather than at
# the first phone connection.
gateway_answers_healthz() {
    gateway_healthz_ms "$1" >/dev/null
}

# Round-trip milliseconds for a gateway's /healthz, or failure when it does not
# answer. Setup already opens this connection to prove the gateway is alive;
# reporting what it measured is what lets a person order the list by distance
# instead of guessing from hostnames. The body goes to a file so stdout carries
# only the timing: a curl that reports no timing still proves health, and the
# caller simply omits the number.
gateway_healthz_ms() {
    local body_file
    local seconds

    body_file="$(mktemp "${TMPDIR:-/tmp}/herdr-healthz.XXXXXX")" || return 1
    if ! seconds="$(
        curl --fail --silent --show-error \
            --connect-timeout 3 \
            --max-time 8 \
            --output "$body_file" \
            --write-out '%{time_total}' \
            "$(gateway_http_base "$1")/healthz" 2>/dev/null
    )"; then
        rm -f "$body_file"
        return 1
    fi
    if ! grep -Eq '"ok"[[:space:]]*:[[:space:]]*true' "$body_file"; then
        rm -f "$body_file"
        return 1
    fi
    rm -f "$body_file"
    case "$seconds" in
        '' | *[!0-9.]*) return 0 ;;
    esac
    awk -v seconds="$seconds" 'BEGIN { printf "%d\n", (seconds * 1000) + 0.5 }'
}

# How a saved list reads in one phrase, for the setup menu's status line. The
# policy decides which gateway carries traffic, so it belongs next to the
# gateway it chose rather than only in the environment file.
gateway_selection_label() {
    case "$1" in
        latency) printf 'closest wins\n' ;;
        *) printf 'first listed wins\n' ;;
    esac
}

# The policy a prompt answer selects. Split from the prompt so the rule is
# testable without a terminal: "1" or empty keeps the default the list was
# built with, "2" takes the other one, and anything else keeps the default
# rather than silently changing which gateway carries traffic.
gateway_selection_choice() {
    local default_selection="$1"
    local answer="$2"

    if [ "$answer" = 2 ]; then
        if [ "$default_selection" = latency ]; then
            printf 'ordered\n'
        else
            printf 'latency\n'
        fi
        return 0
    fi
    printf '%s\n' "$default_selection"
}

# Asks how the relay should read the list it just saved. The default is the one
# the chosen action implies — an operator's own gateway is a priority, a pool of
# interchangeable public ones is ranked by distance — so Enter is always the
# right answer for someone who does not care.
#
# The terminal is the only guard: HERDR_GATEWAY_SELECTION cannot serve as an
# "automation is driving" signal, because the setup menu loads relay.env into
# the environment before running an action. Reading it here would let a saved
# policy silently answer the question and, worse, carry an old own-gateway
# `ordered` into a freshly chosen community list.
prompt_gateway_selection() {
    local default_selection="$1"
    local answer

    if [ ! -t 0 ]; then
        printf '%s\n' "$default_selection"
        return 0
    fi
    echo "" >&2
    echo "How should the relay pick from this list?" >&2
    if [ "$default_selection" = latency ]; then
        echo "  1. Closest by measured latency [default]" >&2
        echo "  2. First one that answers, in the order above" >&2
    else
        echo "  1. First one that answers, in the order above [default]" >&2
        echo "  2. Closest by measured latency" >&2
    fi
    read -r -p "Choice [1]: " answer || answer=""
    gateway_selection_choice "$default_selection" "$answer"
}

refuse_if_tailscale_selected() {
    if [ ! -f "$1" ] || ! grep -q '^HERDR_TAILSCALE_PORT=' "$1"; then
        return 0
    fi
    echo "Always on Tailscale is selected. Choose Tailscale → Turn Always on Tailscale Off first." >&2
    return 1
}

# Persists the transport choice. An empty URL removes the key, which returns
# the relay to the Cloudflare tunnel path — and takes the selection policy with
# it, so a relay that leaves the gateway path keeps no stale policy to revive
# behind a later, differently chosen list.
set_gateway_url() {
    local env_file="$1"
    local url="$2"

    refuse_if_tailscale_selected "$env_file" || return 1
    if [ -z "$url" ]; then
        remove_env_value_atomic "$env_file" HERDR_GATEWAY_URL
        remove_env_value_atomic "$env_file" HERDR_GATEWAY_SELECTION
        return 0
    fi
    set_env_value_atomic "$env_file" HERDR_GATEWAY_URL "$url"
}

# Records how the relay picks among the configured candidates. "ordered" keeps
# the configured order, so an operator who lists their own gateway first keeps
# it even when a community one answers faster; "latency" ranks by measured RTT,
# which is the point for the interchangeable public candidates. The relay
# defaults to "ordered" when the key is absent, so only the community path has
# to write anything. Any other value is a caller bug that would quietly change
# which gateway carries traffic, so nothing is written.
set_gateway_selection() {
    local env_file="$1"
    local selection="$2"

    case "$selection" in
        ordered|latency) ;;
        *) return 1 ;;
    esac
    set_env_value_atomic "$env_file" HERDR_GATEWAY_SELECTION "$selection"
}

# Percent-encodes one fragment value with the compiled encoder, so an entry of
# the gateway list is escaped exactly like the keys the phone already parses.
# Values escape '=' and '&', so the only literal "relay=" in the helper's output
# is the key whose value is being extracted.
encode_fragment_value() {
    build_setup_fragment "" "" "$1" | sed -e 's/.*relay=//' -e 's/&.*//'
}

# Builds a setup fragment for either transport. A gateway-configured relay has
# no direct relay URL; its complete ordered candidate list travels only in
# `gateways=`. Each entry is encoded separately so the commas remain separators,
# while the relay token stays inside the URL fragment.
build_transport_setup_fragment() {
    local token="$1"
    local label="$2"
    local relay_url="${3:-}"
    local gateways
    local fragment
    local encoded=""
    local old_ifs
    local entry

    gateways="$(gateway_urls)"
    if [ -z "$gateways" ]; then
        build_setup_fragment "$token" "$label" "$relay_url"
        return
    fi
    fragment="$(build_setup_fragment "$token" "$label")"
    old_ifs="$IFS"
    IFS=','
    # shellcheck disable=SC2086
    set -- $gateways
    IFS="$old_ifs"
    for entry in "$@"; do
        encoded="${encoded:+$encoded,}$(encode_fragment_value "$entry")"
    done
    printf '%s&gateways=%s\n' "$fragment" "$encoded"
}

phone_app_base_url() {
    local relay_fallback="$1"
    local env_file="${2:-${HERDR_RELAY_ENV:-}}"
    local app_url="${HERDR_PHONE_APP_URL:-${HERDR_APP_DEPLOY_ORIGIN:-}}"
    local normalized
    local configured_origin
    local observed_origin

    if [ -z "$app_url" ] && [ -n "$env_file" ]; then
        configured_origin="$(dirname "$env_file")/phone-app-origin-configured"
        observed_origin="$(dirname "$env_file")/phone-app-origin"
        if [ -r "$configured_origin" ]; then
            app_url="$(head -1 "$configured_origin")"
        elif [ -r "$observed_origin" ]; then
            app_url="$(head -1 "$observed_origin")"
        fi
    fi
    if [ -z "$app_url" ] || [ "$app_url" = "relay" ]; then
        app_url="$relay_fallback"
    fi
    if ! normalized="$("$(relay_binary)" normalize-origin --allow-loopback-http "$app_url")"; then
        echo "✗ Enter a domain or HTTPS URL without a path, such as app.example.com." >&2
        return 1
    fi
    printf '%s\n' "$normalized"
}

phone_app_origin_serves_herdr() {
    local origin="$1"
    local manifest

    if ! manifest="$(
        curl --fail --silent --show-error \
            --connect-timeout 3 \
            --max-time 8 \
            "$origin/manifest.webmanifest" 2>/dev/null
    )"; then
        return 1
    fi
    printf '%s\n' "$manifest" \
        | grep -Eq '"name"[[:space:]]*:[[:space:]]*"Herdr Mobile Relay"'
}

# A separately hosted app uses herdr.<authorized-zone> by convention. Probe it
# before defaulting a new computer to its relay-served copy: browser storage and
# PWA identity are origin-scoped, so every relay must open the same app origin.
discover_cloudflare_phone_app_origin() {
    local origin_cert="${TUNNEL_ORIGIN_CERT:-$HOME/.cloudflared/cert.pem}"
    local zone
    local candidate

    [ -r "$origin_cert" ] || return 1
    zone="$(cloudflare_cert_zone_name "$origin_cert" 2>/dev/null)" || return 1
    [ -n "$zone" ] || return 1
    candidate="https://herdr.$zone"
    phone_app_origin_serves_herdr "$candidate" || return 1
    printf '%s\n' "$candidate"
}

# Asks for the origin of an already-installed Herdr app and validates it with
# the same normalizer the setup link uses. Shared by the tunnel chooser below
# and the gateway path, which has no relay-served origin of its own.
prompt_phone_app_base_url() {
    local relay_fallback="$1"
    local env_file="$2"
    local confirmation
    local entered_url
    local normalized

    while true; do
        if ! read -r -p "Installed app domain or URL, or q to cancel: " entered_url; then
            echo "" >&2
            echo "Setup cancelled." >&2
            return 1
        fi
        case "$entered_url" in
            q | Q)
                echo "Setup cancelled." >&2
                return 1
                ;;
        esac
        if [ -z "$entered_url" ]; then
            echo "✗ Enter the domain shown in the installed app's Site settings," >&2
            echo "  for example app.example.com, or q to cancel." >&2
            continue
        fi
        if ! normalized="$(
            HERDR_PHONE_APP_URL="$entered_url" \
                phone_app_base_url "$relay_fallback" "$env_file"
        )"; then
            continue
        fi
        if ! phone_app_origin_serves_herdr "$normalized"; then
            echo "✗ No Herdr app was found at $normalized." >&2
            echo "  Enter the exact domain shown in the installed app's Site settings." >&2
            if ! read -r -p "Use this address anyway? [y/N]: " confirmation; then
                echo "" >&2
                echo "Setup cancelled." >&2
                return 1
            fi
            case "$confirmation" in
                y|Y|yes|YES|Yes)
                    ;;
                *)
                    continue
                    ;;
            esac
        fi
        printf '%s\n' "$normalized"
        return 0
    done
}

# The phone app origin for a gateway-configured relay. The gateway only copies
# encrypted frames, so it serves no app and there is no relay hostname to fall
# back to: the origin has to be recorded, configured, or entered.
gateway_phone_app_base_url() {
    local env_file="$1"
    local base

    if base="$(phone_app_base_url "" "$env_file" 2>/dev/null)" && [ -n "$base" ]; then
        printf '%s\n' "$base"
        return 0
    fi
    if [ -n "${HERDR_PHONE_APP_URL:-}" ] || [ ! -t 0 ]; then
        echo "✗ Set HERDR_PHONE_APP_URL to the HTTPS origin that serves the Herdr phone app." >&2
        echo "  The gateway carries relay traffic only; it does not host the app." >&2
        return 1
    fi
    echo "The gateway carries relay traffic only, so the phone app needs its own" >&2
    echo "HTTPS origin. Enter an installed Herdr app, or host one with make web-deploy." >&2
    echo "" >&2
    prompt_phone_app_base_url "" "$env_file"
}

phone_app_choice_action() {
    local current_origin="$1"
    local choice="${2:-1}"

    if [ -n "$current_origin" ]; then
        case "$choice" in
            1) printf 'keep\n' ;;
            2) printf 'relay\n' ;;
            3) printf 'existing\n' ;;
            q | Q) printf 'cancel\n' ;;
            *) printf 'invalid\n' ;;
        esac
        return
    fi
    case "$choice" in
        1) printf 'relay\n' ;;
        2) printf 'existing\n' ;;
        q | Q) printf 'cancel\n' ;;
        *) printf 'invalid\n' ;;
    esac
}

choose_phone_app_base_url() {
    local relay_fallback="$1"
    local env_file="$2"
    local setup_kind="${3:-stable}"
    local action
    local choice
    local current_origin=""
    local discovered_origin=""
    local configured_origin
    local observed_origin

    configured_origin="$(dirname "$env_file")/phone-app-origin-configured"
    observed_origin="$(dirname "$env_file")/phone-app-origin"
    if [ -z "${HERDR_PHONE_APP_URL:-}" ] && [ ! -s "$configured_origin" ]; then
        if [ -n "${HERDR_APP_DEPLOY_ORIGIN:-}" ]; then
            discovered_origin="$(
                HERDR_PHONE_APP_URL="$HERDR_APP_DEPLOY_ORIGIN" \
                    phone_app_base_url "$relay_fallback" "$env_file"
            )"
        else
            discovered_origin="$(discover_cloudflare_phone_app_origin || true)"
        fi
    fi
    if [ -n "${HERDR_PHONE_APP_URL:-}" ] || [ ! -t 0 ]; then
        if [ -n "$discovered_origin" ]; then
            printf '%s\n' "$discovered_origin"
        else
            phone_app_base_url "$relay_fallback" "$env_file"
        fi
        return
    fi

    echo "Which app should your phone open?" >&2
    echo "This picks the web app only. How the phone reaches this computer" >&2
    echo "(Cloudflare, WebRTC or Tailscale) stays the same." >&2
    echo "" >&2
    if [ -s "$configured_origin" ]; then
        if ! current_origin="$(phone_app_base_url "$relay_fallback" "$env_file")"; then
            echo "  The saved phone app address is invalid; choose a replacement." >&2
            echo "" >&2
        fi
    elif [ -n "$discovered_origin" ]; then
        current_origin="$discovered_origin"
        echo "  Found an existing Herdr app in this Cloudflare zone." >&2
        echo "" >&2
    elif [ -s "$observed_origin" ]; then
        current_origin="$(phone_app_base_url "$relay_fallback" "$env_file" || true)"
        if [ -n "$current_origin" ]; then
            echo "  Last connected phone app: $current_origin" >&2
            echo "" >&2
        fi
    fi
    if [ -n "$current_origin" ]; then
        menu_item 1 "Keep $current_origin (recommended)" >&2
        echo "     One app for all your computers; this computer is added to it." >&2
        echo "     A hosted app must be redeployed when relays upgrade." >&2
        echo "" >&2
        if [ "$setup_kind" = "temporary" ]; then
            menu_item 2 "Use the app served by this temporary tunnel" >&2
        else
            menu_item 2 "Use the app served by this computer" >&2
        fi
        [ -z "$relay_fallback" ] || echo "     $relay_fallback" >&2
        if [ "$setup_kind" = "temporary" ]; then
            echo "     Its address changes after every restart, so the phone must pair again." >&2
        else
            echo "     Always matches this relay's version; no separate deployment needed." >&2
            echo "     A separate app: computers added to your other app won't appear in it." >&2
        fi
        echo "" >&2
        menu_item 3 "Use another Herdr app" >&2
        echo "     Enter its address, e.g. another computer's relay or a hosted app." >&2
    else
        if [ "$setup_kind" = "temporary" ]; then
            menu_item 1 "Use the app served by this temporary tunnel (recommended for a quick try)" >&2
        else
            menu_item 1 "Use the app served by this computer (recommended for one computer)" >&2
        fi
        [ -z "$relay_fallback" ] || echo "     $relay_fallback" >&2
        if [ "$setup_kind" = "temporary" ]; then
            echo "     Its address changes after every restart, so the phone must pair again." >&2
        else
            echo "     Always matches this relay's version; no separate deployment needed." >&2
        fi
        echo "" >&2
        menu_item 2 "Use another Herdr app" >&2
        echo "     Enter its address to join the app your other computers use." >&2
    fi
    echo "" >&2
    menu_item q "Cancel, change nothing" >&2
    echo "" >&2
    while true; do
        read -r -p "Choice [1]: " choice || choice="cancel"
        if [ "$choice" = "cancel" ]; then
            echo "" >&2
            echo "Setup cancelled." >&2
            return 1
        fi
        action="$(phone_app_choice_action "$current_origin" "$choice")"
        case "$action" in
            keep)
                printf '%s\n' "$current_origin"
                return
                ;;
            relay)
                HERDR_PHONE_APP_URL=relay phone_app_base_url "$relay_fallback" "$env_file"
                return
                ;;
            existing)
                prompt_phone_app_base_url "$relay_fallback" "$env_file"
                return
                ;;
            cancel)
                echo "Setup cancelled." >&2
                return 1
                ;;
            invalid)
                if [ -n "$current_origin" ]; then
                    echo "✗ Choose 1, 2, 3, or q." >&2
                else
                    echo "✗ Choose 1, 2, or q." >&2
                fi
                ;;
        esac
    done
}

record_phone_app_origin() {
    local origin="$1"
    local env_file="$2"
    local target
    local temporary

    if [ -z "$env_file" ]; then
        echo "✗ Cannot record the phone app origin without a relay environment path." >&2
        return 1
    fi
    target="$(dirname "$env_file")/phone-app-origin-configured"
    temporary="$target.tmp.$$"
    (
        umask 077
        trap 'rm -f "$temporary"' EXIT
        printf '%s\n' "$origin" > "$temporary" || exit 1
        chmod 600 "$temporary" || exit 1
        mv "$temporary" "$target" || exit 1
        trap - EXIT
    )
}

# OSC 8 is a terminal protocol, not a vendor feature. Use it for any interactive
# terminal unless the user or terminal explicitly asks for plain output; modern
# terminals understand it and older ones safely ignore it.
stdout_is_terminal() {
    [ -t 1 ]
}

terminal_hyperlinks_enabled() {
    stdout_is_terminal &&
        [ -z "${NO_COLOR+x}" ] &&
        [ "${TERM:-}" != dumb ]
}

# Setup URLs enter both the QR encoder and an OSC 8 sequence. Raw whitespace is
# not valid in a URL, and control bytes could terminate the terminal sequence.
# The compiled origin parser enforces HTTPS, with canonical loopback HTTP only.
phone_setup_url_is_safe() {
    local url="$1"
    local origin
    local normalized

    case "$url" in
        *[[:cntrl:]]* | *[[:space:]]*) return 1 ;;
    esac
    if [[ ! "$url" =~ ^(https?://[^/?#]+) ]]; then
        return 1
    fi
    origin="${BASH_REMATCH[1]}"
    if ! normalized="$("$(relay_binary)" normalize-origin \
        --allow-loopback-http "$origin" 2>/dev/null)"; then
        return 1
    fi
    case "$origin" in
        https://*) return 0 ;;
        *) [ "$normalized" = "$origin" ] ;;
    esac
}

# Prints an indented terminal QR code for the URL, or nothing when it cannot
# be drawn because the terminal is too narrow. A wrapped QR is worse than the
# plain link.
# Callers must keep working with empty output. Kept separate from
# build_setup_fragment on purpose: this call is allowed to fail, that one
# is not.
render_setup_qr() {
    local url="$1"
    local cols
    cols="$(tput cols 2>/dev/null || true)"
    "$(relay_binary)" qr --columns "${cols:-80}" "$url" 2>/dev/null ||
        [ "${HERDR_REQUIRE_SETUP_QR:-}" != 1 ]
}

# The URL has already been validated before this internal emitter is called.
emit_phone_setup_url() {
    local phone_url="$1"

    if terminal_hyperlinks_enabled; then
        printf '  \033]8;;%s\033\\%s\033]8;;\033\\\n' "$phone_url" "$phone_url"
    else
        printf '  %s\n' "$phone_url"
    fi
}

print_phone_setup_url() {
    phone_setup_url_is_safe "$1" || return 1
    emit_phone_setup_url "$1"
}

# Shared tail of quick-start and setup-link output: QR code when possible,
# always the link. Invalid values fail before either output sink sees them.
print_phone_setup() {
    local phone_url="$1"
    local qr_code

    phone_setup_url_is_safe "$phone_url" || return 1
    qr_code="$(render_setup_qr "$phone_url")" || return 1
    if [ -n "$qr_code" ]; then
        printf '  Scan with your phone to add %s\n' "$(relay_host_label)"
        echo ""
        printf '%s\n' "$qr_code"
        echo ""
        echo "  This code contains your relay token; do not share screenshots of it."
        echo ""
        echo "  Or open this private setup link on your phone:"
    else
        printf '  Open this private setup link on your phone to add %s:\n' "$(relay_host_label)"
    fi
    emit_phone_setup_url "$phone_url"
}

# The bootstrap invitation in a setup link is one-use: the first phone that
# pairs consumes it. Printing the link is the operator asking for one more
# pairing, so the running relay is told to arm a fresh invitation before the
# link is shown. The relay records its pid beside relay.env and re-arms on
# SIGUSR1. Returns 1 when no relay is running here.
arm_setup_link() {
    local env_file="$1"
    local pid

    pid="$(head -1 "$(dirname "$env_file")/relay.pid" 2>/dev/null || true)"
    case "$pid" in
        ''|*[!0-9]*) return 1 ;;
    esac
    kill -0 "$pid" 2>/dev/null || return 1
    kill -USR1 "$pid" 2>/dev/null || return 1
    sleep 0.3
}

print_setup_link_arming() {
    if [ "$1" -eq 0 ]; then
        echo "  This link pairs one phone within 10 minutes. Print it again for another."
    else
        echo "  The relay is not running here; start it, then print the link again."
    fi
}

print_pairing() {
    local env_file="$1"
    local relay_url="$2"
    local fallback_origin="$3"
    local kind="$4"
    local heading="$5"
    local record_fallback="${6:-1}"
    local fragment
    local app_base
    local armed=0

    if [ -n "$relay_url" ]; then
        fragment="$(build_setup_fragment "$HERDR_RELAY_TOKEN" "$(relay_host_label)" "$relay_url")" || return $?
    else
        fragment="$(build_transport_setup_fragment "$HERDR_RELAY_TOKEN" "$(relay_host_label)")" || return $?
    fi
    if [ "$kind" = gateway ]; then
        app_base="$(gateway_phone_app_base_url "$env_file")" || return $?
    else
        app_base="$(choose_phone_app_base_url "$fallback_origin" "$env_file" "$kind")" || return $?
    fi
    if [ "$record_fallback" = 1 ] || [ "$app_base" != "$fallback_origin" ]; then
        record_phone_app_origin "$app_base" "$env_file" || return $?
    fi
    arm_setup_link "$env_file" || armed=$?

    echo "$heading"
    echo ""
    print_phone_setup "$app_base/#$fragment" || return $?
    if [ -n "$fallback_origin" ] && [ "$app_base" != "$fallback_origin" ]; then
        echo ""
        echo "  Direct browser fallback:"
        print_phone_setup_url "$fallback_origin/#$fragment" || return $?
    fi
    echo ""
    print_setup_link_arming "$armed"
}

prepare_core_directory() {
    local directory="$1" sentinel
    if [ ! -e "$directory" ]; then
        mkdir -p "$directory"
        chmod 700 "$directory"
    fi
    sentinel="$directory/.herdr-mobile-relay-installation"
    if [ ! -e "$sentinel" ] && [ ! -L "$sentinel" ] &&
        [ -z "$(find "$directory" -mindepth 1 -maxdepth 1 -print -quit)" ]; then
        (umask 077; printf 'product=herdr-mobile-relay\nroot=%s\n' "$(cd "$directory" && pwd -P)" > "$sentinel")
    fi
}

resolve_relay_instance() {
    local recorded="" selected="${HERDR_RELAY_BACKEND:-}" default_tailscale_port
    if [ -n "${HERDR_RELAY_ENV:-}" ] && [ -f "$HERDR_RELAY_ENV" ]; then
        recorded="$(env_file_value "$HERDR_RELAY_ENV" HERDR_RELAY_BACKEND)"
    fi
    if [ -n "$selected" ] && [ -n "$recorded" ] && [ "$selected" != "$recorded" ]; then
        echo "HERDR_RELAY_BACKEND disagrees with $HERDR_RELAY_ENV." >&2
        return 1
    fi
    HERDR_RELAY_BACKEND="${selected:-${recorded:-herdr}}"
    case "$HERDR_RELAY_BACKEND" in
        herdr)
            RELAY_INSTANCE_SUFFIX=""
            RELAY_DEFAULT_PORT=8375
            default_tailscale_port=8443
            ;;
        hc)
            RELAY_INSTANCE_SUFFIX="-hc"
            RELAY_DEFAULT_PORT=8377
            default_tailscale_port=8444
            ;;
        rex)
            RELAY_INSTANCE_SUFFIX="-rex"
            RELAY_DEFAULT_PORT=8379
            default_tailscale_port=8445
            ;;
        *) echo "HERDR_RELAY_BACKEND must be herdr, hc or rex." >&2; return 1 ;;
    esac
    RELAY_INSTANCE_NAME="herdr-mobile-relay$RELAY_INSTANCE_SUFFIX"
    RELAY_SYSTEMD_LABEL="$RELAY_INSTANCE_NAME.service"
    RELAY_LAUNCHD_LABEL="com.$RELAY_SYSTEMD_LABEL"
    RELAY_LOG_DIR="$HOME/Library/Logs/$RELAY_INSTANCE_NAME"
    RELAY_CLOUDFLARED_CONFIG="$HOME/.cloudflared/config-$RELAY_INSTANCE_NAME.yml"
    RELAY_TAILSCALE_PORT="${HERDR_TAILSCALE_PORT:-$default_tailscale_port}"
    if [ "$HERDR_RELAY_BACKEND" != herdr ]; then
        export HERDR_RELAY_ENV="${HERDR_RELAY_ENV:-${XDG_CONFIG_HOME:-$HOME/.config}/$RELAY_INSTANCE_NAME/relay.env}"
        recorded="$(env_file_value "$HERDR_RELAY_ENV" HERDR_RELAY_BACKEND)"
        if [ -n "$recorded" ] && [ "$recorded" != "$HERDR_RELAY_BACKEND" ]; then
            echo "The $(relay_backend_name) relay requires its own environment: $HERDR_RELAY_ENV" >&2
            return 1
        fi
        export HERDR_RELAY_PORT="${HERDR_RELAY_PORT:-$RELAY_DEFAULT_PORT}"
        export HERDR_RELAY_PLUGIN_PORT="${HERDR_RELAY_PLUGIN_PORT:-$((RELAY_DEFAULT_PORT + 1))}"
        unset HERDR_SOCKET_PATH HERDR_PLUGIN_CONFIG_DIR
        if [ -n "$(gateway_urls "$HERDR_RELAY_ENV")" ]; then
            echo "WebRTC gateway transport is not supported for $(relay_backend_name); use Tailscale or Cloudflare." >&2
            return 1
        fi
    fi
    export HERDR_RELAY_BACKEND
}

require_tui_backend() {
    if [ "$HERDR_RELAY_BACKEND" != herdr ]; then
        echo "This command is TUI-only; use the relay scripts directly for $(relay_backend_name)." >&2
        return 1
    fi
}

relay_host_slug() {
    printf '%s%s\n' "$(host_label | tr '[:upper:]_' '[:lower:]-' | tr -cd 'a-z0-9-')" "$RELAY_INSTANCE_SUFFIX"
}

resolve_relay_instance || return 1

require_supported_platform() {
    case "$(uname -s)" in
        Darwin|Linux)
            return
            ;;
        *)
            echo "Unsupported platform: Herdr Mobile Relay currently supports only Linux and macOS."
            exit 1
            ;;
    esac
}
