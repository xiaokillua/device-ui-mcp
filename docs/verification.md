# Verification / 验证

## Automated Checks

```sh
go test -race ./...
go vet ./...
go build ./...
```

The suite exercises MCP discovery, reference-based actions, exact label/role actions, read-back, and read-only defaults. It rejects duplicate names, missing or disabled controls, protected fields, stale refs, a changed view and revoked access before dispatch. Simulated Appium tests cover Android, iOS/iPadOS and tvOS, including foreground checks, the Android element's owning package, Apple bundle IDs and expired sessions. The pairing tests cover expiring host identities and one-time redemption.

For the opt-in TLS test, set `DEVICE_UI_TEST_PRIVATE_IP` to the current machine's assigned private IP and run `go test ./internal/protocol -run TestPrivateTLSAndMultiDeviceMCP -v`. This briefly opens an ephemeral private listener against a synthetic fixture using test-only credentials. It checks both local and paired device routing and rejects a reused invite, a changed certificate and revoked access. Add `DEVICE_UI_TEST_REAL_KEYRING=1` to use the real OS credential store for the test. The test removes the generated key after execution.

## macOS Native Fixture

With Swift command line tools and agent-desktop already installed and authorized:

```sh
fixture_dir="$(mktemp -d)/Device UI MCP Fixture.app"
mkdir -p "$fixture_dir/Contents/MacOS"
cp examples/mac-fixture/Info.plist "$fixture_dir/Contents/"
xcrun swiftc examples/mac-fixture/main.swift -o "$fixture_dir/Contents/MacOS/Fixture"
open -a "$fixture_dir"
DEVICE_UI_TEST_DESKTOP="$(command -v agent-desktop)" go test ./internal/protocol -run TestNativeMacFixture -v -count=1
```

Leave the fixture in the foreground during the test. It exercises both the snapshot-reference and exact label/role workflows, then verifies the result. Neither workflow needs a screenshot. Set `DEVICE_UI_TEST_SCREENSHOT=1` with macOS Screen Recording permission to separately verify that capture fails without its own grant and returns an isolated PNG after approval.

To recreate the [README demo](../README.md#see-it-in-action), relaunch the fixture with an empty Record field, then save three window screenshots using the separate screenshot permission. The renderer requires Python with Pillow and the macOS system fonts:

```sh
frames="$(mktemp -d)"
DEVICE_UI_TEST_DEMO_FRAMES="$frames" \
DEVICE_UI_TEST_DESKTOP="$(command -v agent-desktop)" \
go test ./internal/protocol -run '^TestNativeMacFixture$' -v -count=1
python3 examples/mac-fixture/render-demo.py "$frames" docs/assets
```

## Ubuntu Native Fixture

In an active X11 window-manager session with Python GI, GTK3 and AT-SPI installed, launch the fixture with `python3 examples/linux-fixture/fixture.py`. Use `agent-desktop list-windows` to find the fixture's exact `app_name`, and keep its window focused.

```sh
DEVICE_UI_TEST_LINUX_DESKTOP="$(command -v agent-desktop)" \
DEVICE_UI_TEST_LINUX_APP='<fixture app_name>' \
go test ./internal/protocol -run '^TestNativeLinuxFixture$' -v -count=1
```

On Ubuntu 24.04.5 ARM64 in a Lima Xfce/X11 guest, agent-desktop 1.4.0 passed the GTK3 fixture with both workflows. Launching with `DEVICE_UI_TEST_GTK=4.0` reproduced a preflight rejection with the new label/role tool: the driver reported `visible: unknown (bounds unavailable)` and `not_delivered`. Set `DEVICE_UI_TEST_LINUX_EXPECT_NO_BOUNDS=1` for the test command above to verify that specific refusal in the affected environment. It is not a GTK4 write-success test. The driver does not fall back to coordinate input when bounds are unavailable.

macOS-to-Ubuntu private TLS also passed with the synthetic device and real macOS Keychain. After pausing the Ubuntu host, the controller reported that the device was unavailable.

## Builds And Client Checks

### Hosted native form test

The [native-form workflow](https://github.com/xiaokillua/device-ui-mcp/actions/workflows/native-form.yml) is separate from the synthetic first-connection check. It builds the repository CLI and connects a test client over stdio to `device-ui-mcp serve`. Only a WinForms or UIKit test app is allowlisted. The harness supplies a short grant in its temporary profile; it does not test a human approving a terminal prompt.

The UI must initially show `Ready` and `Saves: 0`. The client calls `set_element_text` with a new random record, calls `click_element` once, then requires two positive `wait_for` results: the exact saved label and `Saves: 1`. The test also expects refusal before the grant and after a device lock. A failure before the last step does not establish that later steps worked. No screenshots or fixed tap coordinates are used.

To repeat, choose **Actions → Native form read-back → Run workflow** on `main`. Select `ipad` or `iphone` for an ARM64 simulator host, `ipad-intel` for an Intel host, `windows` for native ARM64 on Windows 11, or `both` for the original Windows ARM64/iPhone pair. Select `windows-x64` to test x64 processes on both Windows Server 2025 x64 and Windows 11 ARM64 (emulation), **not** Windows 11 x64. The Apple jobs use Xcode, Appium 4.0.2 and XCUITest 13.8.5 with WebDriverAgent on loopback.

On the [ARM64 iPad simulator](https://github.com/xiaokillua/device-ui-mcp/actions/runs/46893320673/job/143502963132), the initial form was readable. Appium received the text-entry request, but the driver did not confirm the outcome before its deadline. The test stopped without sending another write or clicking Save. A [second ARM64 job](https://github.com/xiaokillua/device-ui-mcp/actions/runs/46896161129/job/143513017643) never acquired a runner. In the [Intel job](https://github.com/xiaokillua/device-ui-mcp/actions/runs/46899311088/job/143524216916), WebDriverAgent became ready, but the job timed out during Go compilation before the form test started. Only the first run provides evidence about MCP actions on that iPad simulator.

For a locally operated Windows 11 desktop, run `pwsh -NoProfile -File .\examples\windows-fixture\test.ps1 -ManualFocus` from the repository root in an unlocked interactive session, with PowerShell 7.4+ and Go installed. Click only the title bar of the newly opened test form when prompted. The script detects the OS architecture and checks the matching driver digest. A hosted refusal is not a local pass.

Select `server-x64` to run only the Windows Server 2025 native form check on a release candidate. This does not rerun the local Windows 11 hardware test.

The [Verification workflow](https://github.com/xiaokillua/device-ui-mcp/actions/workflows/ci.yml) builds the CLI, initializes a new demo profile and runs the documented doctor command on Windows, macOS and Ubuntu. It checks discovery of all 12 tools and readiness of the synthetic device. This does not exercise the native GUI on those runners.

The CLI was cross-built for macOS, Linux, and Windows on both amd64 and arm64. A cross-build does not validate the system's UI backend. The initial alpha checks used native macOS Apple Silicon, Ubuntu ARM64 X11, and an Android API 35 emulator. For the subsequent Windows, Android and Apple tests, see the [native form checks](../README.md#native-form-checks) and [compatibility matrix](compatibility.md).

- In v0.1.0-alpha.1, Codex CLI App Server listed the synthetic device, found the unique Save button, and was denied before a grant. After a one-minute local grant it filled the Record field, clicked Save and verified the saved label. A click after locking the device was denied again.
- Hermes CLI discovered all 12 tools from an isolated stdio profile. An earlier run also verified a `list_devices` call through the installed Hermes runtime.
- Claude Code and OpenClaw each ran a real `list_devices` call against the alpha. An isolated loopback mock model verified the synthetic result. Exact-selector writes were not tested in those two clients.

## Release Gate

### Local Windows desktop

The operator ran the WinForms fixture on an interactive Windows 11 Home desktop (Chinese edition), build 26300. The transcript confirmed `OS architecture: X64; CLI and driver: X64; target: win11-x64` and `focused=True; activation=operator`. This was a local test, not a GitHub-hosted run. After matching `Ready` and `Saves: 0`, MCP entered the record, clicked Save and read both labels from the app:

```text
expected record: Native 1c9edaab
observed "Saved: Native 1c9edaab"
observed "Saves: 1"
--- PASS: TestHostedNativeForm (7.57s)
```

The two `permission_denied` lines are expected: the first click precedes the control grant and the last follows the lock. Neither counts as a save.

### iPhone on USB

On 2026-12-03, two attempts on the same physical iPhone (iOS 26.6.1) exercised the signed Records app. During the first attempt, the driver accepted the text but could not confirm that Records was still in the foreground. The guard returned `stale_ref`; a follow-up check identified SpringBoard as active. Appium logged zero element-click requests for that attempt.

After the operator reopened Records, the form showed `Ready`, `Saves: 0` and an empty input. MCP filled the field with `Native 7c9b5a50`. Before sending Save, the test rechecked the zero count and used a read-only Appium query to confirm the exact text in the fixture's Record field. MCP clicked Save and matched both UI labels. Appium logged exactly one element-click request, and MCP refused another click after the control grant was locked.

```text
observed "Saved: Native 7c9b5a50"
observed "Saves: 1"
```

### iPad on USB

On 2026-12-03, `TestHostedNativeForm` passed in 20.43 seconds on a physical iPad running iPadOS 27.2.1. The MCP client used stdio; Appium 4.0.2 and XCUITest 13.8.5 controlled the signed Records app over USB. The test first observed `Ready` and `Saves: 0`. It typed `Native 869ab322`, clicked Save once and matched two labels in the resulting UI:

```text
observed "Saved: Native 869ab322"
observed "Saves: 1"
```

The MCP server rejected the click before the control grant and again after the grant was locked. Neither reached the app. This local run was on one iPad, not an iPhone or a simulator. To repeat it, follow the [Apple device guide](apple-device.md).

### Android on USB

One USB-authorized physical Android 11/API 30 ARM64 phone passed the same MCP stdio checks: denied click, local fixture grant, fill, save, exact read-back (`Saved: Native 49e320f7`, `Saves: 1`) and denied click after lock. The refreshed-button regression passed separately. The APK and the three Appium helper packages absent before that test were removed afterward. No device identifiers or personal app data are included.

The Pixel Tablet API 35 emulator initially refused a read before typing. In a fresh session with the fixture in front it read back `Saved: Native 67aa78fc` and `Saves: 1`; the refresh regression also passed. This is not a physical tablet result.

To reproduce on a dedicated, unlocked phone: build the fixture as below, select the explicit authorized device with ADB, and install the APK only if the fixture package is not already installed. Bring `dev.deviceuimcp.fixture/.Records` to the foreground. Use a loopback-only Appium server with UiAutomator2 and run:

```sh
go build -o "$out/device-ui-mcp" ./cmd/device-ui-mcp
DEVICE_UI_NATIVE=android NATIVE_CLI="$out/device-ui-mcp" \
NATIVE_UDID="$DEVICE_UI_TEST_ANDROID_UDID" NATIVE_APPIUM="$DEVICE_UI_TEST_APPIUM" \
go test ./internal/protocol -run '^TestHostedNativeForm$' -v -count=1 -timeout 4m
```

Record which fixture/helper packages were present before setup. After testing, remove only packages installed for the test, stop the local server, and turn off USB debugging when no longer needed.

### Reproduce the failure-path checks

`go test ./internal/link -run TestLostToolReply -v` uses an MCP server that completes a tool call, then drops its HTTP reply. The client must send the call exactly once and report uncertain delivery for writes.

For Android, use a disposable API 35 emulator, Appium 4.0.2 and UiAutomator2 10.4.1. The fixture uses Java 17, SDK platform 35 and build-tools 35.0.0. Set `JAVA_HOME` and `ANDROID_HOME`, put their Java and Android platform tools on PATH, and start Appium on loopback. From the repository root:

```sh
out="$(mktemp -d)"
bash examples/android-fixture/build.sh "$out"
export DEVICE_UI_TEST_ANDROID_UDID='<your-test-emulator>'
export DEVICE_UI_TEST_APPIUM='http://127.0.0.1:4723'
adb -s "$DEVICE_UI_TEST_ANDROID_UDID" install "$out/fixture.apk"
adb -s "$DEVICE_UI_TEST_ANDROID_UDID" shell am force-stop dev.deviceuimcp.fixture
go test ./internal/driver -run '^TestLiveAndroidRecycledButton$' -count=1 -v
```

On December 2, 2026, this check passed three consecutive times on an Android 15 ARM64 emulator. Each run verified exactly one Save, rejected the old reference to a renamed button with the same ID, and rejected a second button whose own ID, label and role were unchanged but whose screen context had changed. It operates only on the dedicated fixture. Mobile checks and the actual tap are separate OS operations, not an atomic transaction. Changes invisible to accessibility cannot be distinguished from an identical control. Do not repeat an uncertain write automatically.

### Still unverified

Run the record workflow on the remaining Linux desktop matrix and investigate the GTK4 toolkit case on a real desktop. Android coverage includes one physical API 30 phone, not physical tablets or foldables. Run at least one paired test with two physical hosts on the private network. Record OS, device class, driver version and client version without publishing device identifiers.

For a reproducible comparison, run the same fixture ten times per mode (structured UI versus screenshot-based interaction) on identical devices and models. Record task success, duration, and screenshots per run. Publish real measurements, local packages with SHA-256 checksums, and the completed compatibility matrix with the first stable release.
