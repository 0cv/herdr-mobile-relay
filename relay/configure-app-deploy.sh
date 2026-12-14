#!/usr/bin/env bash
set +x
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
WRANGLER_VERSION="4.125.0"

requested_env="${HERDR_RELAY_ENV:-}"
# shellcheck source=common.sh
. "$SCRIPT_DIR/common.sh"

ENV_FILE="$(installed_service_env_file)"
if [ -z "$ENV_FILE" ] || [ ! -f "$ENV_FILE" ]; then
    echo "✗ Install the stable relay service before configuring app deployment." >&2
    exit 1
fi
ENV_FILE="$(canonical_file_path "$ENV_FILE")"
assert_service_env_matches "${requested_env:-$ENV_FILE}"
export HERDR_RELAY_ENV="$ENV_FILE"
unset CLOUDFLARE_API_TOKEN CLOUDFLARE_ACCOUNT_ID CLOUDFLARE_API_KEY CLOUDFLARE_EMAIL \
    CF_API_TOKEN CF_ACCOUNT_ID CF_API_KEY CF_EMAIL HERDR_APP_DEPLOY_ORIGIN HERDR_CLOUDFLARE_PAGES_PROJECT
initial_env="$(cksum "$ENV_FILE")"
load_relay_env "$ENV_FILE"
DEST_TOKEN="${CLOUDFLARE_API_TOKEN:-}"
DEST_ACCOUNT="${CLOUDFLARE_ACCOUNT_ID:-}"
DEST_NAME="$(relay_backend_name)"

owner_origin() {
    local origin
    origin="$(env_file_value "$1" HERDR_APP_DEPLOY_ORIGIN)" || return 1
    [ -n "$origin" ] || return 0
    "$(relay_binary)" normalize-origin --allow-loopback-http "$origin"
}

find_owner() {
    local backend file origin
    SOURCE_ENV=""
    SOURCE_BACKEND=""
    SOURCE_TOKEN=""
    SOURCE_ACCOUNT=""
    unset CLOUDFLARE_API_TOKEN CLOUDFLARE_ACCOUNT_ID
    origin="$(owner_origin "$ENV_FILE")"
    if [ -n "$origin" ] && [ "$origin" != "$APP_ORIGIN" ]; then
        echo "$DEST_NAME already owns $origin. Move that deployment first." >&2
        exit 1
    fi
    for backend in herdr hc rex; do
        [ "$backend" != "$HERDR_RELAY_BACKEND" ] || continue
        file="$(backend_service_env_file "$backend")"
        [ -n "$file" ] || continue
        if [ ! -f "$file" ] || [ ! -r "$file" ]; then
            echo "Cannot check $backend service configuration: $file" >&2
            exit 1
        fi
        origin="$(owner_origin "$file")"
        [ "$origin" = "$APP_ORIGIN" ] || continue
        if [ -n "$SOURCE_ENV" ] || [ "$file" -ef "$ENV_FILE" ]; then
            echo "Cannot safely move $APP_ORIGIN: multiple owners or shared configuration." >&2
            exit 1
        fi
        SOURCE_ENV="$file"
        SOURCE_BACKEND="$backend"
    done
}

confirm_credentials() {
    local token="$DEST_TOKEN" account="$DEST_ACCOUNT" answer credentials
    if [ -n "$SOURCE_ENV" ]; then
        SOURCE_NAME="$(HERDR_RELAY_BACKEND="$SOURCE_BACKEND" relay_backend_name)"
        SOURCE_TOKEN="$(env_file_value "$SOURCE_ENV" CLOUDFLARE_API_TOKEN)"
        SOURCE_ACCOUNT="$(env_file_value "$SOURCE_ENV" CLOUDFLARE_ACCOUNT_ID)"
        if [[ -n "$SOURCE_TOKEN" && -n "$token" && "$token" != "$SOURCE_TOKEN" ]] ||
            [[ -n "$SOURCE_ACCOUNT" && -n "$account" && "$account" != "$SOURCE_ACCOUNT" ]]; then
            echo "Conflicting CLOUDFLARE_API_TOKEN or CLOUDFLARE_ACCOUNT_ID on $SOURCE_NAME and $DEST_NAME. Resolve them before moving." >&2
            exit 1
        fi
        credentials="${SOURCE_TOKEN:+CLOUDFLARE_API_TOKEN}"
        if [ -n "$SOURCE_ACCOUNT" ]; then
            credentials="${credentials:+$credentials and }CLOUDFLARE_ACCOUNT_ID"
        fi
        credentials="${credentials:-none}"
        token="${token:-$SOURCE_TOKEN}"
        account="${account:-$SOURCE_ACCOUNT}"
        echo "Move $APP_ORIGIN from $SOURCE_NAME to $DEST_NAME. Credentials to move: $credentials."
        if [ ! -t 0 ] || ! read -r -p 'Move ownership? [Y/n] ' answer; then
            echo 'Move cancelled. An interactive terminal is required.' >&2
            exit 1
        fi
        case "$answer" in
            ''|y|Y|yes|YES) ;;
            *) echo 'Move cancelled.' >&2; exit 1 ;;
        esac
    fi
    if [ -n "$token" ]; then export CLOUDFLARE_API_TOKEN="$token"; fi
    if [ -n "$account" ]; then export CLOUDFLARE_ACCOUNT_ID="$account"; fi
}

if ! NODE_DIR="$(node_bin_dir "$ENV_FILE")"; then
    echo "✗ Node.js and npx are required only on the relay that deploys the separate app." >&2
    echo "  This pane does not read your shell profile, so a node installed by" >&2
    echo "  nvm, fnm, volta, or asdf is not on its PATH. Looked in PATH," >&2
    echo "  \${NVM_DIR:-~/.nvm}/current/bin, the newest ~/.nvm/versions/node/*/bin," >&2
    echo "  ~/.local/share/fnm/aliases/default/bin, ~/.volta/bin, ~/.asdf/shims," >&2
    echo "  /opt/homebrew/bin, /usr/local/bin, ~/.local/bin, and /usr/bin." >&2
    echo "  Set HERDR_APP_DEPLOY_NODE_DIR in $ENV_FILE to the directory holding" >&2
    echo "  node and npx, or install Node.js 22 or newer, then rerun this action." >&2
    exit 1
fi
NODE_BIN="$NODE_DIR/node"
NPX_BIN="$NODE_DIR/npx"
echo "Using Node.js $("$NODE_BIN" --version) from $NODE_DIR"

CONFIGURED_ORIGIN="$(dirname "$ENV_FILE")/phone-app-origin-configured"
OBSERVED_ORIGIN="$(dirname "$ENV_FILE")/phone-app-origin"
DEFAULT_ORIGIN="${HERDR_APP_DEPLOY_ORIGIN:-}"
if [ -z "$DEFAULT_ORIGIN" ] && [ -r "$CONFIGURED_ORIGIN" ]; then
    DEFAULT_ORIGIN="$(head -1 "$CONFIGURED_ORIGIN")"
elif [ -z "$DEFAULT_ORIGIN" ] && [ -r "$OBSERVED_ORIGIN" ]; then
    DEFAULT_ORIGIN="$(head -1 "$OBSERVED_ORIGIN")"
fi

echo "🐑 Configure Phone App Deployment"
echo ""
echo "This computer will be allowed to deploy one separately hosted Cloudflare"
echo "Pages app. It never sends Cloudflare credentials to the phone."
echo "Its app origin also becomes the shared origin used by this relay's setup QR."
echo "Use Cloudflare → Choose Phone App and Show QR instead when this computer should not own deployments."
echo ""

# The origin and the project have to agree: only a project that already serves
# that domain can deploy to it. Getting either wrong used to trap the person in
# a loop demanding a project that cannot exist, so both are asked inside one
# retry and either can be abandoned.
prompt_app_origin() {
    local entered

    while true; do
        if [ -n "$DEFAULT_ORIGIN" ]; then
            read -r -p "App origin [$DEFAULT_ORIGIN], or q to cancel: " entered ||
                return 1
            entered="${entered:-$DEFAULT_ORIGIN}"
        else
            read -r -p "App origin, for example app.example.com, or q to cancel: " entered ||
                return 1
        fi
        case "$entered" in
            q | Q) return 1 ;;
            '') continue ;;
        esac
        if APP_ORIGIN="$(
            HERDR_PHONE_APP_URL="$entered" phone_app_base_url "" "$ENV_FILE"
        )"; then
            case "$APP_ORIGIN" in
                https://*) return 0 ;;
                *) echo 'App deployment requires HTTPS.' >&2 ;;
            esac
        fi
    done
}

wrangler_errors() {
    local line secret
    while IFS= read -r line || [ -n "$line" ]; do
        for secret in "${CLOUDFLARE_API_TOKEN:-}" "${CLOUDFLARE_ACCOUNT_ID:-}"; do
            [ -z "$secret" ] || line="${line//"$secret"/[redacted]}"
        done
        printf '%s\n' "$line" >&2
    done
}

check_pages() {
    local names
    find_owner
    confirm_credentials
    echo ""
    echo "Checking Cloudflare Pages access..."
    # npx is a #!/usr/bin/env node script, so the interpreter has to be findable
    # too: calling it by absolute path is not enough when this pane's PATH has no
    # node. The relay's own deployment worker prepends the same directory.
    if ! PROJECTS_JSON="$(
        PATH="$NODE_DIR:$PATH" "$NPX_BIN" --yes "wrangler@$WRANGLER_VERSION" pages project list --json 2> >(wrangler_errors)
    )"; then
        echo ""
        echo "✗ Wrangler could not list Pages projects." >&2
        echo "  Run 'npx wrangler login' as this user, or set a scoped" >&2
        echo "  CLOUDFLARE_API_TOKEN and CLOUDFLARE_ACCOUNT_ID in $ENV_FILE." >&2
        exit 1
    fi
    names="$(printf '%s' "$PROJECTS_JSON" | "$(relay_binary)" pages-projects list)"
    if [ -z "$names" ]; then
        echo "✗ No Cloudflare Pages projects are available to this account." >&2
        exit 1
    fi
    echo "$names"

    # An origin nothing serves is an answer, not a failure, so a non-zero status
    # here must not abort the script before it can say so.
    MATCHING_PROJECTS="$(
        printf '%s' "$PROJECTS_JSON" | "$(relay_binary)" pages-projects matching "$APP_ORIGIN" || true
    )"

    if [ -n "$SOURCE_ENV" ] && [ -z "$MATCHING_PROJECTS" ]; then
        echo "Cannot access the Pages project serving $APP_ORIGIN. Nothing was changed." >&2
        exit 1
    fi
}

if ! prompt_app_origin; then
    echo "Configuration cancelled." >&2
    exit 1
fi
check_pages

# Wrangler 4 has no Pages custom-domain command, so attaching one means the REST
# API, which needs a token the OAuth login does not expose. With a token this
# does the work; without one it says exactly what to click. Either way the
# person is never told to go and fix something with no instructions.
cloudflare_account_id() {
    local token="$1"

    if [ -n "${CLOUDFLARE_ACCOUNT_ID:-}" ]; then
        printf '%s\n' "$CLOUDFLARE_ACCOUNT_ID"
        return 0
    fi
    curl --fail --silent --show-error --max-time 15 \
        -H "Authorization: Bearer $token" \
        https://api.cloudflare.com/client/v4/accounts 2>/dev/null |
        grep -o '"id":"[0-9a-f]\{32\}"' | head -1 | cut -d'"' -f4
}

attach_pages_domain() {
    local project="$1"
    local host="${2#https://}"
    local token="${CLOUDFLARE_API_TOKEN:-}"
    local account
    local response

    [ -n "$token" ] || return 2
    account="$(cloudflare_account_id "$token")"
    [ -n "$account" ] || return 2
    if ! response="$(
        curl --fail --silent --show-error --max-time 30 -X POST \
            -H "Authorization: Bearer $token" \
            -H "Content-Type: application/json" \
            --data "{\"name\":\"$host\"}" \
            "https://api.cloudflare.com/client/v4/accounts/$account/pages/projects/$project/domains" 2>&1
    )"; then
        echo "✗ Cloudflare refused the domain: $response" >&2
        return 1
    fi
    return 0
}

# Attaching a domain changes the Cloudflare account, so it is never silent:
# a terminal is asked, and a script has to say so with
# HERDR_APP_DEPLOY_ATTACH_DOMAIN=true.
attach_requested() {
    local answer

    case "${HERDR_APP_DEPLOY_ATTACH_DOMAIN:-}" in
        true) return 0 ;;
        false) return 1 ;;
    esac
    [ -t 0 ] || return 1
    read -r -p "Add ${APP_ORIGIN#https://} to $ATTACH_PROJECT now? [Y/n]: " answer ||
        return 1
    case "${answer:-y}" in
        y | Y | yes | YES) return 0 ;;
        *) return 1 ;;
    esac
}

# No project serves this origin. Offer to attach it to one, and otherwise say
# which of the two things is wrong instead of asking the same question again.
if [ -z "$(printf '%s\n' "$MATCHING_PROJECTS" | sed '/^$/d')" ]; then
    ACCOUNT_PROJECTS="$(
        printf '%s' "$PROJECTS_JSON" | "$(relay_binary)" pages-projects names || true
    )"
    ATTACH_PROJECT=""
    if [ "$(printf '%s\n' "$ACCOUNT_PROJECTS" | sed '/^$/d' | wc -l)" -eq 1 ]; then
        ATTACH_PROJECT="$(printf '%s\n' "$ACCOUNT_PROJECTS" | sed -n '1p')"
    fi
    echo ""
    echo "✗ No Pages project above serves $APP_ORIGIN." >&2
    if [ -n "${CLOUDFLARE_API_TOKEN:-}" ] && [ -n "$ATTACH_PROJECT" ] && attach_requested; then
        if attach_pages_domain "$ATTACH_PROJECT" "$APP_ORIGIN"; then
            echo "✓ Added ${APP_ORIGIN#https://} to $ATTACH_PROJECT."
            echo "  Cloudflare issues its certificate in the background."
            PROJECTS_JSON="$(
                PATH="$NODE_DIR:$PATH" "$NPX_BIN" --yes "wrangler@$WRANGLER_VERSION" \
                    pages project list --json 2> >(wrangler_errors)
            )"
            MATCHING_PROJECTS="$(
                printf '%s' "$PROJECTS_JSON" |
                    "$(relay_binary)" pages-projects matching "$APP_ORIGIN" || true
            )"
        fi
    elif [ -z "${CLOUDFLARE_API_TOKEN:-}" ]; then
        echo "  This action can attach it for you with a Cloudflare API token that" >&2
        echo "  has the Pages:Edit permission: set CLOUDFLARE_API_TOKEN in" >&2
        echo "  $ENV_FILE and rerun. The wrangler login alone cannot do it." >&2
    fi
fi

if [ -z "$(printf '%s\n' "$MATCHING_PROJECTS" | sed '/^$/d')" ]; then
    echo "  Otherwise add the domain in Cloudflare (Pages → the project →" >&2
    echo "  Custom domains), or enter an origin a listed project already serves." >&2
    echo "" >&2
    if ! prompt_app_origin; then
        echo "Configuration cancelled." >&2
        exit 1
    fi
    check_pages
    if [ -z "$(printf '%s\n' "$MATCHING_PROJECTS" | sed '/^$/d')" ]; then
        echo "✗ No Pages project serves $APP_ORIGIN either. Nothing was changed." >&2
        exit 1
    fi
fi

DEFAULT_PROJECT=""
if [ -n "${HERDR_CLOUDFLARE_PAGES_PROJECT:-}" ] \
    && grep -Fxq "$HERDR_CLOUDFLARE_PAGES_PROJECT" <<< "$MATCHING_PROJECTS"; then
    DEFAULT_PROJECT="$HERDR_CLOUDFLARE_PAGES_PROJECT"
elif [ "$(printf '%s\n' "$MATCHING_PROJECTS" | sed '/^$/d' | wc -l)" -eq 1 ]; then
    DEFAULT_PROJECT="$(printf '%s\n' "$MATCHING_PROJECTS" | sed -n '1p')"
fi

echo ""
while true; do
    if [ -n "$DEFAULT_PROJECT" ]; then
        read -r -p "Pages project [$DEFAULT_PROJECT], or q to cancel: " PAGES_PROJECT ||
            PAGES_PROJECT=q
        PAGES_PROJECT="${PAGES_PROJECT:-$DEFAULT_PROJECT}"
    else
        read -r -p "Pages project name, or q to cancel: " PAGES_PROJECT || PAGES_PROJECT=q
    fi
    case "$PAGES_PROJECT" in
        q | Q)
            echo "Configuration cancelled." >&2
            exit 1
            ;;
    esac
    if ! grep -Eq '^[a-z0-9]([a-z0-9-]{0,57}[a-z0-9])?$' <<< "$PAGES_PROJECT"; then
        echo "Enter one of the project names listed above, or q to cancel."
        continue
    fi

    if printf '%s' "$PROJECTS_JSON" \
        | "$(relay_binary)" pages-projects validate "$PAGES_PROJECT" "$APP_ORIGIN"; then
        break
    fi
    echo "$PAGES_PROJECT cannot deploy $APP_ORIGIN. These can:"
    printf '%s\n' "$MATCHING_PROJECTS" | sed '/^$/d;s/^/  /'
done

write_settings() {
    local file="$1" token=false account=false
    if [ -n "$SOURCE_TOKEN" ] && { [ "$file" = "$SOURCE_ENV" ] || [ -z "$DEST_TOKEN" ]; }; then token=true; fi
    if [ -n "$SOURCE_ACCOUNT" ] && { [ "$file" = "$SOURCE_ENV" ] || [ -z "$DEST_ACCOUNT" ]; }; then account=true; fi
    awk -v token="$token" -v account="$account" '
        /^[[:space:]]*(export[[:space:]]+)?HERDR_(APP_DEPLOY_(ORIGIN|NPX|NODE_DIR)|CLOUDFLARE_PAGES_(PROJECT|BRANCH))=/ { next }
        token == "true" && /^[[:space:]]*(export[[:space:]]+)?CLOUDFLARE_API_TOKEN=/ { next }
        account == "true" && /^[[:space:]]*(export[[:space:]]+)?CLOUDFLARE_ACCOUNT_ID=/ { next }
        { print }
    ' "$file" || return 1
    [ "$file" = "$ENV_FILE" ] || return 0
    printf "%s='%s'\n" \
        HERDR_APP_DEPLOY_ORIGIN "$APP_ORIGIN" \
        HERDR_CLOUDFLARE_PAGES_PROJECT "$PAGES_PROJECT" \
        HERDR_CLOUDFLARE_PAGES_BRANCH "$PAGES_BRANCH" \
        HERDR_APP_DEPLOY_NPX "$NPX_BIN" \
        HERDR_APP_DEPLOY_NODE_DIR "$NODE_DIR" || return 1
    if "$token"; then printf "CLOUDFLARE_API_TOKEN='%s'\n" "$SOURCE_TOKEN" || return 1; fi
    if "$account"; then printf "CLOUDFLARE_ACCOUNT_ID='%s'\n" "$SOURCE_ACCOUNT"; fi
}

replace_env() (
    local file="$1" temp
    temp="$(mktemp "$(dirname "$file")/.relay-env.XXXXXX")" || return 1
    trap 'rm -f "$temp"' EXIT
    if [ "${2:-}" = restore ]; then
        printf '%s' "${previous%_}" > "$temp" || return 1
    else
        write_settings "$file" > "$temp" || return 1
    fi
    mv "$temp" "$file"
)

service_pid() {
    case "$(uname -s)" in
        Darwin) launchctl print "gui/$(id -u)/$RELAY_LAUNCHD_LABEL" | awk '$1 == "pid" && $2 == "=" { print $3 }' ;;
        Linux) systemctl --user show --property=MainPID --value "$RELAY_SYSTEMD_LABEL" ;;
    esac
}

restart_relay() {
    local before after
    before="$(service_pid 2>/dev/null || true)"
    restart_installed_relay_service || return 1
    [ -n "$before" ] && [ "$before" != 0 ] || return 0
    after="$(service_pid 2>/dev/null || true)"
    [ "$before" != "$after" ]
}

verify_destination() {
    echo ""
    echo "Restarting the relay with app deployment enabled..."
    "$SCRIPT_DIR/service.sh" install || return 1
    wait_for_relay_health "${HERDR_RELAY_PORT:-$RELAY_DEFAULT_PORT}" 15 1 \
        "$(env_file_value "$ENV_FILE" HERDR_RELAY_INSTANCE_ID)" >/dev/null || return 1
    (
        set -a
        # shellcheck source=/dev/null
        . "$ENV_FILE" || exit 1
        set +a
        "$(relay_binary)" app-deploy-check "$APP_ORIGIN"
    ) || return 1
    [ "$(owner_origin "$ENV_FILE")" = "$APP_ORIGIN" ] &&
        [ "$(env_file_value "$ENV_FILE" HERDR_CLOUDFLARE_PAGES_PROJECT)" = "$PAGES_PROJECT" ] &&
        [ "$(env_file_value "$ENV_FILE" HERDR_CLOUDFLARE_PAGES_BRANCH)" = "$PAGES_BRANCH" ] &&
        [ "$(env_file_value "$ENV_FILE" HERDR_APP_DEPLOY_NPX)" = "$NPX_BIN" ] &&
        [ "$(env_file_value "$ENV_FILE" HERDR_APP_DEPLOY_NODE_DIR)" = "$NODE_DIR" ] &&
        [ "$(env_file_value "$ENV_FILE" CLOUDFLARE_API_TOKEN)" = "${CLOUDFLARE_API_TOKEN:-}" ] &&
        [ "$(env_file_value "$ENV_FILE" CLOUDFLARE_ACCOUNT_ID)" = "${CLOUDFLARE_ACCOUNT_ID:-}" ] &&
        [ ! -d "$CONFIGURED_ORIGIN" ] && record_phone_app_origin "$APP_ORIGIN" "$ENV_FILE"
}

retire_source() (
    unset HERDR_RELAY_ENV HERDR_PLUGIN_CONFIG_DIR HERDR_RELAY_PORT HERDR_GATEWAY_URL
    select_instance "$SOURCE_BACKEND" || return 1
    local running=false
    if installed_relay_service_active; then running=true; fi
    if [ "$(owner_origin "$SOURCE_ENV")" != "$APP_ORIGIN" ] ||
        [ "$(env_file_value "$SOURCE_ENV" CLOUDFLARE_API_TOKEN)" != "$SOURCE_TOKEN" ] ||
        [ "$(env_file_value "$SOURCE_ENV" CLOUDFLARE_ACCOUNT_ID)" != "$SOURCE_ACCOUNT" ] ||
        ! replace_env "$SOURCE_ENV"; then
        echo "Move incomplete. $DEST_NAME is configured. Rerun Configure App Deployment on $DEST_NAME to clear $SOURCE_NAME." >&2
        return 1
    fi
    if "$running" && ! restart_relay; then
        echo "Settings cleared. Restart the ${SOURCE_NAME#the } relay service ($RELAY_INSTANCE_NAME); it may still advertise ownership." >&2
        return 1
    fi
)

PAGES_BRANCH="$(env_file_value "$SOURCE_ENV" HERDR_CLOUDFLARE_PAGES_BRANCH)"
if [ -z "$PAGES_BRANCH" ]; then
    PAGES_BRANCH="$(env_file_value "$ENV_FILE" HERDR_CLOUDFLARE_PAGES_BRANCH)"
fi
PAGES_BRANCH="${PAGES_BRANCH:-main}"
case "$NODE_DIR$PAGES_BRANCH${CLOUDFLARE_API_TOKEN:-}${CLOUDFLARE_ACCOUNT_ID:-}" in
    *"'"*|*$'\n'*) echo 'Cannot safely store the Node path, branch or credentials.' >&2; exit 1 ;;
esac
if [ "$(cksum "$ENV_FILE")" != "$initial_env" ]; then
    echo 'The destination changed during setup. Rerun Configure App Deployment.' >&2
    exit 1
fi
export -n CLOUDFLARE_API_TOKEN CLOUDFLARE_ACCOUNT_ID
ensure_relay_env "$ENV_FILE"
# Preserve trailing newlines for an exact restore without a credential backup file.
previous="$(cat "$ENV_FILE" && printf _)"
replace_env "$ENV_FILE"
if ! verify_destination; then
    echo "Failed to verify $DEST_NAME or record its pairing origin. Restoring its previous settings." >&2
    if ! replace_env "$ENV_FILE" restore; then
        echo "Failed to restore $ENV_FILE." >&2
    elif ! "$SCRIPT_DIR/service.sh" install; then
        echo "Settings restored, but $DEST_NAME could not restart." >&2
    fi
    exit 1
fi
unset previous
if [ -n "$SOURCE_ENV" ]; then
    retire_source
    echo "Moved ownership of $APP_ORIGIN from $SOURCE_NAME to $DEST_NAME."
fi

echo ""
echo "✓ $PAGES_PROJECT may now deploy $APP_ORIGIN after confirmation from the phone."
echo "  Production branch: $PAGES_BRANCH"

CURRENT_VERSION="$(
    "$(relay_binary)" version --json \
        | sed -n 's/.*"version":"\([^"]*\)".*/\1/p'
)"
echo ""
read -r -p "Deploy app version $CURRENT_VERSION now? [Y/n]: " DEPLOY_NOW || DEPLOY_NOW=n
case "${DEPLOY_NOW:-y}" in
    y|Y|yes|YES)
        echo ""
        echo "Validating and publishing the committed app bundle..."
        set -a
        # shellcheck source=/dev/null
        . "$ENV_FILE"
        set +a
        if ! "$(relay_binary)" app-deploy-configured; then
            echo ""
            echo "✗ Initial app deployment failed. The authorization was preserved." >&2
            echo "  Rerun this action when you are ready to try again." >&2
            exit 1
        fi
        echo ""
        echo "✓ The public app is updated. Reopen it if the installed PWA does not reload."
        ;;
    n|N|no|NO)
        echo ""
        echo "No app was deployed. Rerun this action for the first deployment;"
        echo "later app releases can be deployed from Settings on the phone."
        ;;
    *)
        echo "✗ Enter y or n." >&2
        exit 1
        ;;
esac
