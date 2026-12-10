# Security policy

## Reporting a vulnerability

Report vulnerabilities privately through
[GitHub's private vulnerability reporting](https://github.com/0cv/herdr-mobile-relay/security/advisories/new).
Please don't open a public issue, discussion or pull request for a
vulnerability until a fix is released.

Include:

- the version or commit you tested,
- the steps to reproduce, and what an attacker needs beforehand (for example a
  paired reader device, network access to the relay, or a gateway operator),
- what they gain,
- a proposed fix or test, if you have one.

You will get a reply once the report is triaged. The fix, its release and the
public advisory are coordinated with you, and you are credited unless you ask
not to be.

## Supported versions

Only the latest release gets security fixes. [docs/updates.md](docs/updates.md)
explains how to update.

## Scope

[docs/security.md](docs/security.md) describes the trust model: what the relay
exposes, what is encrypted end to end, and what each paired device role may do.
In scope, for example:

- reaching the relay or its agents without a paired credential or the relay key,
- a reader device gaining any controller capability, or reading what the
  reader role excludes,
- a gateway, tunnel or other transport intermediary reading or altering
  end-to-end encrypted traffic,
- an invitation, setup link or push notification exposing more than it should.

Out of scope:

- attacks that need code running as the same local user as the relay, which
  already has the relay key and its device store,
- anything a controller device can do, since controllers act on the computer
  with your rights.
