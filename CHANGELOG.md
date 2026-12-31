# Changelog

Notable user-facing changes to Herdr Mobile Relay are documented here. The
project follows [Semantic Versioning](https://semver.org/).

## [Unreleased]

### Fixed

- The phone connects right away when many agents have finished work. The relay
  read the replies for the Activity list from long conversation logs before it
  completed the connection, so the phone could give up and try again, and other
  updates and notifications waited. Replies the relay hasn't read yet now follow
  shortly after the connection. A very long Activity list leaves out the text of
  its oldest entries, to stay small enough to send.

## [0.30.1] - 2026-12-16

### Changed

- Without the Herdr TUI, `install.sh` now installs its own release when you
  don't name a version, so piping it from `curl` into `sh` is enough.

### Fixed

- The phone shows Claude Code questions again. Claude Code 2.1.339 changed
  their layout, and the relay stopped recognizing single and multiple choice
  questions, forms with several questions and their review page, also when
  Herdr shows the agent as idle or done. Permission prompts in a named Claude
  session (`--name` or `/rename`) or above the task list now show their
  options too.

## [0.30.0] - 2026-12-14

### Added

- An installed Rex or herdr-app relay can now publish a separately hosted phone
  app without Herdr TUI. Use **Cloudflare → Configure App Deployment** to move
  that role between relays on the same computer.
- **Settings → Updates** names the relay that publishes the app and explains
  why an update is blocked. Manual update help now includes commands for Rex
  and herdr-app.
- You can remove the Herdr TUI relay without losing your Rex or herdr-app
  pairings or downloaded speech voices. If another service is installed,
  setup asks you to move app publishing before removing the publisher's
  Tailscale path, stable tunnel or TUI relay. If another relay's Cloudflare
  tunnel config or credentials are in the folder being removed, uninstall
  stops and names the file to move.

### Changed

- You can now manage **Pi Integration** from your phone with just the Rex or
  herdr-app relay service installed. The switch appears on one service at a
  time: Herdr TUI first, then Rex, then herdr-app. Reconnect after installing
  or removing a service to see where the switch moved. Your Pi profiles keep
  their settings.

### Fixed

- In Rex and herdr-app, when one agent starts a different agent, the phone
  keeps showing the original agent's Conversation instead of switching to
  the wrong log or saying it is unavailable. After updating, restart
  Claude Code, Codex, Cursor, Qoder, OpenCode, Omp and agy so their
  Conversation appears again.
- **Copy** works again for Pi agents. The relay now submits Pi's `/copy`
  command instead of leaving it typed in the editor, and it no longer reports a
  busy composer when an extension such as pi-powerline-footer changes Pi's
  editor or footer.
- **Copy** works again with recent Codex versions.
- **Copy** no longer adds `/copy` to a prompt you've typed in Claude Code,
  Codex, Kimi or Qoder. It asks you to finish or clear the prompt first.

## [0.29.4] - 2026-12-11

### Fixed

- The phone no longer shows an **App error** banner, such as "Relay
  confirmation timed out", when the list of paired devices does not arrive
  after the phone connects. Reading a long reply aloud no longer shows it
  either when the next part fails after you stop the reading. If the next
  part fails while the previous part plays, the reading stops with its usual
  error when it gets there, and a reading that fails no longer leaves the
  computer preparing a part that will never play.
- The relay no longer reads Claude Code and Qoder transcripts from their
  start every minute to refresh session titles. With long sessions open, this
  could keep most of a CPU core busy while no phone was connected. A title
  after a line longer than 1 MiB is no longer missed.

## [0.29.3] - 2026-12-10

### Changed

- The relay no longer writes prompts, agent replies, questions or approval
  commands to its activity file on disk, so private sessions such as
  encrypted Pi transcripts don't leave a plaintext copy. Activity still shows
  them while the relay runs. After a relay restart, a finished turn shows its
  reply only if the relay can read the agent's own transcript. Prompts and
  replies saved by earlier releases are removed from the file on the next
  start; use **Activity → Delete all** to also remove the question and
  approval text they saved.

### Fixed

- Reader devices can no longer open workspace files or Git diffs. When an agent
  worked in your home folder, a reader could read the relay's paired-device
  secrets and sign in as a controller. Readers still see file names and Git
  status. If you paired a reader you don't fully trust, use **Reset All
  Devices** on a controller and pair your phones again.

## [0.29.2] - 2026-12-07

### Fixed

- `herdr plugin install` no longer fails and rolls back when Herdr isn't
  running. It now checks that the relay restarted on the new release, and the
  relay connects once Herdr starts. Its rollback no longer reports a failure
  for the same reason.
- `herdr plugin install` also restarts installed core and Rex relays, which
  kept running the previous release, as updating from the phone already did.

## [0.29.1] - 2026-12-07

### Fixed

- Conversation no longer shows only your prompts, without Claude Code or Qoder
  replies, when the agent's folder path contains an emoji.

## [0.29.0] - 2026-12-06

### Added

- Pair a Rex relay over Tailscale or Cloudflare to see agent status, read
  terminal screens and scrollback, answer prompts, read Conversation, and resize
  terminals to the phone with Resize Session. See the [Rex guide](docs/rex.md).
- On Rex, create, rename, reorder and close workspaces and tabs, start, stop and
  clear agents, send passwords, and use Pi's runtime slash commands from the
  phone, as on the Herdr TUI. Git worktrees stay TUI-only.
- Update installed herdr-core and Rex relays from the phone, after a one-time
  manual upgrade to this release. The update restarts every active installed
  relay service and rolls back if the relay you updated from does not come back.
- On herdr-core, viewing a result in herdr-app clears **New result** on paired
  phones.
- On herdr-core, controllers can stop the current turn from **More → Stop turn**
  and see what happened.
- On herdr-core, the phone warns when a sent prompt didn't start the agent
  working.

### Changed

- Set up all detected Herdr TUI, core and Rex relays together over a stable
  Cloudflare tunnel or Tailscale, with a separate QR for each.
- Core and Rex setup install the agent hooks that Conversation needs, when the
  shared release is installed. `agent-hooks status` warns when a hook points to
  a different or missing relay binary.
- `install.sh` refuses downgrades unless you set `ALLOW_DOWNGRADE=1`.

### Fixed

- On the Herdr TUI, Resize Session no longer makes a pane wider or taller
  than its own size, which wrapped every line on tablets, desktop browsers
  and landscape phones, and on the computer too.
- Updating a Herdr TUI relay from the phone also restarts installed core and
  Rex relays, which kept running the previous release.
- Stopping or clearing an agent no longer reports "outcome unknown" when the
  terminal closes before the stop returns.
- A prompt given when starting an agent is typed even when the agent's session
  is discovered just after it becomes ready.
- Claude Code approvals that show the command between dashed lines, as in
  Claude Code 2.1.335, now show that command on the phone instead of a dashed
  line.
- Answering a Claude Code approval from the phone no longer fails with
  "Approval choices are no longer available" while Claude blinks the dot on
  the tool line above the dialog.

## [0.28.0] - 2026-11-30

### Added

- Home shows how long each agent has been waiting or working, and how long ago
  a new result arrived. A relay must run 0.28.0 or later for its agents to show
  these times.
- Choose, reorder and remove terminal keys in **Manage agent → Edit key row**,
  including one-tap Ctrl+C and other Ctrl+letter keys, Shift+Tab and single
  arrow keys. The choice applies to every terminal on that device.
- While Claude Code, Codex, Pi, Oh My Pi or OpenCode is working, the prompt
  field shows **Adds to task**: these agents add a prompt sent mid-task to the
  task they are running instead of keeping it for later.
- Search Settings by label without leaving the page.

### Changed

- Home rows show the pane name, a status word (Needs input, Working, New
  result, Idle) and a status shape, so states can be told apart without colour.
  Workspace cards count new results. Search by the pane name to see its path.
- Agent pages keep Back, the Terminal/Conversation switch and workspace
  inspection in the header; other actions move to **More**. When another agent
  needs input, More says **Next blocked** instead of adding a row below
  Terminal, which leaves more room for output. Photos and files share one
  **Attach** button.
- Agent replies sit directly on the page, and code in conversations, workspace
  files and diffs is coloured for JavaScript, TypeScript, Go, Python, JSON and
  Bash. Copied text is unchanged.
- The `/` suggestions list the commands you used recently for that kind of
  agent first.

### Fixed

- Conversation and Full history show answers from OpenCode 2.4 and later.
  Before, only your prompts appeared (#264).
- Opening Conversation or Terminal on a read-only device no longer clears a new
  result for other devices. Controllers still clear it by opening the agent.
- Agent rows, the side rail, agent search and Activity no longer show Pi
  session file paths as labels.

## [0.27.0] - 2026-11-23

### Added

- Use Home, End, Page Up and Page Down from the phone's Arrow keys menu to
  move through terminal output. Update the relay to see the new keys.
- Pin supported live questions and approvals even when Herdr reports the agent
  as idle, so the phone can show the choices instead of announcing a completion
  while the agent still needs an answer.
- Review recorded file edits on your phone in Full history. Supported tool cards
  show the requested additions and removals alongside the tool's result.
- Scan a computer’s setup QR code from inside the app to pair without going
  through Safari on iPhone and iPad (#54).
- Tap printed workspace file paths in Conversation or Terminal to open a
  read-only preview at the referenced line. No relay update is needed.

### Changed

- An approval or question alert can reach a previously unreachable phone for
  up to 24 hours, depending on the push provider. An answered or replaced
  request can be withdrawn before the phone reconnects. With an updated app
  and relay, the newer alert for an agent also replaces one already on screen.
- Tap an approval or question notification for up to 48 hours, as long as the
  original request is still current. The tap opens the agent without approving
  or replying.
- Tapping a terminal key briefly flashes it instead of showing a status line
  that pushed the terminal up and back down. Armed modifiers stay highlighted,
  screen readers still announce each key, and a failed send still shows a
  notification.

### Fixed

- When the Herdr TUI is stopped, the phone now tells you to start it with
  `herdr` instead of showing a generic inventory error.

## [0.26.1] - 2026-11-19

### Added

- Try the phone app in your browser with sample computers and scripted agent
  replies, without installing or pairing a relay.

## [0.26.0] - 2026-11-18

### Changed

- The relay now starts even if old push keys or subscriptions cannot be parsed.
  If push notifications stop after updating, turning Push Notifications off and
  on in Settings restores them.
- Interface sizes saved before 0.10.0 and never changed now reset to the
  default. Sizes saved by newer app builds are unchanged.
- Relay status and `/healthz` now report `gateway.stun.mapped` as a single address
  string instead of an array, or an empty string before discovery succeeds.
- Relay rows in Settings now use the same wording as the update screen while an
  update is scheduled, verifying or installing.
- A hand-edited `relay.env` value that refers to another variable with `$` is
  now rejected by the update and event-hook paths, with an error naming the
  key. Literal plain, single-quoted and double-quoted values work as before.

### Fixed

- When loading conversation history stops after its two-minute limit, the status
  line now always shows why, instead of sometimes staying on "Loading
  conversation context…" or showing nothing.
- The README in a generated gateway bundle now names the current setup menu path
  to an already running gateway.
- Cloudflare setup links, status, and hostname changes now read quoted tunnel
  hostnames and trailing comments correctly. Hostname changes also accept pasted
  HTTPS or WebSocket URLs and reject invalid domain labels before routing.
- Empty conversations now show their explanation once instead of repeating it
  above the message list.
- Failed commands now keep the correct action name in results and activity,
  including prompts rejected because their agent session changed.
- Release bundles now include `relay/rotate-token.sh`, so the documented
  key-rotation command works from an installed release.
- Self-hosted gateways deployed with the generated Compose bundle now honor
  `HERDR_GATEWAY_MAX_RELAYS` and `HERDR_GATEWAY_MAX_CLIENTS` from `.env`, so
  operators can change the gateway-wide connection limits.
- Clearing activity history no longer leaves the relay stuck when the clear
  fails; the phone now gets the failure result.
- Stable setup and hostname changes no longer leave a temporary folder behind
  each time they finish.

### Removed

- `HERDR_SQLITE_BACKEND` and the external `sqlite3` backend. Conversation history
  always uses the SQLite driver built into the relay; no `sqlite3` command is needed.
- Support for upgrading installs older than 0.20.0. Uninstall them before
  installing this version, then pair every phone again.

## [0.25.1] - 2026-11-10

### Fixed

- Claude Code questions can be answered from the phone in a named session, or
  while the task list is showing. The name in the input rule and the task panel
  under it hid the question, so the agent showed as blocked with nothing to
  answer (#155).
- omp asks render as tappable cards again when the TUI status bar or extension
  output sits below the dialog (#153).
- Reading older history of a long, active conversation no longer fails with a
  storage-limit error after repeated reads; the relay now frees space held by
  older, unused copies. (#157)

## [0.25.0] - 2026-11-05

### Added

- Read native Grok conversations, including tool results and turns from before
  compaction. Session titles use the generated title, then the session summary;
  rewinds remove discarded turns and mark older history cursors as changed.
- Run a second relay for herdr-core beside the TUI relay, so agents in herdr-app
  appear as a separate computer on your phone; install a background service and
  pair it with Tailscale or Cloudflare, or let the setup menu set up and pair
  the TUI relay, the core relay, or both. Read screens and scrollback, send
  prompts and keys, type single-line text without Enter, answer questions, enter
  secrets at hidden prompts, start, clear, restart and stop agents, rename and
  reorder tabs, rename and reorder workspaces, and use Pi commands and activity,
  plus the Conversation view (history and live) for Pi, Claude Code, Codex,
  Cursor, Omp, OpenCode, Hermes, Qoder, agy (Antigravity), Grok and Kimi.
  Install hooks for Claude Code, Codex, Cursor, Omp, OpenCode, Qoder and agy;
  Hermes, Grok and Kimi need no hook.
  Resize Session fits the shared core terminal to your phone; resizing the
  desktop window takes the size back. Creating and closing workspaces, and
  worktrees, colour and phone-driven updates are not available on core yet.

### Changed

- Clear Agent now also works for agents you started on the computer, not only
  those started from the phone. The new agent runs with the relay's launch
  command for that agent, so options from the original command line are not
  kept.

### Fixed

- Clear Agent now opens the replacement agent instead of showing an error when
  the old agent disappears before clearing finishes.
- Conversation for Qoder now finds sessions in folders whose path contains a dot
  or other punctuation, such as a home folder named `first.last`.
- Idle agents no longer look finished on the phone. The idle ring let a light
  logo, such as Claude Code's or Codex's, show through its centre, so it looked
  like the filled dot of an unread result.

## [0.24.0] - 2026-11-02

### Added

- Connect through Tailscale Serve on your own tailnet, with an isolated dev
  tunnel or a persistent background service and setup QR. Always on Tailscale
  replaces a selected WebRTC gateway after confirmation.

### Changed

- Group setup actions under Cloudflare, WebRTC and Tailscale so each connection
  path shows only its own choices, and explain the phone app choice: the hosted
  app versus the app served by this computer. Each menu screen replaces the
  previous one, and Ctrl-D after an action closes the menu.
- Read Oh My Pi settings with a standard YAML parser. A settings file that is
  not valid YAML is now ignored as a whole instead of being partly salvaged, so
  skill commands follow the defaults until the file is fixed.

### Fixed

- Refresh an open Conversation and resume live updates after a relay reconnect
  interrupts its history request.
- Keep terminal styling correct after extended-color codes with a zero channel
  and after trailing resets such as `31;0`.
- Focus Cancel when a destructive workspace confirmation opens and when it
  escalates to force removal, so a stray Enter cannot confirm it.
- Expand `~` in Pi profile skill paths exactly once, so a bare `~` or
  `~/skills` resolves to the home directory instead of a `~` folder inside it.
- Carry the conversation error reason code to the app so it can show the right
  message.
- Keep the phase, code and retry safety of workspace move refusals.
- Stop delayed terminal reads from running after their relay connection was
  replaced, closed or disconnected.
- Stop UPnP port mapping from following redirects away from the router that
  answered discovery.
- Reject operation requests whose type and action disagree, consistently for
  authorization, audit and dispatch.
- Cancel tab and workspace reordering cleanly and release its pointer when the
  gesture is interrupted.

## [0.23.5] - 2026-10-29

### Added

- Protect self-hosted gateway registrations with an optional shared registration
  token and relay-id allow-list. Relays prove knowledge of the token without
  sending it over the wire; both restrictions must pass when configured.
- Support Antigravity CLI (`agy`) panes: its own logo and name, clean
  **Conversation** and **Full history** from the native conversation database
  with live updates, slash command suggestions for builtins and
  `~/.gemini/skills`, and approval cards for its permission dialog. Approval
  cards appear only once Herdr marks the dialog as blocked; Herdr's agy manifest
  does not yet detect the Antigravity CLI 1.4.7 dialog.

### Fixed

- Use the rightmost non-empty `X-Forwarded-For` entry across all header fields
  behind a trusted reverse proxy, preventing forged earlier fields or entries
  from bypassing per-IP rate limits.
- Forward the optional registration token and relay-id allow-list from generated
  deployment bundles into the gateway container.
- Preserve existing gateway `.env` settings when regenerating or uploading a
  deployment bundle, so normal upgrades cannot clear registration protection.
- Detect Antigravity conversation commits even when the relay polls between
  WAL writes and commit publication.
- Recognize ANSI-styled Antigravity approval menus and keep pending approvals
  valid when focus or the quota countdown changes, while still rejecting
  responses to a changed command.

## [0.23.4] - 2026-10-27

### Fixed

- `/reload` in Pi now picks up an updated relay command integration. Pi kept
  running the previous version until it was restarted, so after a relay update
  the phone could miss new slash-command or activity behaviour.
- A Home Screen app that restarts on an outdated build address after an update
  now opens the deployed build instead of reopening the old one from the
  browser cache.

## [0.23.3] - 2026-10-26

### Fixed

- Queue terminal key taps instead of dropping them while the previous key waits
  for its relay acknowledgement. On a high-latency link such as a Cloudflare
  tunnel, a quick second **Esc** was ignored because the key row disabled itself
  until the first send was confirmed, so agents that stop on a double Esc could
  not be stopped from the phone. Taps queued before or after the question view
  closes are still sent once that acknowledgement arrives. (#82)

### Changed

- Replace **Type in terminal** with a **Keyboard** button in the terminal key
  row, shown only when the composer cannot send: the agent awaits an approval
  or question answer, its pane needs inspection, or an earlier terminal send is
  unconfirmed. It no longer takes a row of its own, which leaves more room for
  terminal output. Delivery warnings show its icon instead of naming it, and
  the panel's long back button is now **Close**.

## [0.23.2] - 2026-10-25

### Added

- Show questions that Claude Code asks (AskUserQuestion) in **Conversation**
  and **Full history**, with their options and the chosen answer. While the
  agent waits for a reply, the question is marked as waiting. (#63)

## [0.23.1] - 2026-10-25

### Added

- With two or more computers paired, toggle each one above the agent list to
  show or hide its sessions and workspaces. A hidden computer shows a count of
  sessions that need attention. Visibility is remembered on this device without
  changing connections, notifications, or the selected home layout. (#76)

### Fixed

- Keep **Settings** steady while the relay sends updates. The Pi Integration
  card no longer reloads on every update, so the page stops shifting and taps,
  such as Back, are no longer lost.
- Treat terminal input state as stale as soon as its 3-second limit passes, so
  a draft typed afterwards is never saved on the phone and the waiting notice
  appears.

## [0.23.0] - 2026-10-24

### Added

- Open supported native histories in clean **Conversation** by default, with
  **Full history** for intermediate messages and tool details. Terminal remains
  one tap away and is the fallback when history is unavailable; saved view
  preferences still win.
- Enable the optional, computer-side **Settings → Pi Integration** to discover
  live Pi commands and stream text, tool progress and extension notices.
  Controllers can enable it for known profiles and inspect per-profile results;
  readers cannot change it. It starts off, refreshes relay-owned copies after
  updates, and requires `/reload` or a Pi restart after changes.
- Show Pi extension notices in Conversation and Full history. A controller can
  reply to a **Needs inspection** Pi pane through its live exact-session bridge
  when fresh terminal evidence permits it. Sends are explicitly unconfirmed;
  uncertainty survives reloads, fences duplicate sends across tabs, and never
  falls back to terminal input. Earlier streamed content cannot be retracted by
  completion-time redaction; see the [Pi privacy policy](docs/conversation-activity.md#pi-privacy-policy).
- Refresh recorded conversation messages and tool activity for Codex, Claude
  Code, Cursor, Qoder, Oh My Pi, OpenCode, Hermes and Oh My OpenCode through a
  bounded 250 ms observation feed. These are updates after records reach disk,
  not token streaming from the running terminal.
- Read supported native Kimi Code journals, including validated undo branches.
  Imports, human-engine-only histories and unsupported structures use Terminal
  fallback. Hidden reasoning, media and injected origins are excluded.
- Open the read-only workspace file and Git inspector from Conversation's
  workspace button. Discover OpenCode custom Markdown slash commands from its
  supported project, user and XDG directories.

### Changed

- Open history recent-first and mount at most 24 messages at a time. Load older
  turns on upward demand or explicit action, preserving the reading anchor.
  Kimi, Hermes and older/unindexed OpenCode histories can still require
  full-session work on a cold open; small pages do not make that cost bounded.
- Keep following new output while streaming until the reader scrolls away or
  selects text; scrolling to the actual end resumes following. Remove Jump to
  latest, Show newer loaded messages, Pi scroll controls and retained terminal
  snapshots instead of cluttering Conversation with terminal controls.
- Share prompt drafts, slash commands and attachments across both views.
  Literal input and terminal keys remain explicit Terminal-only controls;
  drafts stay editable while structured input or uncertain delivery blocks sends.
- Turn **Resize Session** on by default; explicitly saved off choices stay off.
  Terminal height leasing remains off by default. Conversation never resizes panes.

### Fixed

- Revalidate connections after wake, focus and network changes, preserve visible
  output during recovery, and stop retrying a rejected paired device. Remote
  tokenless relays cannot silently reconnect through plaintext development mode.
- Keep updates, provisional messages, attachments and input delivery tied to the
  exact target. Never persist text typed while terminal echo evidence is stale,
  missing, hidden or belongs to another target.
- Preserve Terminal's reading position and following state across structured
  questions, layout changes and small scroll-up gestures.
- Bound slash-catalog reads, honor Pi trust-directory decisions, retain Oh My Pi
  registry order, and recover cached phone stylesheets without clearing storage.
- Nest list items indented to their parent item's text in Conversation and
  keep code blocks indented under an item inside it. Keep lists together across
  blank lines, and keep a numbered list's numbering after a code block
  interrupts it.
- After a deploy, reload an already open app into the deployed build when
  Conversation, the launch form, question controls or Type in terminal fail to
  load. Without a newer build, an automatic Conversation opening falls back to
  Terminal instead of an error. Automatic reloads wait while a terminal send is
  unconfirmed or a draft is not saved on this phone, and **Load Update** names
  what it would discard.
- Deliver every OpenCode and Hermes conversation update. An update written
  while the relay was reading could be missed until the next change.

### Upgrade

Restart the relay after upgrading. Enable or inspect **Settings → Pi Integration**
for each computer that uses it, then `/reload` or restart its affected Pi panes.
Existing relay-owned integrations are refreshed automatically; Herdr's own
integration and settings are left untouched.

## [0.22.13] - 2026-10-23

### Changed

- Show approval choices in full, wrapping long labels and paths instead of
  cutting them off. Approval and answer buttons on agent cards have a 44px
  minimum height on touch screens; terminal controls keep their compact size.
- Answer a short standalone single-choice question directly from its agent
  card when it has up to four plain options. More… opens the full form;
  longer questions, described options, and questionnaires keep the full form.
  Follow-up questions refresh the card in place without opening the terminal,
  and the card and answer form show consistent follow-up messages. (#73)

## [0.22.12] - 2026-10-23

### Fixed

- Keep the terminal at the reader's position after a small scroll up, even
  while the agent keeps rewriting its last line. Following resumes only when
  the reader returns to the bottom or taps Jump to latest. Long scrolls near
  the bottom render the visible rows instead of leaving a blank viewport. (#71)

- Stop filling the Herdr server log with a failed `workspace.move_block`
  request every 30 seconds. That request is the relay's capability check, and
  Herdr's refusal is the expected answer. The relay now checks once per Herdr
  server and again only after a reconnect, the same as its `tab.move` and
  `pane.read` checks. (#70)

## [0.22.11] - 2026-10-21

### Added

- Start Devin CLI agents from relay-provided launch profiles. Herdr already
  supports `--kind devin`; the relay now offers a `Devin` profile whenever the
  `devin` executable is on its `PATH` or Herdr's Devin integration is
  installed, and resolves Herdr's `devin-cli` and `devin cli` aliases to it.
  The agent list names these panes `Devin` instead of the raw `devin`.
- Choose a Hermes profile when starting a Hermes agent from the phone. The
  launch form lists the profiles installed on the computer and starts Hermes
  with `-p <profile>`. The default choice passes no profile, so Hermes keeps
  the one set with `hermes profile use`. A profile that is missing or deleted
  is refused before any pane is created.

### Fixed

- Do not offer Start Agent in the home folder. The launch form opened on the
  home folder, which the relay refuses to start an agent in, so a launch with
  the default folder always failed, and only after the tap. Start Agent is now
  disabled there and the form asks for a project folder below home; any such
  folder works as before.
- Stop showing rows that Claude Code writes itself as your messages in Claude
  Code conversation history. Skill bodies, compaction summaries and messages
  relayed from other Claude sessions are hidden; scheduled `/loop` prompts
  carry the same marker, so they are hidden too. Slash commands read as
  `/name args`, `!` shell commands as `! command`, and the output rows of
  those shell commands are hidden. A prompt that only starts with one of these
  tags keeps its full text.
- Document `HERDR_CURSOR_PROJECTS_DIRS` with the other agent directory
  overrides in `docs/agent-directories.md`. Each entry is a Cursor projects
  directory, the parent of `<slug>/agent-transcripts`, not the `.cursor`
  folder above it.

## [0.22.10] - 2026-10-15

### Added

- Read OpenCode 2.x conversation history. History, completion responses and
  activity extracts now work for OpenCode 2.x, on fresh installs and on stores
  upgraded from 1.x, where each session is read from whichever format holds
  it. OpenCode 1.x stores keep working as before. Herdr reports OpenCode
  sessions only with its OpenCode integration: run
  `herdr integration install opencode` and restart OpenCode.

### Fixed

- Show OpenCode conversation history, completion responses and activity
  extracts when a session is resumed from a directory other than the one it
  was created in, such as a subdirectory or another project folder. OpenCode
  resumes a session in its stored directory, so the relay now trusts the
  session ID Herdr reports for the pane instead of rejecting it as belonging
  to a different workspace (#61). Hermes keeps its workspace check.
- Mark OpenCode shell commands that exit with a non-zero code as failed in
  conversation history. OpenCode records them as completed and stores the
  exit code separately.

## [0.22.9] - 2026-10-13

### Fixed

- Accept Cloudflare Pages' single same-origin HTTP 308 redirect from a
  build-specific `index.html` to its directory during phone-app deployment
  verification. This fixes the `canonical public resource must not redirect`
  failure introduced in 0.22.6. Query-changing redirects, additional hops and
  JavaScript/CSS redirects remain rejected; the entry's MIME type and exact
  content digest are still checked. If the old verifier blocks a phone-driven
  upgrade, update the deployment-owner relay manually first, then retry app
  deployment without clearing phone storage or pairing again.

## [0.22.8] - 2026-10-13

### Changed

- Resize Session is now a per-device opt-in, off by default. Settings states
  the cost before you turn it on: while the phone has a pane open, the shared
  terminal is resized to fit it, so the laptop and SSH views of that pane look
  garbled until the phone lets go, and agents may leave narrow copies of their
  output in the scrollback. Resizing may also truncate scrollback and lose
  older output. Herdr has no API to resize a pane's grid and
  terminal together, so this cannot be avoided. Restoration is requested
  when the phone leaves (immediately when the switch is turned off), with
  best-effort preservation of dimensions changed on the laptop meanwhile.
  Lease Terminal Height stays a separate, remembered opt-in, inactive while
  Resize Session is off. Linux and macOS relays only; when off or unsupported,
  controllers keep the desktop width with horizontal scrolling and readers
  wrap. Relays no longer advertise the capability that made apps up to 0.22.7
  resize automatically, and refuse resize requests that do not carry the new
  opt-in. ([#60](https://github.com/0cv/herdr-mobile-relay/issues/60))

### Fixed

- Guard against resizing a closed or replaced terminal. Every resize and
  restore now opens the TTY first and then re-checks the pane's Herdr terminal,
  shell process and TTY before writing through the held descriptor, using
  direct ioctls instead of `stty`. A closed or replaced pane is dropped without
  a write instead of being retried every second forever, and a restore that
  cannot be confirmed is retried at most five times within thirty seconds,
  then logged once with advice to resize the pane locally.
  ([#60](https://github.com/0cv/herdr-mobile-relay/issues/60))

## [0.22.7] - 2026-10-05

### Fixed

- List command and skill files up to 1 MiB in the slash-command palette. Skills
  larger than 64 KiB were silently left out, and commands larger than 64 KiB
  lost their frontmatter, so hidden and non-invocable commands were listed
  without descriptions. Larger files are skipped.
  ([#59](https://github.com/0cv/herdr-mobile-relay/issues/59))

## [0.22.6] - 2026-10-02

Version 0.22.5 was withdrawn; this release skips its version and asset generation.

### Fixed

- Run each macOS update and app deployment worker exactly once. launchd used to
  restart finished workers forever, so a failed update re-ran in full, app
  deployment included, over and over and blocked later updates. The relay
  now removes finished workers, including the endlessly restarting ones left
  by earlier releases, when it starts, before each update or deployment, and
  on every update check. Failed updates no longer leave their job file behind.
  ([#57](https://github.com/0cv/herdr-mobile-relay/issues/57))
- Show Pi's live commands on the phone when Pi runs on Bun on macOS. The Pi
  integration could not identify Herdr's socket there, so none were listed.
- Include a static missing-page response in generated Pages bundles and require
  application-resource revalidation instead of one-year immutable caching.
  Recovery from responses already cached as immutable still needs qualification.
- Include the transaction helper required by native service installers in
  release archives.
- Verify hosted application resources at their canonical URLs, including MIME,
  digest, cache policy, and missing-asset responses, so cached failures cannot
  hide behind cache-busting deployment checks.
- Skip withdrawn asset generations and reject withdrawn application scripts
  when preparing a release.

## [0.22.4] - 2026-10-01

### Added

- Read Cursor Agent conversation history from nested and flat
  `~/.cursor/projects/<slug>/agent-transcripts` layouts, locating transcripts
  from the pane workspace and showing user and assistant turns in History.

### Fixed

- Show an idle agent that is ready for input with a green ring instead of the
  grey reserved for unknown states. A filled green dot still marks a finished
  turn you have not opened yet.

## [0.22.3] - 2026-09-30

### Added

- Pair an iOS browser tab as its own device with **Pair this browser instead**,
  so links opened from other apps, such as push notifications, work in Safari.
  Home Screen pairing stays the default. The `#notify=` agent deep link is now
  documented. ([#54](https://github.com/0cv/herdr-mobile-relay/issues/54))

## [0.22.2] - 2026-09-30

### Fixed

- Load conversation history whenever the relay connection is live, even when
  the phone's browser reports itself offline. Previously the Conversation view
  stayed blank, with no loading status or error, while the terminal kept
  working.

### Changed

- Read Hermes and OpenCode conversation history through an in-process SQLite
  backend by default (`HERDR_SQLITE_BACKEND=auto|native|cli`), so History works
  without a system `sqlite3` CLI. The CLI path remains available as a fallback.
  Native queries stream JSON with early size limits, encode DB paths safely for
  spaces/special characters, and share one error-mapping helper in conversation
  readers. Query timeouts are 10s; an overridden `sqlite3` binary path still
  prefers the CLI (test and escape-hatch compatibility).

## [0.22.1] - 2026-09-26

### Fixed

- Read the expected web bundle identity from the release manifest during
  readiness checks, so stable service setup accepts healthy production releases
  with the real frontend descriptor shape. (Issue #51.)

## [0.22.0] - 2026-09-24

### Added

- Discover Cursor's built-in commands, Markdown commands, and project and
  personal skills in the phone's slash-command palette, respecting Cursor's
  naming, precedence, visibility, and discovery limits.
- Discover live Pi extension commands, skills, and prompt templates from the
  running session when the optional Pi integration is installed. Show partial
  or unavailable discovery clearly while keeping manual command entry usable;
  redact credentials from displayed command provenance.
- Send filter text to an open Cursor model picker without selecting a model,
  with paced keystrokes, live verification, and explicit partial-delivery
  warnings when the picker cannot be confirmed.

### Changed

- Keep verified agent-profile ownership tied to the terminal across relay
  restarts; refuse an unsafe relaunch if the profile or terminal cannot be
  verified instead of guessing an executable from the pane.
- Stage and verify native background-service upgrades before replacing the
  previous service, and retain recovery state when rollback cannot be
  confirmed.

### Fixed

- Deliver prompts to unnamed agents through the pane when Herdr refuses the
  named-agent prompt, without retrying ambiguous or already-dispatched writes.
- Keep launch results and initial prompts bound to the created terminal and
  request ID, including across session discovery and refreshes; report
  uncertain starts and initial-prompt failures without offering unsafe retries.
- Recheck authorization and target identity immediately before Herdr writes,
  so a replaced pane or revoked device cannot receive a stale action.
- Keep release-download credentials out of process arguments, shell traces,
  and unrelated child processes, including version probes and app deployment.
- Use portable shell entrypoints and preserve the inherited PATH for systems
  such as NixOS and Guix.
- Follow symlinked skill directories in generic slash-command discovery,
  and keep Cursor picker controls available through pane status changes while
  rejecting stale picker footers and unsafe attachment uploads.
- Preserve the newly launched agent's identity on the phone when its native
  session appears, instead of dropping the terminal or conversation view.

## [0.21.3] - 2026-09-15

### Fixed

- Expand bounded slash-command discovery and report incomplete catalogs
  accurately on the phone, including catalogs clipped by an older relay.

## [0.21.2] - 2026-09-14

### Fixed

- Select curated natural macOS voices for English, French, German, Spanish,
  and Chinese instead of whichever voice happens to appear first in the system
  listing.

## [0.21.1] - 2026-09-13

### Fixed

- Find Claude Code conversation history, session titles, and completion
  responses when an agent runs from Herdr's `foreground_cwd` instead of the
  pane's original `cwd`, including Git worktrees, while preserving transcript
  root, project, cursor, and continuation isolation.

## [0.21.0] - 2026-09-12

### Added

- Browse older file-backed conversations through bounded local snapshots with
  authenticated cursors, progress reporting, and explicit source and storage
  diagnostics. OpenCode and Hermes keep native pagination, while all providers
  expose tool activity and bounded corruption and omission diagnostics.
- Load conversation exchanges automatically across wire-page boundaries, keep a
  bounded memory-only preview for warm reopens, and reuse verified recent-range
  projections on the relay without persisting transcript data in the browser.

- Report the installed Herdr client separately from the running server version,
  protocol, endpoint generation, and per-feature compatibility evidence.
- Add JSON-backed workspace and linked-worktree management, including inventory,
  create, rename, reorder, explicit group-close confirmation, and separate
  worktree removal.
- Add verified Android and iOS installed-PWA device CI with exact release
  artifacts, cache-recovery coverage, lifecycle checks, and publication gating.

### Changed

- Temporarily disable experimental installed-device CI for automatic checks and
  release publication while it is repaired on `ci-mobile`. Browser checks and
  native release-bundle verification remain required.
- Move ordinary inventory, workspace, tab, and pane-read paths onto Herdr's
  JSON socket surface with capability refreshes after startup and reconnects,
  while retaining safe fallbacks where supported.
- Treat group close as one explicit operation over the currently open group;
  stale phone confirmations are rejected before dispatch, while concurrent
  membership changes are handled according to Herdr's current-group semantics.
- Restrict automatic mobile CI to successful same-repository pushes on `main`
  and configure Android Chromedriver auto-download on the Appium server.

### Fixed

- Follow Claude session continuations from stale session anchors, including the
  first continuation, older pages, and later appends, without losing messages or
  retaining warnings after a missing continuation becomes available.
- Preserve authenticated history snapshots during concurrent appends,
  preparation, validation, and evidence compaction, with bounded request reads
  and retained metadata.
- Clear recovered inventory warnings and publish coherent agent, workspace, and
  status updates across refreshes and reconnects.
- Keep conversation scrolling pinned to new replies when WebKit reports a layout
  scroll before its resize notification, without interrupting readers scrolling
  upward through history.
- Bind delayed workspace-close errors to their originating relay and action so
  a response cannot open or mutate a group on a different computer.
- Stop showing unchecked optional Herdr features as compatibility failures in
  Settings, while retaining warnings for failed checks and unsupported features.
  Compatibility warnings now wrap instead of being cut off on narrow screens.
- Check terminal-read support at startup and after Herdr reconnects without
  targeting a live pane, and record successful lightweight reads, instead of
  leaving Settings stuck on a pending terminal compatibility check.
- Extract the phone version from the `Phone app version` label instead of
  accidentally reporting another version shown on the Settings page.
- Initialize hybrid transport before capability-refresh goroutines can observe
  it.
- Install the Android CA through the supported Pixel Settings flow and verify
  both the user trust store and the fixture HTTPS endpoint.

## [0.20.11] - 2026-09-08

### Fixed

- Complete phone update progress when the new app and stylesheet have loaded
  alongside an older cached manifest bootstrap, instead of remaining at 95%.

## [0.20.10] - 2026-09-07

### Fixed

- Track the phone app as a separate update item and require the newly loaded
  build identity before reporting a fleet update complete.
- Publish build-specific web entries with content-addressed JavaScript and CSS,
  integrity metadata, bounded public verification, and same-origin recovery for
  existing installed apps.
- Bound automatic phone reload recovery and preserve pending update progress when
  a navigation or asset delivery fails.

## [0.20.9] - 2026-09-07

### Added

- Add first-class support for Nous Hermes Agent, including native conversation
  history, session titles, tool activity, response copy, mobile approvals, and
  Hermes branding.
- Add Hermes slash commands with `hermes`, `hermes-agent`, and `hermes agent`
  aliases, 23 built-in commands, and best-effort project, profile, and personal
  `SKILL.md` discovery.

### Changed

- Resolve Hermes state from `HERMES_HOME`, the default `~/.hermes` directory,
  and `HERDR_HERMES_DATA_DIRS` for non-default data locations.
- Keep Hermes approval controls stable while focus, status, and boxed-terminal
  chrome repaint.

### Fixed

- Preserve a pending Hermes composer around response copying, including when
  clearing succeeds but verification is canceled or temporarily fails, without
  overwriting newer composer text.
- Keep mobile approval controls visible for dialogs whose borders use standard
  box-drawing corners, junctions, and tees.
- Normalize empty directory and slash-command responses so `null` arrays from a
  relay do not make the mobile client fail.

## [0.20.8] - 2026-09-05

### Fixed

- Preserve Piper's relative shared-library symlinks during runtime extraction,
  reject archive traversal, and verify a staged engine starts before publishing
  it.
- **Affected cached installations:** run
  `relay/speech-voices.sh --reinstall-runtime`. It replaces only the cached
  runtime and preserves every downloaded voice.

## [0.20.7] - 2026-09-04

### Fixed

- Browse and launch agents from directories with dots in their names, including
  empty directories.
- Resolve Claude Code conversation history for paths with non-alphanumeric
  characters while keeping similarly named projects distinct.

## [0.20.6] - 2026-09-03

### Changed

- Home screen rows say which directory an agent runs in. A workspace card
  names its computer on the first line, next to the label, and spends the
  second line on the workspace directory. Every agent row under it - including
  rows nested in a linked worktree - shows its own working directory instead of
  repeating the computer name and the directory's last segment. Directories
  under the computer's home directory print as `~/code/app`, as the relay's own
  tools print them; anywhere else the absolute path is shown. The relay reports
  its home directory in `push_config` for this.

## [0.20.5] - 2026-09-03

### Added

- Invite devices from a phone paired through a gateway. The invitation link
  carries the gateway list with the computer's relay id and rendezvous key,
  both derived one-way from the relay key, so the invited device can reach the
  computer without holding anything it could bootstrap-pair with. **Invite
  Device** was greyed out on every gateway relay before.

### Fixed

- Version the phone app's script and stylesheet by content hash instead of a
  manually bumped counter. 0.20.3 and 0.20.4 shipped a changed bundle under the
  same counter, so a separately hosted app kept serving the cached 0.20.2 bundle
  for hours after each update and the phone reported the old version.

## [0.20.4] - 2026-09-03

### Fixed

- Preserve paired-device credentials when plugin installation moves an
  existing background service into persistent plugin configuration.
- Keep a newly issued device credential recoverable until the phone proves it
  on a follow-up connection. If the gateway connection drops while delivering
  that credential, the same invitation can retry instead of leaving the phone
  refused.

## [0.20.3] - 2026-09-03

### Fixed

- Install the plugin over an existing background-service setup that has a
  recorded phone-app origin. The installer now accepts the state file its
  migration copies into persistent plugin configuration instead of rolling
  back before service cutover.

## [0.20.2] - 2026-09-02

### Fixed

- Restore gateway and direct WebRTC connections, broken for every phone since
  0.20.0: the phone still recognised the previous encrypted frame header on
  those paths, so the first sealed frame from the relay was read as text and
  the connection dropped right after pairing, leaving the phone refused on
  its retry. The frame header is now a single shared contract pinned by the
  Go and browser test vectors. Cloudflare tunnel connections were unaffected.

## [0.20.1] - 2026-09-02

### Fixed

- Print the setup link again to pair one more phone: every print re-arms the
  relay's one-use bootstrap invitation without revoking the devices already
  paired, instead of refusing the second phone with "client proof did not
  authenticate".

## [0.20.0] - 2026-09-02

### Added

- Upload screenshots, photos, text, Markdown, PDF, JSON, CSV, and common office
  documents in cancellable multi-file batches.
- Read and search native OpenCode and Oh My OpenCode conversation history, with
  validated Oh My OpenCode plan projection.
- Read agent responses aloud on the relay, manage cached Piper voices from the
  phone on supported hosts, and fall back to installed system speech engines.
- Pair named controller and read-only devices with independent revocation and
  per-device notification categories, settle delay, cooldown, snooze, and
  delivery tests.
- Show relay startup failures in a persistent crash banner with recovery
  guidance instead of leaving the browser without a diagnosis.
- Generate scannable QR codes for one-use device invitation links.
- Remember that a computer was paired over the encrypted handshake, so a phone
  whose credential is revoked, reset, or never stored asks for a new invitation
  link instead of retrying an unauthenticated connection it cannot complete.

### Changed

- Replace the shared relay key with named, revocable controller and reader
  device credentials over E2EE v2. Upgrading from v0.19.1 requires a manual
  relay upgrade and re-pairing every phone; the README and upgrade guide
  document this transport boundary.

### Fixed

- Upload multi-file batches with one relay-wide chunk sequence, reject chunks
  after the final declared file without crashing, and parse OpenCode's real
  `sqlite3 -json` text representation.
- Keep valid phone credentials when authentication fails because of a transient
  relay store or rate-limit error, and prevent unauthenticated guesses from
  burning the full-entropy bootstrap invitation.
- Keep every readable attachment reference when one persisted record is
  unusable, instead of quarantining the whole index and dropping the rest.

## [0.19.1] - 2026-08-29

### Fixed

- Conversation now shows only user prompts and the latest agent answer from each
  exchange. Intermediate agent messages and tool activity remain available in
  Full history, so the two tabs no longer render effectively the same transcript.

## [0.19.0] - 2026-08-29

### Added

- Transcript, session-title, and native skill discovery now resolve through
  profile-aware agent roots. Relay-side path lists cover Claude Code, Qoder,
  Codex, Pi, and Oh My Pi, while named Pi and Oh My Pi profiles under their
  default configuration roots are discovered automatically.
- Slash-command palettes follow the current native skill and extension sources
  for Pi, Oh My Pi, and standalone Kimi Code, including project scope, trust,
  configured directories, plugin overrides, and contained manifest paths.

### Fixed

- Conversation titles and history now resolve through the same contained
  transcript, so copied session IDs, stale Codex index rows, and project
  symlinks can no longer pair a title with a missing or different conversation.
- Explicit per-profile command opt-outs are preserved instead of falling
  through to native skill discovery.
- Oh My Pi tool-approval dialogs are classified as live approvals.
- Slash-command names and descriptions use a stacked mobile layout, so long
  skill names cannot overlap or squeeze their descriptions.

## [0.18.4] - 2026-08-28

### Added

- Catppuccin Latte is available as a light app theme with a matching light
  terminal pane. (#26)

### Fixed

- Installing a setup link to an iPhone Home Screen now carries its relay or
  gateway address and key into the isolated standalone app, so the installed
  app connects without entering the setup details again.
- Terminal and conversation-history views now fill the complete iPhone screen
  in standalone mode instead of leaving a blank strip beneath the terminal
  controls. (#25)

## [0.18.3] - 2026-08-25

### Fixed

- Pane-size lease renewals no longer run `stty` when the TTY already has the
  requested rows and columns. The phone renews its lease every ten seconds;
  reasserting an unchanged size still reached the TTY resize syscall, which
  could make an agent repaint and the streamed terminal reflow at that exact
  cadence even though its geometry had not changed. Renewals now extend only
  the lease TTL; real phone, desktop, and multi-client size changes still
  resize the pane.
- A failed app cutover no longer traps the phone in a rapid reload loop. The
  successful deployment announcement persists across page loads, but the old
  client kept its reload guard only in memory; if the old bundle survived the
  first navigation, every new instance connected, saw 0.18.2 already deployed,
  and immediately navigated again. Automatic reload attempts are now recorded
  per target in session storage and cleared only after that version actually
  loads. Cloudflare Pages' `/index.html` → `/` redirect is also normalized
  without leaving the cache-bust marker in the installed app URL.

## [0.18.2] - 2026-08-25

### Fixed

- Setup links preserve their complete target across wrapped terminal output and reject malformed values before QR or terminal rendering.

## [0.18.1] - 2026-08-24

### Fixed

- Phone-app deployment no longer fails on macOS with an error that blames the
  release bundle. The relay starts its deployment worker with `launchctl
  submit`, which runs it from the filesystem root, and Wrangler resolves its
  working files relative to whatever directory it is started in — so every
  deployment died creating `/.wrangler/cache`, then `/.wrangler/tmp`, on the
  read-only system volume. Wrangler reports those as missing directories, and
  the shortened diagnostic dropped the line naming them, so the update looked
  as though the staged release had disappeared even though the relay had
  already verified that bundle byte for byte. Deployment now runs from a
  directory the relay owns, which covers every path Wrangler derives from its
  working directory. This is separate from the asset cache skipped in 0.18.0:
  that option covers the Pages upload cache only.
- A failed phone-app deployment no longer leaves its job file behind. Only
  successful deployments removed theirs, so a relay retrying a deployment it
  could not complete accumulated one file per attempt — thousands on a relay
  left retrying. Nothing ever re-reads a job file, so the worker now discards
  it whichever way the deployment ends.

## [0.18.0] - 2026-08-24

### Fixed

- The relay no longer re-broadcasts a full `agents` snapshot on every
  reconcile poll while nothing has changed. An idle machine used to push a
  fresh copy of the whole inventory to every phone at the poll cadence —
  in a different random order each time, because the snapshot iterated a Go
  map — so idle phones re-processed an "update" every 15 seconds. Snapshots
  are now emitted in a stable pane order and a broadcast is skipped when
  nothing a client renders differs from the previous one; explicit
  `refresh_agents` requests are still answered immediately.
- Workspace broadcasts follow the same discipline: the topology snapshot is
  read under the ordering lock so the reconcile poll can never publish an
  older workspace list over a newer one from the event stream, and a
  byte-identical repeat is suppressed.
- A workspace or worktree command queued behind a running one no longer
  stalls the relay's whole inbound pipeline. Its ingress admission used to
  wait for the running Herdr command to finish — up to its 60-second
  deadline — during which prompts and approvals from every phone sat
  undispatched. (#14)
- A `#launch=` deep link now hands the form to its requested computer even
  when another relay connects first; previously the faster sibling kept the
  selection and the link's workspace and directory were silently dropped.
  A relay picked by hand is left alone. (#14)
- Opening another pane's conversation history via a direct link remounts the
  view, so the reply draft, transcript, and scroll pin can no longer carry
  over from the previously shown agent. (#13)
- The Worktrees dialog ignores a slow listing that resolves after the dialog
  moved on to another workspace; its Open buttons could otherwise submit one
  repository's paths under another repository's workspace. (#14)
- Creating a workspace or worktree whose confirmation was lost in transit no
  longer invites a blind retry that could apply the mutation twice: the
  dialog steers to the current list first, matching how prompts already
  handle an ambiguous outcome. (#13, #14)

## [0.17.11] - 2026-08-24

### Changed

- Tab names on home-screen workspace cards sit directly above their agent
  cards instead of floating in a tall header reserved for the removed reorder
  buttons.
- The header workspace icons are drawn taller, matching the height of the
  neighboring symbols instead of looking vertically compressed.

## [0.17.10] - 2026-08-24

### Changed

- The home screen defaults to the **Mixed** workspace layout: one card per
  workspace with a dot for its most notable session. **By State** remains
  available under Settings → Home Workspaces, and a previously saved choice is
  kept either way. (#14)

## [0.17.9] - 2026-08-24

### Changed

- Linked worktrees now render as a tree with connector rails under their
  repository workspace on the home screen and the Workspaces page, matching
  Herdr's own parent/child presentation. Rows no longer repeat what their
  context already says: the "Linked worktree" label is gone from nested cards,
  "Repository · name" appears only when the repository differs from the card
  title, and a checkout path shows only when it differs from the worktree's
  label. An orphaned worktree whose repository workspace is closed says
  "Worktree of name" instead. (#14)
- The **Worktrees** dialog is offered on repository workspaces only. Git
  worktrees are flat, so Herdr cannot create a worktree from inside a linked
  worktree; the button no longer appears on those cards. (#14)

## [0.17.8] - 2026-08-23

### Fixed

- Workspace and worktree commands no longer stall the relay's inbound command
  lane while Herdr executes them; a slow worktree creation used to block every
  client's prompts and reads until it finished. (#14)
- Realtime topology events survive older compatible Herdr versions again: the
  event subscription no longer requests `workspace.reordered` when the
  connected Herdr predates `workspace.move_block`, which previously failed the
  whole subscription and silently degraded updates to polling. (#14)
- Uncertain outcomes are reported honestly end to end: a workspace or tab move
  whose request was written but never answered, and a worktree mutation whose
  result envelope cannot be read, now surface as "may have applied" instead of
  inviting a retry; the app treats a disconnect or confirmation timeout after a
  sent prompt the same way, so a restored draft can no longer double-send.
  (#13, #14)
- The Conversation History draft persists per agent across view switches and
  clears with the sent prompt, matching the terminal composer. (#13)
- Workspace manager robustness: a directory listing that resolves after
  switching computers can no longer leak the previous computer's path into
  Create Workspace; rename state resets when the selected computer changes; an
  optimistic drag order is dropped once the authoritative workspace set
  changes; a worktree dialog dismissed mid-request stays closed; Remove
  Worktree is disabled without worktree support and capability errors name the
  actual missing feature; the Workspaces button no longer stacks duplicate
  history entries; empty linked worktrees whose repository workspace is closed
  stay visible; and workspace tab and pane counts follow desktop tab changes
  immediately instead of waiting for the next poll. (#14)

## [0.17.7] - 2026-08-23

### Changed

- Match native Herdr workspace management more closely: **Create Workspace**
  and **Worktrees** now open focused dialogs instead of expanding the page;
  workspace ordering uses the same hold-and-drag interaction as home-page tab
  ordering, with Alt+arrow keys on the reorder handle; and linked worktrees are
  nested below their repository workspace instead of appearing as unrelated
  top-level cards. Reordering a repository moves its linked-worktree block
  atomically when the connected Herdr exposes `workspace.move_block`; older
  compatible Herdr versions can still move standalone workspaces and are asked
  to update before moving a linked group. A new workspace keeps Herdr's initial
  tab, and **Start Agent** adds the agent as the following tab. (#14)

## [0.17.6] - 2026-08-23

### Added

- Reply from searchable Conversation History with an ordinary multiline prompt
  or image attachment, and switch back to the same agent's terminal from the
  history header. The composer locks for approvals, structured questions, and
  other terminal-only interactions; uncertain dispatches stay cleared so a
  retry cannot duplicate a prompt that may already have arrived. Attachment
  status is cleared with the sent draft instead of leaking into the next reply.
  (#13)
- Manage Herdr workspaces and Git worktrees from the phone without exposing
  ordinary shell panes as agent terminals or stealing desktop focus. The home
  screen now keeps authoritative workspace labels, ordering, worktree
  provenance, and shell-only or empty workspaces instead of reconstructing
  workspace cards solely from active agents. The new Workspaces view can create,
  rename, reorder, and close workspaces; start an agent in a selected workspace;
  and list, create, open, close, or remove Herdr-managed worktrees. Worktree
  removal keeps the branch, refuses dirty checkouts by default, and offers force
  removal only through a second destructive confirmation. Every mutation is
  protocol-gated and recorded in the private remote-write audit log. (#14)

## [0.17.5] - 2026-08-22

### Fixed

- Conversation History opens on the newest turn again instead of the first turn
  of the session. The view did try to pin to the end on load, but the scroll ran
  while the list was still behind the loading placeholder — there was no
  scroller to move yet — and a single flush could not see the final height of
  rendered markdown anyway: wrapped prose, tables and code blocks settle a
  layout pass later, which is why transcripts heavy on them were the worst
  (measured 12,343 px short of the end on a 60-turn transcript in Safari, 12,210
  px in Chromium). A resize observer now owns the pin: it watches the turns and
  the viewport around them, so mount, late layout, new turns, rotation and the
  on-screen keyboard all re-apply it. Scrolling up to read releases the pin and
  later turns no longer yank the view; returning to the end restores it.
  Unrelated to the terminal transcript's `content-visibility` defect fixed in
  0.17.2 — this component never used that property. (#12)

## [0.17.4] - 2026-08-21

### Fixed

- Phone-app deployment now uses Wrangler 4.125.0 and skips its differential
  Pages asset cache. Wrangler 4.114.0 could fail with only `exit status 1`
  when an older deployment's cache was stale, leaving the relay updated but
  the separately hosted phone app on the old bundle. Deployment errors now
  strip terminal color codes and preserve the tail containing the actual
  Cloudflare cause instead of truncating it behind the command prefix.

## [0.17.3] - 2026-08-21

### Changed

- Streaming resumes immediately when you come back to the app. The app now
  sends a small proof-of-life ping to every connected relay every two minutes,
  including while it is in the background, so the gateway's five-minute idle
  reaper no longer takes a live connection from a phone that is merely hidden:
  coming back finds the connection already up instead of paying a full re-dial
  (TLS, WebSocket, relay hello, encrypted handshake). Where the platform
  suspends the page instead — iOS backgrounds a tab within seconds — the
  connection cannot survive, and the app now recognises that from the silence
  and reconnects on the spot rather than spending two seconds probing a dead
  path first. A connection that answered recently is still kept and probed
  exactly as before, so switching apps never churns a healthy session. A ping
  that goes unanswered while the app is hidden closes the connection without
  redialing in the background, and after an hour hidden the pings stop
  altogether so a phone in a pocket is not kept awake; both cases reconnect
  the moment the app is opened. Terminal size leases are unaffected.
- Device verification no longer costs a reconnect. Hiding the app used to drop
  every relay connection, so verification users paid a full re-dial after each
  glance away and could never benefit from the warm connection above. Locking
  now gates the interface only: the encrypted session stays open, and a
  successful verification picks it up instead of dialing again. This gives up
  nothing — the relay key lives in the browser's local storage and the unlock
  reconnected with it either way, so dropping the connection denied an attacker
  nothing it does not already have. The unlock screen now covers the page
  instead of dimming it: the session behind it is live, so a see-through scrim
  would have left agent names and status changes readable — and stale ones
  readable already. The open terminal also stops streaming and stops holding
  the computer's pane at the phone's width until verification succeeds.

## [0.17.2] - 2026-08-21

### Added

- **Lease Terminal Height** (Settings → Terminal, off by default). Resize
  Session can now lease the phone's measured height alongside its width when
  the relay advertises `pane_size_lease_rows`, so full-screen agents redraw at
  the phone's row count instead of stranding their response above dozens of
  blank desktop-height rows. It ships off by default because changing the
  shared pane's height can strand a stale copy of an inline agent's status bar
  in the computer's scrollback: the terminal reflows its primary buffer before
  the agent can repaint, and scrollback cannot be erased afterwards. Turn it on
  if you mostly drive full-screen TUIs from the phone. While the height is
  leased, the on-screen keyboard never shrinks it. Width leasing, and relays
  without row support, are unchanged. (#11)

### Fixed

- Terminal lines no longer wrap short of the leased width on Safari. Width
  caps were emitted in `ch` units while columns were measured from a pixel
  probe, and Safari resolves `ch` to the 0.5em spec fallback when the bundled
  symbols font — which has no digit glyphs — is the first available font, so
  every cap came out ~19% narrow: text wrapped early, Compact grew a right
  gap, and virtual row heights were mis-estimated. Every cap, including the
  text runs and horizontal rules inside TUI boxes and status bars, now
  multiplies the same probed px cell. (#11)
- Opening a session on Safari now shows the transcript's end immediately and
  scrolling no longer flickers: `content-visibility: auto` made Safari size
  offscreen mounted rows at one line regardless of wrapping (the rows are
  already virtualized by the app, so the property only corrupted
  scrollHeight), and a browser clamp after row-height corrections was misread
  as the user scrolling toward history, permanently dropping the
  stick-to-bottom pin. (#11)
- Switching away from the app on desktop Safari no longer resizes the shared
  pane. Safari reports an occluded window as hidden, so the deliberate
  stop-renewing-while-hidden policy — designed for a sleeping phone — lapsed
  the pane-size lease on every app switch, and each restore/re-lease SIGWINCH
  pair could strand a stale status bar. A hidden page now keeps renewing for
  five minutes, and the lease TTL rises from 30 to 120 seconds because Safari
  degrades a hidden tab's timers to a measured 60–65 second cadence within two
  minutes — renewals kept arriving, but the old TTL expired between them. A
  frozen or vanished client gives the pane back within about two minutes; a
  disconnecting one is still released immediately.
- Streaming resumes seconds after the phone wakes instead of dozens of seconds
  in gateway mode. A reconnect dial started before the radio was back got
  blackholed, and the wake/online revalidation skipped anything already
  "connecting" — so the phone sat out the full handshake timeout plus
  reconnect backoff. Revalidation now replaces a connect attempt older than
  five seconds, so the first event after the network returns redials at once.
- The row lease no longer shrinks while the on-screen keyboard is open:
  typing toggled two height resizes per keyboard cycle, and each full-height
  redraw could strand a stale copy of an agent's status bar in the scrollback.

### Changed

- Frontend development and CI run on Bun 1.4 instead of Node.js and npm:
  Playwright, Vitest, ESLint, svelte-check, and the build scripts all run
  under Bun, with `bun.lock` replacing `package-lock.json`. CI installs the
  browsers natively instead of pulling Playwright's container image; the
  container path remains for Fedora. Publishing the hosted web app still uses
  `npx wrangler` and Node. This changes no shipped bytes — the built bundle is
  byte-identical, brotli included.

## [0.17.1] - 2026-08-20

### Fixed

- Terminal Find now opens from the compact header, keeps Copy as a compact
  two-sheet action, and uses larger SVG controls for previous, next, and close.
  The empty bar no longer spends space on the unhelpful “Type to find” label;
  match counts appear once a query is entered.

## [0.17.0] - 2026-08-20

### Added

- Hybrid transport: set `HERDR_GATEWAY_URL` and the relay registers with a
  blind WSS gateway instead of a Cloudflare tunnel, so Quick Start no longer
  installs, launches, or requires `cloudflared` and needs no Cloudflare
  account. The gateway holds no secrets — the relay registers under an
  HKDF-derived id, the relay itself verifies the phone's challenge response,
  and the gateway only copies already-encrypted frames. It is a single static
  binary you can self-host (`make gateway`,
  [docs/gateway-self-hosting.md](docs/gateway-self-hosting.md)).
- Direct WebRTC upgrade: after connecting, phone and computer negotiate a
  reliable ordered DataChannel inside the encrypted channel and move traffic
  off the gateway, falling back to it automatically when the direct path is
  unavailable or breaks. `HERDR_WEBRTC_UDP_PORT`,
  `HERDR_REACHABILITY_PORT_MAPPING`, and `HERDR_TRANSPORT_FORCE_RELAY` tune
  and, for testing, disable it. This is the first path that opens a UDP socket
  on the computer; ICE credentials travel only inside the encrypted channel and
  DTLS certificates are pinned by SDP fingerprint. See the README security
  section.
- `GET /healthz` reports gateway registration state, and releases declare both
  `herdr-e2ee-v1` and `herdr-hybrid-v1` so existing phones keep working across
  the upgrade in either order. Cloudflare tunnels remain fully supported.
- Gateway deployment from the setup menu: **Deploy or Upgrade Your Own WebRTC
  Gateway → Deploy one on my own server over SSH** asks for the public hostname
  and the server's SSH address, then writes a compose bundle, copies it over one
  authenticated SSH connection, optionally installs Docker, builds and starts the
  gateway there, and records the `wss://` URL only after the public `/healthz`
  answers. The bundle carries the gateway source it builds, so the server needs
  nothing but Docker — no Go toolchain, no registry, and nothing fetched from
  GitHub — and the relay key never leaves the computer.
- Gateway address discovery on UDP 3478 (`HERDR_GATEWAY_STUN_ADDR`, empty
  disables it): the gateway reflects the address it already sees a peer coming
  from, so the phone and the relay both gather reflexive ICE candidates and the
  direct WebRTC path now forms off the LAN without router configuration — a
  phone on a cellular network reaches a home computer directly instead of
  falling back to the relayed path. No third-party service is involved, only the
  port is advertised (each peer combines it with the gateway host it already
  dialed), and self-hosted gateways need inbound UDP 3478 open; UPnP/NAT-PMP
  port mapping still helps but is no longer required.
- A community gateway is now published and offered as the second connection
  choice, after the Cloudflare tunnel: free, shared, best-effort, with no
  account, no domain, and nothing to configure. `HERDR_COMMUNITY_GATEWAY_URL`
  overrides it, and an explicitly empty value means a build runs none.
- Whole-gateway ceilings for shared instances: `HERDR_GATEWAY_MAX_RELAYS`
  (default 1024) and `HERDR_GATEWAY_MAX_CLIENTS` (default 512) refuse new
  registrations and connections with `at_capacity`, bounding memory that the
  per-relay and per-IP limits could not. Address discovery also gains a global
  ceiling. There is deliberately no per-IP concurrency cap, because carrier NAT
  shares one address across thousands of unrelated phones.
- Per-session ICE candidate types and the nominated pair are reported in the
  relay's `/healthz` as `webrtc_sessions`, which answers whether a session is
  direct and over which candidate type. Types only: no address ever appears.
- Direct-path telemetry in the relay's `/healthz`: `sessions_direct_total` and
  `sessions_relayed_total` count how often the direct path actually formed
  since the relay started. Local only, counts only, nothing leaves the machine.
- Ordered gateway lists: `HERDR_GATEWAY_URL` accepts several comma-separated
  gateways, the QR carries the whole list, and both relay and phone move to the
  next one when a gateway is unreachable. Pairing links produced now always
  carry the list, so adding a second gateway later needs no re-scan.
- Phone Settings names the path each relay is on: the gateway carrying it, the
  direct peer-to-peer session and the gateway that signalled it, or the relay
  URL. A configured candidate list no longer hides which entry answered.
- Documentation restructured: the README is now a short overview that gets a new
  user to a paired phone, with the detail split into `docs/mobile-app.md`,
  `docs/transports.md`, `docs/cloudflare-tunnel.md`, `docs/updates.md`,
  `docs/security.md`, and `docs/development.md`.
- A terminal asking for a hidden value — `sudo`, an SSH passphrase, `gpg` — is
  named on the phone and answered through a masked field that is typed straight
  into the pane as keystrokes. The value is never written to this phone's draft
  storage, never inserted as bracketed-paste text, and never kept in the
  activity journal or the write audit.
- The terminal key pad gained an `F keys` row covering F1–F12, and labels the
  modifiers by symbol — `⇧`, `^`, `⇥` — so the whole pad fits one row.
- Conversation history renders Markdown tables as tables, scrolling sideways on
  a narrow phone instead of collapsing into one paragraph.

### Changed

- Gateway setup links carry only the complete ordered `gateways` list, and phone
  Settings shows every candidate that can reach each relay.
- Both self-hosted gateway paths end with an editable subscription list; the
  default keeps the operator gateway first and community gateways as cold
  fallbacks.
- Phone Settings and the setup menu show the active gateway version, the latest
  version available from the verified plugin release, and the computer-side
  install or redeploy path for an outdated self-hosted gateway.
- Faster resume: returning to the app clears stale reconnect backoff and probes
  the existing application path for 2 seconds before replacing it. A healthy
  direct session now resumes without gateway traffic; only a stale session
  opens a fresh gateway-assisted connection.
- A visible phone now probes the application connection when Chromium reports a
  Wi-Fi/cellular network change. A healthy path remains open; a half-open path
  gets 2 s to answer before reconnecting.
- With multiple `HERDR_GATEWAY_URL` entries, the relay now probes all gateway
  health endpoints concurrently at startup, then registers with the first
  healthy entry in configured order: a list you configure is a priority list,
  not a preference, so a gateway you own is not displaced by a faster one
  further down. After a failure it excludes that entry and takes the next
  healthy one. `HERDR_GATEWAY_SELECTION=latency` asks for the lowest-latency
  healthy entry instead, with configured order breaking ties within 20 ms; the
  setup chooser writes it for the community list, whose gateways are
  interchangeable, and `ordered` is the default everywhere else. The selected
  gateway is advertised first and saved by connected phones without
  interrupting their current session. The setup chooser accepts the managed
  list, validates every entry, and saves it when at least one gateway is
  healthy.
- Self-hosted gateway builds publish their release, revision, and wire protocol
  through `/healthz` and the gateway hello. The setup menu compares a remembered
  deployment with the installed plugin and names action 3 when it needs an
  upgrade; rerunning that action reuses the host, SSH address, and remote
  directory, then rebuilds and recreates the gateway and proxy on the current
  Compose network.
- A relay reached over its existing Cloudflare URL now advertises its gateway,
  and the app records it and prefers the hybrid path on the next connection —
  no QR re-scan. The original URL is kept and is used automatically if the
  gateway turns out to be unreachable from that phone.
- Gateway-relayed terminal watches now honor the configured 100, 250, 500, or
  1,000 ms refresh rate while still capping scrollback at 1,000 lines.
  Acknowledged deltas keep unchanged frames off the metered path.
- A gateway no longer displaces a relay registration that is still alive: the
  incumbent link is pinged first and keeps its id if it answers, so anyone who
  learns a relay id cannot evict the real computer in a loop. A crashed or
  disconnected relay still reclaims its id immediately.
- A phone told the shared gateway is full now says so and offers to retry or
  switch connection method, instead of reporting a generic failure.
- Address discovery re-probes a learned NAT mapping every 10 s instead of every
  30 minutes, so a mapping that the router drops while the session is idle is
  noticed and republished rather than advertised dead until the next self-test.
  Newly discovered mappings are also trickled into sessions already negotiating,
  including port-preserving NATs, rather than waiting for an attempt to time out
  and retry.
- The gateway selection rule is administered from the setup menu instead of
  only `HERDR_GATEWAY_SELECTION`. Setup prints each candidate's measured round
  trip, asks how to read a multi-entry list — defaulting to first-listed for a
  list built around your own gateway and closest for the community pool — and
  the menu status line names the rule that picked the active gateway. Revisiting
  the own-gateway action keeps the saved list, so changing only the rule no
  longer means retyping addresses.
- Relay Git revisions display as short hashes on the phone, which fit a narrow
  row instead of being truncated mid-hash; the full revision stays in the
  row's tooltip.

### Fixed

- A prompt draft too large to persist no longer resurrects an older, shorter one
  after a pane switch: the superseded stored copy is deleted, and the live text
  is kept in memory so it survives switching panes, though not closing the app.
- The terminal renders on browsers without `Intl.Segmenter` instead of leaving
  the whole app blank; grapheme measurement falls back to code points.
- A pane read asked for as plain text now stays on the visible grid. Herdr
  reaches rows above the viewport by driving the agent's own scroll interface,
  which visibly scrolls the desktop pane and costs seconds per read, so text
  reads no longer request recent scrollback.
- Jump to agent shows every agent again. Once the result list reached its
  height limit each workspace group was squeezed instead of the list scrolling,
  so agent rows were cut in half and there was no way to scroll to them.
- A divider drawn from `─` alone is one continuous line again. Wider than the
  phone, it used to fall through to ordinary text and wrap, leaving a full-width
  stroke with a short offcut hanging underneath; the same happened to the two
  halves a pane produces when it reflows a rule it cannot fit.
- Clearing or stopping an agent asks on its own: the confirmation replaces the
  menu with the question, one confirm button, and Cancel, instead of leaving
  Rename and the other destructive action a tap away. Cancel returns to the menu.
- The Tab and Shift keys are drawn rather than typed. Their characters resolve
  to a different font on each platform, which left them sitting visibly off the
  line the lettered keys share — low on Android, high on the desktop.
- Leaving a terminal and returning to it no longer stalls the stream for a
  second or two. The relay restored the pane's own width the moment the terminal
  closed and narrowed it again on the way back, and the agent re-rendered on both
  resizes. A released width now lapses after ten seconds instead, so a return
  within that window reuses the width the pane already has.
- A sleeping phone gives the desktop its terminal width back. The app renewed
  its Resize Session lease every ten seconds even while hidden — an open
  DataChannel keeps the page running in the background — so the pane stayed at
  phone width all night. A hidden app now stops renewing, the lease lapses, and
  the relay restores the desktop width within half a minute; refocusing leases
  the phone width again at once.
- Returning to an open terminal after the connection died no longer takes
  dozens of seconds to stream again. The refocus read and watch were sent while
  the transport was still down and lost silently, leaving the terminal to the
  fifteen-second resync interval. A reconnect now re-reads every watched pane
  itself, so the stream resumes within a round trip of the relay coming back.
- A phone no longer stays disconnected until a manual reload after its relay
  restarts. The gateway answers `unknown_relay` while a relay's registration
  lapses during an update, and the app treated that as a permanently fatal
  configuration and stopped reconnecting. That code now keeps the normal
  reconnect cadence, and every other fatal failure retries once a minute
  instead of never.
- The update status no longer flickers to "checking" once a second while the
  app waits for a deployed bundle to reach its origin. The wait polls
  silently, and a relay's stale record of an already-loaded deployment can
  start it at most once per app session instead of on every store update.
- Stable tunnel teardown can recover its identity again after older no-op
  teardowns cleared the state: the wizard records the tunnel UUID in its
  `cloudflared` config, so recovery now resolves that id to its Cloudflare name
  before the Herdr namespace guard judges it. It still refuses a foreign tunnel,
  and an unresolvable id now says how to authorize the lookup.
- An empty `HERDR_GATEWAY_STUN_ADDR` in a generated gateway bundle really
  disables address discovery; compose folded the empty value back into `:3478`.
- Relay update checks ignore prereleases even when GitHub's API is rate-limited:
  the fallback now resolves the latest stable tag through the `releases/latest`
  redirect instead of the release feed, which cannot mark one.
- Stable Tunnel setup no longer silently adopts a surviving custom
  `cloudflared` config after teardown. Reuse now requires explicit confirmation
  and reports the retained tunnel, hostname, and public DNS status. Stable
  teardown treats the validated Herdr state as the resource identity,
  not the historical `created_by_wizard` flags: one explicit confirmation
  removes the recorded tunnel, config, credentials, service, and local config
  pointer so the next install creates a clean relay.
  If an older no-op teardown already discarded that state, teardown reconstructs
  it from the retained Herdr config only after its namespace, loopback origin,
  hostname, and credential UUID validate.
- Stable Tunnel now preloads the domain authorized by the current
  `cloudflared` login and offers a new Cloudflare sign-in to select another
  account zone. It refuses an out-of-zone hostname before tunnel creation and
  verifies the exact CNAME named by `cloudflared`, since the CLI can exit zero
  after appending its old zone. Existing failed attempts identify the stray DNS
  record, resume after it is deleted, and reuse the tunnel under the correctly
  authorized domain.
- Stable Tunnel setup keeps multi-computer pairing on one installed app. A new
  computer probes `https://herdr.<authorized-zone>` for an existing Herdr app
  before falling back to its relay hostname, while the relay WebSocket remains
  inside the setup fragment. A configured deployment origin is authoritative:
  the setup menu reloads it after configuration and a connected relay-hosted
  app can no longer overwrite it in the background. The QR menu is now named
  **Choose Phone App and Show QR**, distinguishing origin selection from
  assigning a computer as the app deployment owner.
  When a current origin exists, submenu option 1 now explicitly keeps it;
  switching to the relay or another app requires options 2 or 3.
- The setup menu now exposes Temporary Cloudflare, Stable Cloudflare,
  Community WebRTC, and Own WebRTC as complete top-level actions instead of a
  connection submenu followed by Quick Start. Gateway choices immediately
  start or restart the relay and print its QR. Quick Start detects an installed
  background service and restarts it instead of failing on its occupied port,
  and menu actions enter the current plugin directory so an in-place plugin
  update cannot leave them in a deleted working directory. Switching from a
  gateway to Cloudflare also clears the menu's inherited gateway variables
  before generating the QR, preventing a Cloudflare relay from being paired
  through a gateway where it is no longer registered.
- A relay now probes the active gateway's public `/healthz` route every 15
  seconds while its registration is connected. Two consecutive failures rotate
  to the next candidate, covering the split failure where an established relay
  WebSocket survives but Caddy cannot route new phone connections. A phone also
  abandons a silent gateway handshake after 10 seconds so it can try the next
  advertised candidate.
- Rapid terminal updates no longer lose the pinned-to-latest scroll state while
  virtualized rows are being replaced, so an active stream stays at its newest
  message unless the user deliberately scrolls into history.

## [0.16.4] - 2026-08-18

### Fixed

- Creating an agent from the phone no longer fails on computers with a slow
  interactive shell. Herdr refuses `agent.start` with `agent_pane_busy` while
  the freshly created pane is still running shell startup, and it answers
  before its own `--timeout` window opens, so the relay now retries the
  refusal with a growing backoff until the request's budget runs out and hands
  Herdr the remaining budget instead of a fixed timeout.
- A failed agent start keeps the workspace Herdr created. The empty pane is
  reported with the failure and published to the phone, so a retry starts into
  it instead of the user losing the workspace and receiving only an error.
- `agent_pane_busy` is reported as a safe retry. It proves Herdr refused the
  command before anything ran, so the phone no longer advises reviewing an
  agent that was never created.

## [0.16.3] - 2026-08-17

### Fixed

- Opening an unchanged terminal no longer loops between a metadata-only pane
  update and a full resynchronization, which retransmitted the complete
  terminal history continuously and made idle data use scale with scrollback.

## [0.16.2] - 2026-08-16

### Changed

- Activity completion entries now capture and backfill the latest full
  conversation response for retained sessions, while generic working
  transitions remain available to the 24-hour summary but stay out of the
  activity list.

## [0.16.1] - 2026-08-16

### Fixed

- Reopening a previously viewed pane no longer leaves **Resize Session** stuck
  on “Resizing terminal…” when the terminal content stops changing before the
  resize settle window closes.
- Waking a sleeping phone or reopening a pane now keeps the cached terminal
  painted while the relay checks for a newer frame, then preserves the user's
  scroll anchor while a changed pane is redrawn.
- The terminal now reaches and snaps to its exact bottom without rubber-band
  overscroll, removing the persistent gap and flicker below the final row.
- Idle input prompts for Claude, Codex, OMP, Pi, OpenCode, Qoder, and Kimi are
  recognized after provider rate-limit failures, so the terminal returns to
  the chat composer instead of remaining in **Needs inspection** with text
  input disabled.

## [0.16.0] - 2026-08-16

### Changed

- Terminal history now renders Herdr's own pane window exactly as served.
  Herdr reflows its entire window (up to the newest 1,000 rows) to the current
  pty width on every read, so while a phone holds the Resize Session lease the
  whole visible history is already phone-shaped — no client-side stitching,
  no text matching across reads, and no rows spliced or silently dropped. The
  merge machinery that reconstructed history on the phone is deleted.
- Terminal History options are now 100, 500, or 1,000 lines (default 1,000),
  matching the most Herdr serves per pane read. The 5,000 and 10,000 options
  preserved rows client-side across width changes, which cannot be done
  faithfully: Herdr re-wraps its scrollback whenever the width changes, so
  retained rows from an earlier width never align with later reads. Saved
  larger preferences fall back to 1,000.

### Fixed

- Collapse desktop-width table borders (`┌──┬──┐`, `├──┼──┤`) to thin rules
  when history renders narrower than the width that produced them, instead of
  wrapping them into stacked ruler fragments. Cell text still re-wraps; a row
  of empty cells stays content.

## [0.15.11] - 2026-08-15

### Added

- Separate **Done** home-screen section for workspaces with finished sessions,
  between the input queue and Working.
- **Home Workspaces** setting: **By State** (default) keeps Done, Working, and
  Idle workspace sections; **Mixed** shows each workspace once with a dot for
  its most notable session — done, then working, then idle — and no section
  heading, since the per-card dots already carry that information. Agents
  needing input stay on top in both layouts.

### Fixed

- Retry a browser journey once on GitHub's CI runners if WebKit crashes
  mid-suite, so a transient runner-level crash unrelated to any test's
  assertions no longer blocks a release. Local runs are unaffected and stay
  at zero retries.

## [0.15.8] - 2026-08-15

### Fixed

- Make the deployed-app reload journey wait for the reloaded document instead
  of a URL that already matches before the navigation commits, so WebKit
  release validation no longer fails intermittently.

## [0.15.7] - 2026-08-15

### Fixed

- Stop losing terminal rows in **Resize Session** when output streams faster
  than the refresh interval: resized reads now return the recent scrollback
  window instead of only the live screen, and rows are committed to history
  once they scroll out of the viewport.
- Keep the history above the live viewport intact when opening a resized
  terminal, instead of cutting a screenful of pre-resize lines that the
  phone-width screen does not cover.
- Keep agent status bars, input boxes, and duplicated redraws out of resized
  terminal history: display reads now return physical rows, the pre-resize
  screen is cut from the baseline by exact row count, and the redrawn
  transcript block an agent pushes into scrollback on a width change is
  skipped instead of committed.
- Close the timing hole that let a late resize re-render reach history: the
  relay now marks pane frames read within three seconds of an actual leased
  width change, and the app skips committing rows from marked frames instead
  of relying on a one-shot skip that the agent's redraw could outlive.
- Document that Herdr serves at most about 1,000 rows per pane read: the
  5,000 and 10,000 Terminal History limits preserve rows beyond that while
  the terminal stays open and output streams, not when a pane is opened.
- Honour scrolling up while output is streaming: content growth no longer
  re-pins the terminal to the bottom, only a viewport or controls height
  change does. Reaching the bottom re-engages the pinned mode.
- Keep the reading position fixed while new output arrives: when the loaded
  window drops its oldest rows, the scroll anchor follows the same row instead
  of its stale index.

## [0.15.6] - 2026-08-14

### Fixed

- Preserve the requested terminal history through **Resize Session** while
  replacing only the stale desktop viewport with the clean phone-width screen.

## [0.15.5] - 2026-08-14

### Fixed

- Show the clean current pane after resizing a loaded agent instead of mixing
  terminal redraws captured at incompatible widths.

## [0.15.4] - 2026-08-14

### Fixed

- Restore iOS push notifications by using a routable HTTPS VAPID contact
  subject accepted by Apple's push service.

## [0.15.3] - 2026-08-13

### Changed

- Keep working agents visible in a workspace-grouped home-screen section and
  rename the remaining home-screen group to **Idle**.
- Reorder Herdr tabs from the phone by pressing and holding an agent card,
  then dragging: tabs slide around the lifted card as it follows the finger,
  and the new arrangement stays put while Herdr confirms. A plain tap still
  opens the agent, and Alt+arrow keys offer the same control. Desktop tab
  moves mirror back to the mobile order, which follows Herdr's visual
  positions instead of stable tab numbers.
- Make home-screen text unselectable so a long press starts a tab drag
  instead of the platform text-selection and search sheets.

## [0.15.2] - 2026-08-13

### Fixed

- Preserve Codex free-text answers by opening its notes editor before typing and
  pacing terminal input so **Enter** cannot overtake the pasted text.
- Detect Codex follow-up questions immediately, including partially drawn
  question frames and the current separate `esc to interrupt` footer.
- Switch an active chat to structured question controls as soon as a question
  frame arrives, and restore the terminal position when the question clears.
- Refresh structured question controls even when the terminal bytes have stopped
  changing, so an open plan no longer requires leaving and reopening the agent.

## [0.15.1] - 2026-08-13

### Fixed

- Keep terminal output pinned to its latest row when the mobile viewport or
  terminal controls change height, including when a scroll event arrives before
  resize observation.
- Submit free-text input and **Enter** as one ordered action in unclassified
  blocked panes.
- Render OMP and Pi **Ask** dialogs, including final answer reviews, with the
  same structured mobile controls as other supported agents; keep final
  submissions safe across relay state updates.
- Keep structured question controls mounted while an answer advances to the next
  question, including across terminal redraws and pane-refresh acknowledgements.
- Classify the OMP plan-review action menu as a structured approval so the
  phone offers its actions as buttons instead of the raw terminal.
- Parse OMP **Ask** questions whose frame is partially scrolled on narrow
  panes: a hidden custom-answer row no longer forces the raw terminal, wrapped
  question tabs still yield the right progress, and the inner scrollbar column
  no longer leaks into option labels.
- Keep the confirmed option selected when revisiting a Claude question whose
  free-text row still holds an earlier typed note; the stale note no longer
  re-selects **Other** or blocks resubmission.
- Load the existing OMP custom-answer note when revisiting a question, and
  replace the note instead of appending when a new answer is typed.
- Anchor the jump-to-latest button to the terminal output area so it no longer
  overlaps the composer send button.
- Use the full window width for the terminal and question layout on large
  screens instead of centering it with side margins.
- Number each answered question in the final review summary, render it on its
  own line with the question in bold, keep wrapped Claude review prompts
  complete, and show the actual typed free-text answer in the review instead
  of a placeholder once the relay has seen it (submitted from the phone or
  observed on a revisited question).
- Constrain the terminal to the window on wide agent-rail layouts so its
  history scrolls again instead of growing past the screen.
- Enlarge the header and agent-rail icons for easier tapping on tablets.
- Use a single comfortable column for home cards and workspaces on wide
  screens instead of a cramped two-column grid.

## [0.15.0] - 2026-08-12

### Added

- Add workspace-first home cards, global agent search through the phone's
  magnifying-glass button, and a workspace agent rail on wider displays.
- Add read-only, symlink-confined workspace file, image, Git status, and unified
  diff inspection with bounded output, hardened Git execution, theme-aware diff
  colors, and per-diff pinch/button zoom.
- Add a focused user/final-answer conversation view plus full history with safe
  structured Markdown, per-message Markdown copy, and collapsible tool calls
  and results.
- Add isolated HTTP(S) links and conservative key-hint actions to terminal
  output.
- Add a retained 24-hour activity summary with observed working time,
  attention, completion, action, relay, and per-agent totals.
- Add private rotating JSONL attempt/result attribution for remote agent writes
  without storing prompt, response, or upload content.

### Changed

- Raise the guarded initial page payload ceiling from 96 KiB to 104 KiB for the
  expanded navigation and inspection UI, while moving push-only notification
  artwork out of the page bootstrap.

### Fixed

- Keep opened workspace cards expanded across agent navigation.
- Prevent non-agent pane metadata from briefly appearing as empty agent tabs.
- Let the mobile workspace sidebar collapse by swipe or button, and vertically
  center the Git branch label.
- Avoid repeating tab labels inside workspace agent tiles, and show relative
  activity ages only after the relay observes actual agent activity.
- Explain that the 16 MiB conversation read bound leaves older turns in the
  harness log and is unrelated to relay restarts.

## [0.14.11] - 2026-08-12

### Added

- Add durable per-pane prompt drafts with bounded browser storage and explicit
  fallback when persistence is unavailable.
- Add native, searchable user/assistant conversation history for Claude Code,
  Codex, Qoder, Pi, and Oh My Pi.
- Add literal find across loaded terminal history with match highlighting and
  next/previous navigation through virtualized rows.
- Add **Alt** and multi-modifier terminal chords, ordered key delivery, and
  visible chord confirmation.

### Changed

- Preserve completed-agent triage and recent ordering across relay restarts.

### Fixed

- Keep the mobile terminal navigation pad limited to arrow keys supported by
  Herdr 0.8.0 instead of offering Home, End, Page Up, and Page Down actions
  that fail.
- Keep uncertain prompt deliveries out of the composer and persistent draft
  store so reconnecting cannot invite an accidental duplicate send.

## [0.14.10] - 2026-08-12

### Added

- Add **Rename Session** to the agent menu for every harness except OpenCode. It
  sends `/rename new_session_name`.

### Changed

- Make **Resize Session** the only terminal-width behavior. Remove the
  **Fit to Phone** and **Original Columns** choices from the header and
  Settings.
- Label the existing agent rename action **Rename Tab**. Open either rename
  action in a dedicated form prefilled with the current name; unnamed sessions
  start blank.

### Fixed

- Keep error and status messages above modal backdrops so they remain fully
  visible while a dialog is open.
- Preserve the selected terminal position when **Resize Session** reacts to a
  phone-width change.
- Make **Rename Tab** call Herdr's tab-label operation directly instead of the
  restricted agent-name operation, allowing labels such as `123`.
- Prefill **Rename Session** from the current title on both current and older
  relays without exposing raw session paths or UUIDs.
- Let **Rename Session** submit natural titles with spaces and uppercase
  characters instead of being blocked by tab-name validation.
- Match Activity excerpts to the selected terminal text size and terminal font,
  including Nerd Font status symbols.

## [0.14.9] - 2026-08-10

### Fixed

- Keep the selected terminal history in **Resize Session** instead of showing
  only the roughly 46-row live viewport, and wrap stale desktop-width grids so
  their text remains readable on the phone.

## [0.14.8] - 2026-08-10

### Fixed

- Keep **Resize Session** output live and ordered during long responses by
  replacing only its current viewport while retaining pre-resize scrollback.

## [0.14.7] - 2026-08-10

### Fixed

- Stop checking the app origin every second after its deployment target is
  already loaded, keeping the **About** update status stable.

## [0.14.6] - 2026-08-10

### Fixed

- Keep **Resize Session** text stable across live refreshes by retaining phone
  scrollback and replacing only the clean, current terminal viewport.
- Wait for a hosted app deployment to converge before loading it, so an old
  cached app cannot consume and suppress the automatic update.

## [0.14.5] - 2026-08-10

### Fixed

- Preserve configured terminal scrollback depth in **Resize Session** while
  continuing to discard stale desktop-width rows.

## [0.14.4] - 2026-08-10

### Fixed

- Make **Load Update** replace a stale installed phone app reliably instead of
  retaining its previous document.

## [0.14.3] - 2026-08-10

### Fixed

- Continue pending relay updates automatically after loading a newly deployed
  phone app.

## [0.14.2] - 2026-08-10

### Fixed

- Keep **Resize Session** terminal text stable across refreshes instead of
  mixing stale desktop-width scrollback into the phone-width view.

## [0.14.1] - 2026-08-09

### Fixed

- Let stable setup create the first Cloudflare tunnel when `cloudflared`
  reports `null` for an account with no tunnels.

## [0.14.0] - 2026-08-07

### Changed

- Replace the **Shift+Tab** button with combinable **Shift** and **Ctrl**
  modifier keys: tap either (or both) to arm it, then type a letter or tap
  **Tab** to send the combined chord.
- Keep the terminal's modifier keyboard open across repeated key sends
  instead of closing it after every press; it now closes only when focus
  moves to the composer, terminal, or **Enter**/**Send**.

## [0.13.12] - 2026-08-04

### Added

- Stream agent topology updates from Herdr with a 15-second reconciliation
  backstop.
- Report when older terminal history is left out of a pane view, whether Herdr
  clipped the scrollback or the selected line limit did.

### Fixed

- Classify `server_not_running` command failures as safe-to-retry
  `not_started` results and show the actionable Herdr startup message.
- Keep a multi-step prompt or question answer whose earlier input already
  reached the agent marked as unsafe to retry, so a later `server_not_running`
  failure can no longer invite a duplicate send.
- Preserve unsafe prompt handling for older relays that report
  `dispatched_unknown` without an error payload.
- Keep honouring `HERDR_RELAY_POLL_INTERVAL` while the Herdr event stream is
  unavailable, instead of always falling back to the 15-second reconcile.
- Keep response copying from interrupting an agent's in-flight turn.

## [0.13.11] - 2026-08-03

### Fixed

- Keep the **Check for Updates** controls stable while app and relay checks are in flight.
- Make the cross-browser regression coverage independent of viewport scroll adjustments.

## [0.13.10] - 2026-08-03

### Fixed

- Keep the **Check for Updates** controls stable while app and relay checks are in flight.

## [0.13.9] - 2026-08-03

### Fixed

- Retry rate-limited GitHub release checks through public Atom feeds.
- Reload deployed phone-app bundles with a cache-busted navigation after sleep.
- Reduce the Markdown response preview font size on mobile.

## [0.13.8] - 2026-08-03

### Fixed

- Allow response copying when terminal-only updates keep the pane revision stable.
- Preserve pending agent prompts while running response-copy commands.

## [0.13.7] - 2026-08-03

### Fixed

- Prevent response-copy actions from interrupting active agent turns.
- Handle native copy menus, repeated uncounted confirmations, and empty
  clipboards without accepting stale responses.
- Keep relay response copying independent of slash-command catalog loading and
  correct OMP/Pi session-title resolution.

## [0.13.6] - 2026-08-01

### Fixed

- Copy the latest completed agent response when available, with visible
  terminal output preserved as a fallback.

## [0.13.5] - 2026-08-01

### Fixed

- Preserve app-deployment credentials and settings across detached workers,
  bound their process trees, and keep failures actionable.
- Recover stale relay update state after interrupted workers and terminate
  update subprocess trees without leaving inherited output pipes behind.
- Stop and reap installer `curl`/`wget` downloads on cancellation, including
  metadata downloads, before cleaning temporary files.
- Resolve renamed Qoder, Pi, and Oh My Pi sessions using their stored names.

## [0.13.4] - 2026-07-31

### Fixed

- Route app deployment owners running releases older than 0.13.3 through the
  one-time Terminal bootstrap before scheduling an update. Restored failures
  show the copyable recovery command instead of an update retry loop.


## [0.13.3] - 2026-07-31

### Fixed

- Preserve separately hosted app deployment settings when the managed updater
  hands off to its detached worker, so app-first relay updates no longer fail
  after their release bundle is verified.

## [0.13.2] - 2026-07-31

### Changed

- Replace competing app and per-relay update controls with one source-specific
  safe update action, and distinguish current phone-app status from available
  relay updates. The persistent progress screen publishes the phone app first
  when required, updates relays one at a time, survives reloads, and shows
  terminal errors with an explicit close action.

### Fixed

- Keep Cloudflare Pages deployments in progress while the public app origin
  converges on the verified bundle, instead of reporting a stale edge response
  as a failed deployment that succeeds when retried.

## [0.13.1] - 2026-07-31

### Changed

- From relays running this release onward, deploy and publicly verify a
  separately hosted Cloudflare Pages phone app before installing its
  deployment-owner relay update. Download, compatibility, or deployment
  failures leave the current relay running.

### Security

- Declare phone-app and relay transport capabilities in verified release
  manifests, and refuse upgrades that cannot preserve connectivity in both
  app-first and relay-first rollout windows without a bridge release. This
  release retains E2EE v1 for compatibility with the previous app during the
  upgrade into it.

## [0.13.0] - 2026-07-31

### Added

- Encrypt token-authenticated phone-to-relay WebSockets end to end with a
  key-authenticated ephemeral P-256 handshake, HKDF-SHA-256 session keys, and
  AES-256-GCM frames. Relay keys no longer travel in WebSocket URLs or HTTP
  headers, so Cloudflare Tunnel terminates TLS without receiving relay content.
- Show compact agent logos on the session list for Codex, Claude Code,
  OpenCode, Pi, Oh My Pi, Kimi, and Qoder, with an accessible fallback for
  custom agents.

### Changed

- Reduce the phone app's initial payload by removing unused Tailwind-generated
  CSS and its build integration.

### Security

- Require encrypted client key confirmation before relay registration, so a
  captured client hello cannot be replayed into a live relay connection.
- Reject configured relay keys shorter than 16 bytes and document the
  handshake's offline-guessing boundary.
- Specify the E2EE wire format byte for byte, validate shared deterministic
  Go/browser vectors, and fuzz malformed client hellos and encrypted envelopes.

## [0.12.0] - 2026-07-29

### Changed

- Move active terminal watching to the relay, offer 100 ms, 250 ms, 500 ms, and
  1-second refresh intervals with 250 ms as the default, and send
  fingerprint-acknowledged deltas without repeated full snapshots or terminal
  polling from the phone.
- Negotiate no-context WebSocket compression for messages over 512 bytes,
  reducing full terminal frames and other large relay updates.
- Keep complete terminal-history reads on the persistent Herdr socket instead of
  falling back to a new CLI process for every visible change.

### Fixed

- Keep the live terminal feed refreshing while the prompt input is focused.
- Keep acknowledged completions in the Idle section even while Herdr continues
  reporting an explicit completion status.

## [0.11.2] - 2026-07-28

### Fixed

- Keep the app's displayed upstream version from being downgraded by stale
  release metadata from an older relay.
- Check every connected self-updating relay automatically so installable relay
  updates appear without requiring a manual **Check App** action.

## [0.11.1] - 2026-07-28

### Changed

- Virtualize long terminal histories with measured row heights, bounded DOM
  windows, stable scroll anchors, and a complete copy/accessibility transcript
  so opening the phone keyboard no longer scales with the configured history.

## [0.11.0] - 2026-07-28

### Added

- Three terminal-width modes: **Fit to Phone**, **Original Columns**, and
  **Resize Session**.
- Safe pane-size leases that temporarily resize a live PTY to the measured
  mobile width and restore it on mode exit, disconnect, expiry, or shutdown.
- Bundled Nerd Font symbols for consistent terminal glyphs without a system
  font dependency.
- Default launch profiles for Pi, Oh My Pi, and Kimi.
- Slash-command suggestions for Pi, Oh My Pi, Kimi Code, and OpenCode built-in
  TUI commands.
- A mobile **Ctrl** modifier that opens the phone keyboard and submits the next
  letter as a terminal chord such as `Ctrl+C` or `Ctrl+O`.
- Mobile **Shift+Tab** and **Copy** controls for cycling agent modes and copying
  the visible terminal output.

### Changed

- Move in-app notifications below the header instead of covering terminal
  controls.
- Replaced agent-specific mobile terminal branches with one shared ANSI and
  fixed-grid rendering pipeline.
- Made 1,000 lines the default terminal history, with explicit 100, 5,000, and
  10,000-line choices in Settings.
- Made **Resize Session** the default terminal-width mode when no preference is
  saved.
- Reuse valid in-memory resized frames and rendered HTML when reopening a pane;
  lease renewal and fresh content reconciliation now run in the background.
- Defer offscreen terminal rows and skip repeated ANSI/HTML work for unchanged
  frames to reduce large-history rendering cost.

### Fixed

- Send mobile `Ctrl` letter chords without an unintended Shift modifier.
- Enforce the requested line count after Claude and Qoder history merging, not
  only before it.
- Refresh style-only ANSI rows and read Qoder's current physical screen so
  `/permissions` tab highlights follow arrow-key navigation.
- Submit Qoder prompts and slash commands from **Send** without requiring a
  separate **Enter** action.

- Suppress transient viewport-only snapshots while a resized terminal is still
  reflowing its scrollback.
- Keep long URLs, hashes, and other unbroken strings within responsive terminal
  layouts.
- Preserve box-drawing tables and fixed-grid rows instead of wrapping and
  distorting their cells.
- Release pane-size leases when their WebSocket owner disappears, preventing a
  laptop terminal from remaining narrowed.

[Unreleased]: https://github.com/0cv/herdr-mobile-relay/compare/v0.30.1...HEAD
[0.30.1]: https://github.com/0cv/herdr-mobile-relay/compare/v0.30.0...v0.30.1
[0.30.0]: https://github.com/0cv/herdr-mobile-relay/compare/v0.29.4...v0.30.0
[0.29.4]: https://github.com/0cv/herdr-mobile-relay/compare/v0.29.3...v0.29.4
[0.29.3]: https://github.com/0cv/herdr-mobile-relay/compare/v0.29.2...v0.29.3
[0.29.2]: https://github.com/0cv/herdr-mobile-relay/compare/v0.29.1...v0.29.2
[0.29.1]: https://github.com/0cv/herdr-mobile-relay/compare/v0.29.0...v0.29.1
[0.29.0]: https://github.com/0cv/herdr-mobile-relay/compare/v0.28.0...v0.29.0
[0.28.0]: https://github.com/0cv/herdr-mobile-relay/compare/v0.27.0...v0.28.0
[0.27.0]: https://github.com/0cv/herdr-mobile-relay/compare/v0.26.1...v0.27.0
[0.26.1]: https://github.com/0cv/herdr-mobile-relay/compare/v0.26.0...v0.26.1
[0.26.0]: https://github.com/0cv/herdr-mobile-relay/compare/v0.25.1...v0.26.0
[0.25.1]: https://github.com/0cv/herdr-mobile-relay/compare/v0.25.0...v0.25.1
[0.25.0]: https://github.com/0cv/herdr-mobile-relay/compare/v0.24.0...v0.25.0
[0.24.0]: https://github.com/0cv/herdr-mobile-relay/compare/v0.23.5...v0.24.0
[0.23.5]: https://github.com/0cv/herdr-mobile-relay/compare/v0.23.4...v0.23.5
[0.23.4]: https://github.com/0cv/herdr-mobile-relay/compare/v0.23.3...v0.23.4
[0.23.3]: https://github.com/0cv/herdr-mobile-relay/compare/v0.23.2...v0.23.3
[0.23.2]: https://github.com/0cv/herdr-mobile-relay/compare/v0.23.1...v0.23.2
[0.23.1]: https://github.com/0cv/herdr-mobile-relay/compare/v0.23.0...v0.23.1
[0.23.0]: https://github.com/0cv/herdr-mobile-relay/compare/v0.22.13...v0.23.0
[0.22.13]: https://github.com/0cv/herdr-mobile-relay/compare/v0.22.12...v0.22.13
[0.22.12]: https://github.com/0cv/herdr-mobile-relay/compare/v0.22.11...v0.22.12
[0.22.11]: https://github.com/0cv/herdr-mobile-relay/compare/v0.22.10...v0.22.11
[0.22.10]: https://github.com/0cv/herdr-mobile-relay/compare/v0.22.9...v0.22.10
[0.22.9]: https://github.com/0cv/herdr-mobile-relay/compare/v0.22.8...v0.22.9
[0.22.8]: https://github.com/0cv/herdr-mobile-relay/compare/v0.22.7...v0.22.8
[0.22.7]: https://github.com/0cv/herdr-mobile-relay/compare/v0.22.6...v0.22.7
[0.22.6]: https://github.com/0cv/herdr-mobile-relay/compare/v0.22.4...v0.22.6
[0.22.4]: https://github.com/0cv/herdr-mobile-relay/compare/v0.22.3...v0.22.4
[0.22.3]: https://github.com/0cv/herdr-mobile-relay/compare/v0.22.2...v0.22.3
[0.22.2]: https://github.com/0cv/herdr-mobile-relay/compare/v0.22.1...v0.22.2
[0.22.1]: https://github.com/0cv/herdr-mobile-relay/compare/v0.22.0...v0.22.1
[0.22.0]: https://github.com/0cv/herdr-mobile-relay/compare/v0.21.3...v0.22.0
[0.21.3]: https://github.com/0cv/herdr-mobile-relay/compare/v0.21.2...v0.21.3
[0.21.2]: https://github.com/0cv/herdr-mobile-relay/compare/v0.21.1...v0.21.2
[0.21.1]: https://github.com/0cv/herdr-mobile-relay/compare/v0.21.0...v0.21.1
[0.21.0]: https://github.com/0cv/herdr-mobile-relay/compare/v0.20.11...v0.21.0
[0.20.11]: https://github.com/0cv/herdr-mobile-relay/compare/v0.20.10...v0.20.11
[0.20.10]: https://github.com/0cv/herdr-mobile-relay/compare/v0.20.9...v0.20.10
[0.20.9]: https://github.com/0cv/herdr-mobile-relay/compare/v0.20.8...v0.20.9
[0.20.8]: https://github.com/0cv/herdr-mobile-relay/compare/v0.20.7...v0.20.8
[0.20.7]: https://github.com/0cv/herdr-mobile-relay/compare/v0.20.6...v0.20.7

[0.20.6]: https://github.com/0cv/herdr-mobile-relay/compare/v0.20.5...v0.20.6
[0.20.5]: https://github.com/0cv/herdr-mobile-relay/compare/v0.20.4...v0.20.5
[0.20.4]: https://github.com/0cv/herdr-mobile-relay/compare/v0.20.3...v0.20.4
[0.20.3]: https://github.com/0cv/herdr-mobile-relay/compare/v0.20.2...v0.20.3
[0.20.2]: https://github.com/0cv/herdr-mobile-relay/compare/v0.20.1...v0.20.2
[0.20.1]: https://github.com/0cv/herdr-mobile-relay/compare/v0.20.0...v0.20.1
[0.20.0]: https://github.com/0cv/herdr-mobile-relay/compare/v0.19.1...v0.20.0

[0.19.1]: https://github.com/0cv/herdr-mobile-relay/compare/v0.19.0...v0.19.1

[0.19.0]: https://github.com/0cv/herdr-mobile-relay/compare/v0.18.4...v0.19.0

[0.18.4]: https://github.com/0cv/herdr-mobile-relay/compare/v0.18.3...v0.18.4

[0.18.3]: https://github.com/0cv/herdr-mobile-relay/compare/v0.18.2...v0.18.3

[0.18.2]: https://github.com/0cv/herdr-mobile-relay/compare/v0.18.1...v0.18.2

[0.18.1]: https://github.com/0cv/herdr-mobile-relay/compare/v0.18.0...v0.18.1
[0.18.0]: https://github.com/0cv/herdr-mobile-relay/compare/v0.17.5...v0.18.0
[0.17.11]: https://github.com/0cv/herdr-mobile-relay/compare/v0.17.10...v0.17.11
[0.17.10]: https://github.com/0cv/herdr-mobile-relay/compare/v0.17.9...v0.17.10
[0.17.9]: https://github.com/0cv/herdr-mobile-relay/compare/v0.17.8...v0.17.9
[0.17.8]: https://github.com/0cv/herdr-mobile-relay/compare/v0.17.7...v0.17.8
[0.17.7]: https://github.com/0cv/herdr-mobile-relay/compare/v0.17.6...v0.17.7
[0.17.6]: https://github.com/0cv/herdr-mobile-relay/compare/v0.17.5...v0.17.6
[0.17.5]: https://github.com/0cv/herdr-mobile-relay/compare/v0.17.4...v0.17.5
[0.17.4]: https://github.com/0cv/herdr-mobile-relay/compare/v0.17.3...v0.17.4
[0.17.3]: https://github.com/0cv/herdr-mobile-relay/compare/v0.17.2...v0.17.3
[0.17.2]: https://github.com/0cv/herdr-mobile-relay/compare/v0.17.1...v0.17.2
[0.17.1]: https://github.com/0cv/herdr-mobile-relay/compare/v0.17.0...v0.17.1
[0.17.0]: https://github.com/0cv/herdr-mobile-relay/compare/v0.16.4...v0.17.0
[0.16.4]: https://github.com/0cv/herdr-mobile-relay/compare/v0.16.3...v0.16.4
[0.16.3]: https://github.com/0cv/herdr-mobile-relay/compare/v0.16.2...v0.16.3
[0.16.2]: https://github.com/0cv/herdr-mobile-relay/compare/v0.16.1...v0.16.2
[0.15.11]: https://github.com/0cv/herdr-mobile-relay/compare/v0.15.8...v0.15.11
[0.15.8]: https://github.com/0cv/herdr-mobile-relay/compare/v0.15.7...v0.15.8
[0.15.7]: https://github.com/0cv/herdr-mobile-relay/compare/v0.15.6...v0.15.7
[0.15.6]: https://github.com/0cv/herdr-mobile-relay/compare/v0.15.5...v0.15.6
[0.15.5]: https://github.com/0cv/herdr-mobile-relay/compare/v0.15.4...v0.15.5
[0.15.4]: https://github.com/0cv/herdr-mobile-relay/compare/v0.15.3...v0.15.4
[0.15.3]: https://github.com/0cv/herdr-mobile-relay/compare/v0.15.2...v0.15.3
[0.15.2]: https://github.com/0cv/herdr-mobile-relay/compare/v0.15.1...v0.15.2
[0.15.1]: https://github.com/0cv/herdr-mobile-relay/compare/v0.15.0...v0.15.1
[0.15.0]: https://github.com/0cv/herdr-mobile-relay/compare/v0.14.11...v0.15.0
[0.14.11]: https://github.com/0cv/herdr-mobile-relay/compare/v0.14.10...v0.14.11
[0.14.10]: https://github.com/0cv/herdr-mobile-relay/compare/v0.14.9...v0.14.10
[0.14.9]: https://github.com/0cv/herdr-mobile-relay/compare/v0.14.8...v0.14.9
[0.14.8]: https://github.com/0cv/herdr-mobile-relay/compare/v0.14.7...v0.14.8
[0.14.7]: https://github.com/0cv/herdr-mobile-relay/compare/v0.14.6...v0.14.7
[0.14.6]: https://github.com/0cv/herdr-mobile-relay/compare/v0.14.5...v0.14.6
[0.14.5]: https://github.com/0cv/herdr-mobile-relay/compare/v0.14.4...v0.14.5
[0.14.4]: https://github.com/0cv/herdr-mobile-relay/compare/v0.14.3...v0.14.4
[0.14.3]: https://github.com/0cv/herdr-mobile-relay/compare/v0.14.2...v0.14.3
[0.14.2]: https://github.com/0cv/herdr-mobile-relay/compare/v0.14.1...v0.14.2
[0.14.1]: https://github.com/0cv/herdr-mobile-relay/compare/v0.14.0...v0.14.1
[0.14.0]: https://github.com/0cv/herdr-mobile-relay/compare/v0.13.12...v0.14.0
[0.13.12]: https://github.com/0cv/herdr-mobile-relay/compare/v0.13.11...v0.13.12
[0.13.11]: https://github.com/0cv/herdr-mobile-relay/compare/v0.13.10...v0.13.11
[0.13.10]: https://github.com/0cv/herdr-mobile-relay/compare/v0.13.9...v0.13.10
[0.13.8]: https://github.com/0cv/herdr-mobile-relay/compare/v0.13.7...v0.13.8
[0.13.7]: https://github.com/0cv/herdr-mobile-relay/compare/v0.13.6...v0.13.7
[0.13.6]: https://github.com/0cv/herdr-mobile-relay/compare/v0.13.5...v0.13.6
[0.13.5]: https://github.com/0cv/herdr-mobile-relay/compare/v0.13.4...v0.13.5
[0.13.4]: https://github.com/0cv/herdr-mobile-relay/compare/v0.13.3...v0.13.4
[0.13.3]: https://github.com/0cv/herdr-mobile-relay/compare/v0.13.2...v0.13.3
[0.13.2]: https://github.com/0cv/herdr-mobile-relay/compare/v0.13.1...v0.13.2
[0.13.1]: https://github.com/0cv/herdr-mobile-relay/compare/v0.13.0...v0.13.1
[0.13.0]: https://github.com/0cv/herdr-mobile-relay/compare/v0.12.0...v0.13.0
[0.12.0]: https://github.com/0cv/herdr-mobile-relay/compare/v0.11.2...v0.12.0
[0.11.2]: https://github.com/0cv/herdr-mobile-relay/compare/v0.11.1...v0.11.2
[0.11.1]: https://github.com/0cv/herdr-mobile-relay/compare/v0.11.0...v0.11.1
[0.11.0]: https://github.com/0cv/herdr-mobile-relay/compare/v0.10.7...v0.11.0
