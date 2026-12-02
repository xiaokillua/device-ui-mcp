# Test a physical iPhone or iPad / 测试 Apple 真机

Use a dedicated, unlocked device you own. Nothing here requires publishing your device ID, Apple account or signing keys to GitHub. A simulator app cannot be installed on a phone. The [unsigned device build](https://github.com/xiaokillua/device-ui-mcp/actions/runs/46898426945/job/143521082412) verifies compilation only.

1. Install [full Xcode compatible with your Mac](https://developer.apple.com/xcode/system-requirements/). Connect the device by USB and trust the Mac. Check it appears in Xcode's Devices and Simulators window. Where required, enable Developer Mode on the device yourself.
2. Open [Records.xcodeproj](../examples/ios-fixture/Records.xcodeproj). Under **Signing & Capabilities**, choose your own team and use a unique bundle ID ending in `.deviceuimcp.records`. Select the connected device and run the Records target. The screen must show **Ready** and **Saves: 0**.
3. Set up a [locally signed WebDriverAgent for the same device](https://appium.github.io/appium-xcuitest-driver/latest/getting-started/provisioning-profile/) and a loopback Appium/XCUITest server. Configure signing in the local driver only; never enable automatic alert acceptance or forward Appium to the internet.
4. From the repository root run the commands below. Use the exact UDID locally, not the device's name, and match the prefix to the signed fixture's identifier. Close Xcode's debugger before the test; leave the phone unlocked.

```sh
out="$(mktemp -d)"
go build -o "$out/device-ui-mcp" ./cmd/device-ui-mcp
DEVICE_UI_NATIVE=ios NATIVE_CLI="$out/device-ui-mcp" \
NATIVE_UDID='<local device UDID>' NATIVE_APPIUM=http://127.0.0.1:4723 \
NATIVE_IOS_FIXTURE_PREFIX='<your bundle ID prefix>' \
go test ./internal/protocol -run '^TestHostedNativeForm$' -v -count=1 -timeout 4m
```

For example, `com.example.qa.deviceuimcp.records` uses prefix `com.example.qa`. Report a native pass only when the log shows the saved record, `Saves: 1`, and the post-lock refusal. If a write is uncertain, inspect the test window instead of retrying it. Stop Appium and remove newly installed test apps after use.

**中文：** 使用自己的备用设备。先在兼容的完整 Xcode 中确认设备已信任、已解锁；需要开发者模式时在设备上自行开启。打开上方 Records 工程，在“签名与功能”选自己的团队，把 Bundle ID 改成唯一前缀加 `.deviceuimcp.records`，选择真机运行。确认界面显示 `Ready`、`Saves: 0`。为同一台设备配置本地签名的 WebDriverAgent，Appium 只监听本机，关闭 Xcode 调试器，然后运行上面的命令。账号、验证码、证书、设备编号都不要发到聊天或 GitHub。只有从应用界面读回本次文本和一次保存，且锁定后再次点击被拒，才能记为真机通过。测试后关闭服务并移除本次安装的测试应用。
