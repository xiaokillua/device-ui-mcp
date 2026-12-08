# Device UI MCP

**[Connection guide (English)](https://github.com/xiaokillua/device-ui-mcp/blob/main/docs/connect.md)** · [中文连接教程](https://github.com/xiaokillua/device-ui-mcp/blob/main/docs/connect.zh-CN.md) · [中文版 README](README.zh-CN.md) · [Compatibility](docs/compatibility.md) · [Security](SECURITY.md)

Let an MCP client read and act on structured interface elements across approved desktop and mobile apps. One local MCP connection can address the current computer, USB-connected test devices, and separately paired devices on a private network.

**Public beta:** [Download v0.1.0-beta.1](https://github.com/xiaokillua/device-ui-mcp/releases/tag/v0.1.0-beta.1) or build from source. Start with the [driver-free demo](#quick-start) before granting access to a real app. Binaries include SHA-256 checksums, not publisher signatures.

If Device UI MCP helps your workflow, you can [make a one-time contribution to its maintenance](https://ko-fi.com/templatepilotco/?hidefeed=true&widget=true&embed=true).

## Native Form Checks

MCP has filled, saved and read back a native test form on Windows 11 x64, an Android phone, an iPhone and an iPad. Each recorded exactly one save. The [macOS Apple Silicon and Ubuntu X11/GTK3 fixtures](docs/verification.md) also verified text read-back. These are results for specific devices and apps, not a guarantee for every app on those systems.

<details>
<summary>Device versions, read-back values and unsuccessful runs</summary>

| Environment | Observed result |
| --- | --- |
| [Windows 11 Home (Chinese edition), build 26300, native x64](docs/verification.md#local-windows-desktop) | **Passed with manual focus.** The operator focused the WinForms window; MCP entered `Native 1c9edaab`, clicked Save once and read back `Saved: Native 1c9edaab` and `Saves: 1`. |
| [Physical iPhone over USB, iOS 26.6.1](docs/verification.md#iphone-on-usb) | **Passed after the operator reopened Records.** MCP filled the empty field and clicked Save once. The UI showed `Saved: Native 7c9b5a50` and `Saves: 1`. An earlier attempt stopped before clicking when Records lost foreground confirmation. |
| [Physical iPad over USB, iPadOS 27.2.1](docs/verification.md#ipad-on-usb) | **Passed.** Started at `Saves: 0`, entered `Native 869ab322`, clicked Save once and read back both `Saved: Native 869ab322` and `Saves: 1` from the app. |
| [Physical Android phone over USB, Android 11 / API 30, ARM64](docs/verification.md#android-on-usb) | **Passed.** Read back `Saved: Native 49e320f7` and `Saves: 1`. A separate run rejected references to recycled controls after refresh. One phone tested, not all Android devices. |
| [Pixel Tablet emulator, Android 15 / API 35](docs/verification.md#android-on-usb) | **Passed with the fixture in the foreground.** Read back `Saved: Native 67aa78fc` and `Saves: 1`. This was not a physical tablet. |
| [Windows Server 2025 Datacenter x64, build 26100](https://github.com/xiaokillua/device-ui-mcp/actions/runs/46893354388/job/143503078756) | **Passed.** Native x64 CLI and driver filled the WinForms field and read back `Saved: Native ce2888db` and `Saves: 1`. This is a Server desktop, not Windows 11 x64. |
| [iPhone 17 simulator, iOS 26.5](https://github.com/xiaokillua/device-ui-mcp/actions/runs/46876839145/job/143445143742) | **Passed.** MCP filled the UIKit field with `Native cdfb0210`, clicked Save once, and read `Saved: Native cdfb0210` and `Saves: 1` from the UI. Clicks before authorization and after locking were refused. This was a simulator, not a physical iPhone. |
| iPad (A16) simulator | **Save not verified.** On [ARM64, iPadOS 26.5](https://github.com/xiaokillua/device-ui-mcp/actions/runs/46893320673/job/143502963132), MCP read `Ready` and `Saves: 0`, but typing returned `outcome_unknown`. The test did not retry or click Save. A [separate Intel job](https://github.com/xiaokillua/device-ui-mcp/actions/runs/46899311088/job/143524216916) reached its time limit without a verified save. |
| [Windows 11 Enterprise ARM64, build 26200](https://github.com/xiaokillua/device-ui-mcp/actions/runs/46876553707/job/143444175467) | **Blocked before typing.** The driver found the WinForms window but could not confirm foreground focus. MCP returned `app_not_focused`. No fill, save click or read-back was verified on this runner. |
| [Windows 11 ARM64, x64 CLI/driver/fixture under emulation](https://github.com/xiaokillua/device-ui-mcp/actions/runs/46893354388/job/143503079408) | **Blocked before typing** at the same foreground check. The x64 processes ran, but no save was verified. |

</details>

### Beta limits

- **Attempted, not passed:** hosted Windows 11 ARM64 could not confirm foreground focus; the iPad simulator did not verify a save; Ubuntu GTK4 could read the form but refused text entry.
- **No native UI pass:** Intel Mac, Wayland, Ubuntu 26.04, Debian, CentOS and other unlisted Linux desktops; physical Android tablets, foldables, TVs and watches. A downloadable binary or a passing simulator test is not a hardware result.
- **Pairing and clients:** private TLS was tested between a Mac and an Ubuntu VM, not two physical computers. Codex ran the demo write workflow; Hermes, Claude Code and OpenClaw have discovery/read evidence, not equivalent end-to-end write tests. No screenshot-versus-structured performance benchmark or independent security audit is claimed.
- **Outside this beta:** ChromeOS system UI, watchOS, visionOS, HarmonyOS, Tizen, webOS and consoles. Native window screenshots are macOS-only. See the [full compatibility matrix](docs/compatibility.md).

## See It In Action

![macOS test window: Device UI MCP reads the Record field, enters Release checklist, saves it, and verifies the saved label.](docs/assets/device-ui-demo.gif)

This recording uses a real macOS test window. Device UI MCP finds the Save button, fills Record by name, clicks Save, and verifies the result with `wait_for`. Screenshots were captured separately for the demo. See the [exact tool calls](#workflow).

<details>
<summary>View the verified result as a still image</summary>

![The test window shows Saved: Release checklist after MCP verifies the result.](docs/assets/device-ui-result.png)

</details>

## Quick Start

Choose the binary for **the computer that runs your agent** from the preview release, check its SHA-256, and name it `device-ui-mcp` (Windows: `device-ui-mcp.exe`). See [installation and expected results](docs/connect.md#1-verify-the-local-connection). Alternatively, install from this source checkout with Go 1.26.11 or later: `go install ./cmd/device-ui-mcp`. With the executable on PATH:

```sh
device-ui-mcp init --demo
device-ui-mcp doctor --device demo
```

Use the absolute executable path in client settings if the agent does not inherit your terminal's PATH. Start with the synthetic Test Records app; it has no device effects and needs no platform driver.

```sh
codex mcp add device-ui -- device-ui-mcp serve
claude mcp add --transport stdio device-ui -- device-ui-mcp serve
openclaw mcp add device-ui --command device-ui-mcp --arg serve
openclaw mcp doctor device-ui --probe
```

For Hermes, add the following to your Hermes `config.yaml`. For per-client checks, alternate profiles, and troubleshooting, use the [English connection guide](docs/connect.md).

```yaml
mcp_servers:
  device-ui:
    command: /absolute/path/to/device-ui-mcp
    args: ["serve"]
```

Restart or reload the client. Ask it to call `list_devices` and use `find_element` to locate the `Save` button in app `records` on device `demo`. To try editing, run this in your own terminal, then ask the agent to fill and save a test record using the [workflow below](#workflow).

```sh
device-ui-mcp grant --device demo --app records --control --minutes 10
```

The default client, `local`, is shared: Codex, Claude Code, Hermes, OpenClaw and any other local MCP client using the same OS account and profile can use this grant for its device, app and duration. Paired clients have separate IDs.

## Native Devices

`init` prints the config path. To select a separate profile, set `DEVICE_UI_MCP_HOME` to an absolute directory before running both the CLI and the MCP client. Copy the applicable entry from [example configuration](examples/config.json). Put only apps you intend the agent to read into the config. Restart the MCP server after changing it.

- **macOS, Windows, Linux:** install the pinned [agent-desktop](https://github.com/vercel-labs/agent-desktop) 1.4.0 binary from its distribution package, set its absolute path, and use the exact app name from `agent-desktop list-apps`. Run in the unlocked, logged-in desktop session. On macOS, approve Accessibility permission for the driver. Linux needs AT-SPI and an identifiable active X11 or Wayland session.
- **Android:** install the Android SDK Platform Tools and [UiAutomator2](https://github.com/appium/appium-uiautomator2-driver). Confirm USB debugging on the phone and set the explicit UDID shown by ADB. Keep Appium on `127.0.0.1`; do not enable its insecure features.
- **iPhone, iPad:** run [Appium XCUITest](https://appium.github.io/appium-xcuitest-driver/latest/) on a Mac with full Xcode. For real devices, complete device trust, Developer Mode, and WebDriverAgent signing first. Configure device-specific WDA settings in the local Appium service; use independent local ports for simultaneous test devices.

Start Appium on loopback, for example `appium --address 127.0.0.1 --port 4723`. The mobile driver opens a test session the first time `open_app` is called under a control lease. Have the test app already installed. Device UI MCP does not distribute platform drivers or SDKs.

## Private Network Pairing

Use computers you control on a private VPN or trusted private network. Configure firewall rules to allow the controller only. The following IP is an example. On the device computer:

```sh
device-ui-mcp invite --bind 100.64.1.30:7463 --device desktop
device-ui-mcp host --bind 100.64.1.30:7463
```

Read the certificate fingerprint from the device owner or another independent trusted channel. On the controller, enter the verified fingerprint, then paste the one-time invite at the masked prompt:

```sh
device-ui-mcp pair --fingerprint VERIFIED_SHA256
device-ui-mcp doctor --paired --device desktop
```

The Keychain, Windows Credential Manager or Linux Secret Service stores the device key. In the client, use the same local `stdio` configuration. It lists paired devices as well as locally configured ones. To permit control, use the printed client ID on the **device computer**:

`device-ui-mcp grant --device desktop --app calculator --client CLIENT_ID --control --minutes 10`

`device-ui-mcp lock --device desktop` pauses device access and invalidates active grants. Run `device-ui-mcp unlock --device desktop` locally to resume reads and issue fresh grants. To cut off one paired client completely, run `device-ui-mcp revoke --client CLIENT_ID`. To end all remote connections, stop `host`. See the [security model](SECURITY.md) for the trust boundary.

## Workflow

When the exact label and role are known, call the tools below. The agent does not need to request a screenshot or a snapshot first.

| MCP tool | Example arguments for Test Records |
| --- | --- |
| `find_element` | `{"device_id":"demo","app_id":"records","role":"button","label":"Save"}` |
| `set_element_text` | `{"device_id":"demo","app_id":"records","role":"textfield","label":"Record","text":"Release checklist"}` |
| `click_element` | `{"device_id":"demo","app_id":"records","role":"button","label":"Save"}` |
| `wait_for` | `{"device_id":"demo","app_id":"records","label":"Saved: Release checklist"}` |

The write tools require a control grant. Labels and roles are case-sensitive and come from the app's accessibility data. Multiple exact matches return candidates without acting. If a tool returns `accepted: true`, use `wait_for` to check that the app reached the expected state.

Use `list_devices`, `list_apps`, and `snapshot` when the app or its controls are unfamiliar. For a reference-based action, pass the latest `snapshot_id` and `ref` to `click`, `set_text`, or `scroll`. `screenshot` is a separate, macOS-only window capture tool that requires a `--screenshot` lease.

For tests and release gates, see [Verification](docs/verification.md).
