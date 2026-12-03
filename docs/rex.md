# A relay for Rex

Pair Rex as its own computer, shown as `<hostname> (rex)`. It can run beside
the Herdr TUI and core relays. Tested on macOS with **Rex 0.1.0-preview.25,
API revision 24**.

## Set up and pair

Open Rex first. Only the account running the Rex server can use its socket;
install and run the relay as that account. The relay never starts Rex.

Install a relay release with Rex support. Open the setup menu printed by the
installer, or open **Setup** in the Herdr plugin. The menu offers **Rex**
alongside the other detected relays when it finds the Rex server's socket,
`REX_SERVER` (set in every Rex terminal), `rex` on PATH, or a Rex relay already
configured. If only Rex is detected, it goes straight to the transport choices.

- **Tailscale → Always on Tailscale** publishes this relay on HTTPS port 8445.
- **Cloudflare → Stable Tunnel** sets up a dedicated tunnel, hostname and
  background service. Choose **Temporary Cloudflare Tunnel** for a temporary URL.

Scan the pairing QR with the phone. To add Rex to an existing phone app, choose
its existing app origin when printing the QR. WebRTC gateway setup is TUI-only.

From the repository root, choose one of these instead of the menu:

```sh
HERDR_RELAY_BACKEND=rex bash relay/tailscale-setup.sh
# Or:
HERDR_RELAY_BACKEND=rex bash relay/stable-setup.sh
```

For an installed release, use its `current/relay/` scripts instead of the
checkout's `relay/` scripts. To remove Rex, first turn off its Tailscale path
or remove its stable tunnel from the menu, then run
`HERDR_RELAY_BACKEND=rex bash relay/uninstall.sh`. This keeps the shared
release and other relays. Remove Rex before uninstalling the shared release.

## Socket and local state

Set `REX_SERVER` to a `unix://` URL before setup to select a different socket.
The default is `~/Library/Application Support/rex/server.sock` on macOS and
`$XDG_RUNTIME_DIR/rex/server.sock` on Linux.

The relay listens on 8379 (relay) and 8380 (plugin/UDP). Its private env file
is `$XDG_CONFIG_HOME/herdr-mobile-relay-rex/relay.env` (normally under
`~/.config`); an explicit `HERDR_RELAY_ENV` selects a different file and its
directory becomes the runtime directory. Cache lives in
`$XDG_CACHE_HOME/herdr-mobile-relay-rex` (normally under `~/.cache`).
The service is `com.herdr-mobile-relay-rex.service` on macOS and
`herdr-mobile-relay-rex.service` on Linux.

## What works

Recognised agents appear under their Rex session (workspace) and window (tab);
plain shell terminals do not. Read the screen and scrollback, send prompts or
text, and answer approvals with keys. Status changes arrive from Rex events.
A blocked child takes precedence; an error appears as done, and agents without
status reports appear as unknown.

| Agent tested | Status seen in Rex |
| --- | --- |
| Claude Code 2.1.335 | Idle, working (with the current step), done and blocked. Permission prompts and an open dialog both reported blocked. |
| Codex 0.173.0 | Idle, working, done and blocked. The permission prompt reported blocked without a message, and only with `approvals_reviewer="user"`, not automatic review. |
| Pi 1.8.0 | Idle, working and done. Stock Pi has no approval prompt; blocked was not observed. |
| OpenCode 2.4.2 | Idle and working. It ends a turn with idle and never reports done. No permission prompt was observed in the probe. |

The Rex relay does not yet manage workspaces, tabs or worktrees; launch, stop
or rename agents; resize sessions; send secret input; or provide Conversation,
Pi integration or phone-driven updates.
