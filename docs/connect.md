# Connect Device UI MCP

[简体中文](connect.zh-CN.md) · [Device compatibility](compatibility.md) · [Security and permissions](../SECURITY.md)

Use the instructions on the machine that runs your MCP client. For a remote device, run the additional pairing steps on the computer that hosts that device. The client starts Device UI MCP over stdio in both cases.

## 1. Verify the Local Connection

Download one binary and `SHA256SUMS` from the [preview release](https://github.com/xiaokillua/device-ui-mcp/releases/tag/v0.1.0-beta.1). Match the **agent host**: `darwin` for Mac, `linux` or `windows`; `arm64` for Apple Silicon or ARM64, `amd64` for Intel/AMD x64. Compare the entire digest against the line for the original filename. For example, use `shasum -a 256 device-ui-mcp-darwin-arm64` on Mac, `sha256sum device-ui-mcp-linux-amd64` on Linux or `Get-FileHash .\device-ui-mcp-windows-amd64.exe -Algorithm SHA256` in PowerShell. Checksums detect a damaged or mismatched download; these preview binaries are not signed or notarized.

Rename the verified executable to `device-ui-mcp` (Windows: `device-ui-mcp.exe`). On Mac/Linux, run `chmod u+x device-ui-mcp`. Put it on PATH or substitute its absolute path in the commands below. To use a source build instead, run `go install ./cmd/device-ui-mcp` from the project root with Go 1.26.11 or later.

```sh
device-ui-mcp init --demo
device-ui-mcp doctor --device demo
```

`init --demo` creates a new profile with an in-memory test form. Run it once. If you already have a profile, keep it and use a separate absolute `DEVICE_UI_MCP_HOME` for the demo. The install directory is `go env GOBIN`, or the `bin` directory under the first entry in `go env GOPATH` when `GOBIN` is blank.

Register the MCP server using your client's command. Replace `device-ui-mcp` after `--` or `--command` with the absolute executable path when the client has a different PATH. On Windows, use the full path to `device-ui-mcp.exe`.

| Client | Register | Check |
| --- | --- | --- |
| Codex | `codex mcp add device-ui -- device-ui-mcp serve` | `codex mcp get device-ui`, then try the read-only tool below in a new session. |
| Claude Code | `claude mcp add --transport stdio device-ui -- device-ui-mcp serve` | `claude mcp list` should show it as connected. |
| OpenClaw | `openclaw mcp add device-ui --command device-ui-mcp --arg serve` | `openclaw mcp doctor device-ui --probe` |
| Hermes | Add the YAML below to your Hermes `config.yaml`. | `hermes mcp test device-ui` |

```yaml
mcp_servers:
  device-ui:
    command: '/absolute/path/to/device-ui-mcp'
    args: ['serve']
```

For a separate profile, pass the same `DEVICE_UI_MCP_HOME` to the MCP subprocess and the terminal that runs `init`, `doctor` and `grant`. Use the matching example below. In Hermes, add `env: { DEVICE_UI_MCP_HOME: '/absolute/profile/path' }` beside `args`.

```sh
codex mcp add --env DEVICE_UI_MCP_HOME=/absolute/profile/path device-ui -- device-ui-mcp serve
claude mcp add --env DEVICE_UI_MCP_HOME=/absolute/profile/path --transport stdio device-ui -- device-ui-mcp serve
openclaw mcp add device-ui --env DEVICE_UI_MCP_HOME=/absolute/profile/path --command device-ui-mcp --arg serve
```

Restart or reload the client. Ask it to run `list_devices` and find the `Save` button on device `demo`, app `records`, with `find_element`. To try a write, run `device-ui-mcp grant --device demo --app records --control --minutes 10` in your own terminal. Ask the agent to fill `Record` with `set_element_text`, click `Save` with `click_element`, and check the resulting label with `wait_for`. See the [exact tool arguments](../README.md#workflow).

**What a working connection looks like** (fresh demo profile):

| Check | Observed result |
| --- | --- |
| Run `doctor --device demo` | `MCP handshake and discovery OK (12 tools)`, then `demo: ready`. |
| Ask: “Find the Save button in demo/records. Do not click.” | `find_element` returns `unique`, role `button`, label `Save`. |
| Ask to click before granting control | `permission_denied`; no action is delivered. |
| Grant control, then ask: “Set Record to Release checklist, click Save once, and verify.” | The write tools return `accepted: true`; `wait_for` the exact label `Saved: Release checklist` returns `matched: true`. No screenshot is needed. |
| Run `device-ui-mcp lock --device demo` and try the click again | `permission_denied`. To repeat the demo, unlock and grant again. |

The full sequence was verified through Codex App Server. Hermes discovered all 12 tools; Claude Code and OpenClaw each returned the synthetic device to a local test model. This is not a claim of native device coverage. See the [macOS recording](../README.md#see-it-in-action) and [platform matrix](compatibility.md).

If Device UI MCP is useful to you, you can [support its maintenance on Ko-fi](https://ko-fi.com/templatepilotco/?hidefeed=true&widget=true&embed=true). Select **One time** for a single contribution.

## 2. Connect a Desktop or USB Device

`grant` defaults to `--client local`: every local agent using the same OS account and profile shares both control and screenshot grants for the specified app, device and time. This includes Codex, Claude Code, Hermes and OpenClaw; it is not an identity per agent or chat. Separate profiles avoid accidental sharing; use separate OS accounts for an actual trust boundary. A paired client needs its own client-ID grant.

Run `device-ui-mcp init` for a new profile and edit the `config.json` path it prints. Copy just the device entry you need from the [example configuration](../examples/config.json) and restart the MCP server after editing. Keep device IDs unique across the controller and all paired devices.

- **macOS, Windows, Linux:** install the 1.4.0 [agent-desktop native binary](https://github.com/vercel-labs/agent-desktop/releases/tag/v1.4.0) and its matching helper when included. Set `executable` to its absolute path. Use the exact app name from `agent-desktop list-apps` as the configured `target`. Run in an unlocked graphical session and bring the approved window to the foreground. macOS requires Accessibility permission.
- **Android:** set up Appium with [UiAutomator2](https://github.com/appium/appium-uiautomator2-driver) and the Android SDK. Connect by USB, approve the device's debugging prompt, and copy the ID shown by `adb devices -l` into `udid`. Put the installed app's package ID in `target`.
- **iPhone/iPad:** run [Appium XCUITest](https://appium.github.io/appium-xcuitest-driver/latest/) on a Mac with Xcode. Use the simulator or device UDID and the installed test app's bundle ID. A physical device needs trust, Developer Mode, and [WebDriverAgent setup](https://appium.github.io/appium-xcuitest-driver/latest/device-preparation/#real-devices).

Run Appium on loopback, for example `appium --address 127.0.0.1 --port 4723`, and set `endpoint` to `http://127.0.0.1:4723`. Keep Appium's insecure features disabled. A mobile session starts when the agent first calls `open_app` with a control grant. `doctor` checks the configured Appium endpoint, while `open_app` and `snapshot` confirm the actual test-device route.

## 3. Pair Over a Private Network

Use a trusted private network or VPN and allow only the controller to reach the host port. On the computer hosting the device, configure its allowed apps first. Then create an invite for its private IP and leave the host running. The following address is an example.

```sh
device-ui-mcp invite --device desktop --bind 100.64.1.30:7463
device-ui-mcp host --bind 100.64.1.30:7463
```

Send the one-time invite privately. Verify the certificate fingerprint independently with the person at the device before entering it on the controller. Paste the invite at the hidden prompt. It expires in five minutes and works once.

```sh
device-ui-mcp pair --fingerprint VERIFIED_SHA256
device-ui-mcp doctor --paired --device desktop
```

The controller saves the key in the operating system credential store. Use the same stdio client registration as before. The paired device should appear in `list_devices`. To enable control of one app, run the following on the device host with the client ID printed by `pair`:

```sh
device-ui-mcp grant --device desktop --app calculator --client CLIENT_ID --control --minutes 10
```

To pause all MCP access to that device, run `device-ui-mcp lock --device desktop` on the host. Use `unlock` to restore read access and issue a new control grant. Use `revoke --client CLIENT_ID` on the host to cut off a client. The controller can remove its saved connection with `forget --device desktop`.

## Troubleshooting

| Symptom | Check |
| --- | --- |
| Command not found | Use the absolute executable path in the client and confirm the profile environment. |
| Device online, snapshot fails | Confirm the app ID, foreground window, graphical session, and OS permissions. For mobile, create the authorized Appium session with `open_app` first. |
| Read works, click is denied | Grant control for the exact device, client and app. Check whether its grant expired or the device was paused. |
| Appium session expired | Use `open_app` under a current grant to start a new session. |
| Stale reference | Read a new snapshot after a UI change and use its `snapshot_id` and `ref`. |
| `ambiguous_element` | More than one control matched the name and role. Inspect the candidates and ask the user when the intended control is unclear. The action did not run. |
| Action not delivered | The desktop driver could not prove the control was actionable. Check that the window and control are visible, then take a fresh snapshot. |
| `action_not_delivered` with `control bounds unavailable` | If the control is visible and a fresh snapshot gives the same result, use read-only access for that app. This was reproduced with the GTK4 test fixture on Ubuntu 24.04.5 X11. To verify writes on that setup, run the [GTK3 fixture](verification.md#ubuntu-native-fixture) or use the built-in demo. Device UI MCP leaves the control untouched in this case. |
| `outcome_unknown` | A click or write may already have happened. Do not automatically repeat it. Reconnect and inspect the resulting state; if the UI cannot establish what happened, ask the operator. A new tool call is a new action, not a deduplicated retry. |
| Pairing fails | Check the private IP, port, firewall and fingerprint. For an expired certificate, create a fresh invite, restart `host`, then forget and re-pair on the controller. |

Client references: [Codex](https://developers.openai.com/codex/mcp), [Claude Code](https://code.claude.com/docs/en/mcp), [Hermes](https://hermes-agent.nousresearch.com/docs/user-guide/features/mcp), [OpenClaw](https://docs.openclaw.ai/tools/mcp).
