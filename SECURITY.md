# Security Model

The device operator controls app allowlists, pairing, grants, and the network boundary. A paired client starts with read access to the approved device and its allowlisted apps. Those app labels and snapshots can be sensitive, including when a model provider receives tool output.

Run as a normal OS user in an unlocked session. Treat software running under that same OS account, approved drivers, the local configuration, and the OS credential store as trusted. Keep the state directory private and review the installed driver binaries. A local grant command must be run in a terminal; the OS account remains the security boundary. Use a dedicated test account for experiments. Keep shells, password managers, untrusted apps, and apps with sensitive accounts out of the allowlist.

## Private Transport

- Network listening is opt-in and bound to one assigned RFC1918, IPv6 ULA or shared CGNAT address. Put the service behind a private VPN or a firewall that only allows your controller. Binding a private address does not secure an unsafe router or port forward.
- The controller verifies the device certificate fingerprint before pairing and pins that certificate for later TLS 1.3 connections. Verify the fingerprint in person or over a different trusted channel from the one carrying the invite.
- Share the 256-bit single-use invite privately. Invites expire after five minutes. Hosts store token digests, and paired controllers store the credential in the OS credential store. A key expires after 30 days. After a device certificate expires, create a new invite, restart the host and verify the new fingerprint before pairing again.
- The host checks the token and device scope for each HTTP tool call. It rejects browser Origin headers, unexpected Host headers, public source addresses and oversized requests. Appium, ADB and WDA stay on the device host. Configure Appium without relaxed security, extra insecure features or automatic UI alert acceptance.

## UI Limits

Local stdio clients share the principal `local` when run under the same OS account and profile. A local grant is not restricted to a particular agent process or chat. This includes Codex, Claude Code, OpenClaw, Hermes and other clients. Separate profiles are a convenience, not an isolation boundary against software running as the same user. Paired credentials use distinct client IDs.

- Write and screenshot grants are per client, device and app, with a maximum duration of 30 minutes. Tool calls recheck policy before invoking the OS. `lock` pauses device access and invalidates existing grants. `revoke` removes paired access. Stop `host` to stop its network listener. An OS action already delivered cannot be recalled.
- Mutations require a fresh, scoped element reference. The action tools can build that reference internally by exact label and role. Multiple matches, including disabled duplicates, do not run an action. The server rechecks the view, permission and device or window scope before dispatch. It does not fall back to guessed screen coordinates. A timeout can mean the action was already delivered, so read the UI again before retrying.
- Known secure surfaces and OS-marked password controls are blocked or removed. Third-party apps can mislabel sensitive fields or render them in custom controls. Treat all output and screenshots as potentially sensitive. Screenshot leases are separate and scoped macOS captures are the only enabled image path.
- The device audit records action names, IDs and outcomes. It omits UI contents, input text, credentials and screenshots. The desktop driver uses a temporary private observation directory that is removed on clean exit; after a hard crash, a local temp directory may need cleanup.
- The API exposes a fixed set of UI tools. Keep UI text separate from instructions in the calling agent. Install, shell, clipboard, network configuration and authorization commands are outside the MCP interface.

Report suspected issues privately through the repository's vulnerability reporting when available. Include platform and driver versions, and use synthetic UI and credentials in reports.
