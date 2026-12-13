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
configured. If only Rex is detected, the menu goes straight to the transport choices.
Select **Both** or **All three** to set up every detected relay in turn over
stable Cloudflare or Tailscale, with a QR for each.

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

## Remove only the Herdr TUI relay

With a Rex or herdr-app service installed, you can remove just the TUI relay.
If it uses a custom configuration, keep `HERDR_PLUGIN_CONFIG_DIR` or
`HERDR_RELAY_ENV` set through teardown and any uninstall retry.

1. If the TUI relay publishes the phone app, move that role to the other relay
   with **Cloudflare → Configure App Deployment**.
2. On the TUI relay, choose **Tailscale → Turn Always on Tailscale Off** or
   **Cloudflare → Remove Stable Tunnel**, whichever applies. A tunnel you
   configured yourself, outside setup, stays in your Cloudflare account.
3. Use the Herdr plugin's `uninstall` action or run
   `HERDR_RELAY_BACKEND=herdr bash ~/.local/share/herdr-mobile-relay/current/relay/uninstall.sh`
   and confirm.
4. Remove the old TUI relay from the phone's relay list.

This removes the TUI service, its settings, state and cache entries, and the
Herdr plugin registration. If another relay's Cloudflare tunnel config or
credentials file is inside the TUI configuration folder, uninstall stops and
names the file to move. If Herdr is unavailable, run the printed command
later to unregister the plugin. The shared release, `herdr-mobile-relay`
command, agent hooks, Pi extension, speech engine and voices, other relays and
their phone pairings stay in place. With only the TUI relay installed, the
same action still runs a full uninstall.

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
plain shell terminals do not. Read the screen and scrollback, send prompts,
text, keys and passwords, and answer approvals and questions. Status changes
arrive from Rex events. A blocked child takes precedence; an error appears as
done, and agents without status reports appear as unknown.

From the phone you can also manage Rex as on the Herdr TUI:

- **Workspaces and tabs** are Rex sessions and windows. Create, rename, reorder
  and close workspaces, and create, rename and reorder tabs. Renaming an agent
  renames its tab.
- **Agents** start from a profile in a new workspace, a new tab or an existing
  tab, in the directory you choose. A first prompt waits until the agent
  reports that it is idle. Stop closes the agent's terminal; Clear starts a
  fresh agent in the same tab before closing the old one.
- **Passwords** go only to a recognised password prompt in a terminal that Rex
  reports is not echoing input.
- **Pi's runtime commands**, skills and templates appear in the slash-command
  list once the relay's Pi extension is installed: turn on **Pi Integration**
  in Settings, then reload Pi. The installed Rex service offers the switch
  unless the Herdr TUI service is installed, even if that service is stopped.
  Reconnect after installing or removing a service to see where the switch
  moved. For foreground Rex without a switch, use the [Pi CLI](updates.md#pi-integration).

| Agent tested | Status seen in Rex |
| --- | --- |
| Claude Code 2.1.335 | Idle, working (with the current step), done and blocked. Permission prompts and an open dialog both reported blocked. |
| Codex 0.173.0 | Idle, working, done and blocked. The permission prompt reported blocked without a message, and only with `approvals_reviewer="user"`, not automatic review. |
| Pi 1.8.0 | Idle, working and done. Stock Pi has no approval prompt; blocked was not observed. |
| OpenCode 2.4.2 | Idle and working. It ends a turn with idle and never reports done. |
| Qoder 1.1.99 | Idle, working, blocked (folder trust) and error (shown as done). |
| agy 1.5.18 | Idle, working, done and blocked, including folder trust and file permissions. |
| Omp 19.2.1 | Idle, working and done. Rex drops Omp's working report at the start of each turn; the relay keeps it working until Omp reports again. |
| Grok Build 1.0.92 | Idle, working (with messages), done and blocked, including folder trust and file edits. |
| Kimi Code 2.5.0 | Idle, working, blocked (folder trust) and error (shown as done). |
| Cursor 2026.10.22 | Recognised; reports no status, so it appears as unknown. |
| Hermes | Recognised by its `~/.hermes` installation; reports no status, so it appears as unknown. |

An installed Rex relay can [publish a separately hosted phone app](updates.md#the-deployment-owner-role)
without Herdr. Choose **Cloudflare → Configure App Deployment** in setup.

Not available on Rex: Git worktrees and the WebRTC gateway transport.

Foreground (Quick Start) Rex relays must be updated manually. An installed Rex
service supports [phone updates after a one-time manual upgrade](updates.md#update-relays-from-the-phone).

## Conversation

Conversation needs to know which session an agent is in. The Rex relay accepts
a session only while it belongs to the process now in the foreground of that
terminal, so a restarted agent never shows the previous one's history.

Setup installs the Conversation hooks when the shared release is installed.
Run `herdr-mobile-relay agent-hooks status` to check for stale hooks. If setup
could not install them, run `herdr-mobile-relay agent-hooks install` from the
installed release.

| Agent | Where the session comes from | What to set up |
| --- | --- | --- |
| Claude Code | The relay's hook, or Rex's resume record (`claude --resume`). | Restart Claude Code. `rex skill setup` also works. |
| Pi | Pi's resume record in Rex (`pi --session`), or the Pi bridge if no resume record applies. | Pi 1.6.1 or later. For the bridge, enable **Pi Integration** and reload Pi. |
| Codex, OpenCode, Cursor, Qoder, agy, Omp | The relay's hook. | Restart the agent. Codex also needs `codex --no-daemon` and the hook approved in `/hooks`, as below. |
| Hermes, Grok | Their session registries, as on core. | Nothing. |

The hooks run the installed relay, so they report from Rex terminals only with
a release that supports Rex. Inside a Rex terminal, a hook checks that it runs
under the terminal's foreground process, then saves a separate record per agent in
`~/.local/state/herdr-mobile-relay/rex-sessions/`, readable only by you. It
changes nothing in Rex. Records of closed terminals are removed after an hour.

Codex runs its hooks in its shared background server by default, outside the
Rex terminal, so the hook cannot tell which terminal the session belongs to.
Codex started from the phone gets `--no-daemon` from the relay. For Codex you
start yourself, use `codex --no-daemon`, or add to `~/.zshrc`:

```zsh
if [[ -n "$REX_BLOCK" ]]; then
  codex() { command codex --no-daemon "$@"; }
fi
```

Codex shows "1 hook needs review before it can run" until the hook is approved
in `/hooks`, and again after `agent-hooks install` points it at a different
relay binary.

## Resize Session

With **Resize Session** on, opening a Rex agent on the phone resizes its
terminal in Rex to the phone, so the program redraws at the phone's width.
The Rex app shows the same, smaller terminal meanwhile. With several phones,
the narrowest width and shortest leased height win.

When the phone closes the agent, disconnects or turns Resize Session off, or
the relay stops, the terminal goes back to the size the Rex app wants. If the
Rex app takes the terminal back while a phone has it open, the relay leaves it
there until the phone asks for a different size or another phone opens the
agent.
