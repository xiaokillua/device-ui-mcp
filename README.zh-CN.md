# Device UI MCP

**[English Connection Guide](docs/connect.md)** · [中文连接教程](docs/connect.zh-CN.md) · [English README](README.md) · [兼容表](docs/compatibility.md) · [安全模型](SECURITY.md)

让一个 AI 使用同一套工具读取和操作已授权的电脑、手机和平板应用。它优先读取按钮、输入框和状态等结构化控件，操作后可再次读取界面来验证结果。

**公开测试版：**[下载 v0.1.0-beta.1](https://github.com/xiaokillua/device-ui-mcp/releases/tag/v0.1.0-beta.1)，也可以从源码安装。先试用[免驱动演示](#首次连接)，再决定是否授权真实应用。下载文件附 SHA-256 校验值，没有发布者签名。

如果这个工具对你有帮助，欢迎[在 Ko-fi 一次性赞助项目维护](https://ko-fi.com/templatepilotco/?hidefeed=true&widget=true&embed=true)。

## 原生表单实测

MCP 在 Windows 11 x64、Android 手机、iPhone 和 iPad 真机的测试表单上完成了填写、保存和读回，保存次数均从 0 变为 1。[Apple 芯片 Mac 与 Ubuntu X11/GTK3 的测试表单](docs/verification.md)也验证了文字读回。这些结果针对实际测过的设备和应用，不代表同系统的所有应用。

<details>
<summary>查看设备版本、读回文字和未通过的测试</summary>

| 测试环境 | 实际结果 |
| --- | --- |
| [Windows 11 家庭中文版，构建 26300，原生 x64](docs/verification.md#local-windows-desktop) | **手动聚焦后通过。** 测试者点标题栏使窗口置前；MCP 填入 `Native 1c9edaab`，点击一次保存，从界面读回 `Saved: Native 1c9edaab` 和 `Saves: 1`。 |
| [USB 连接的 iPhone 真机，iOS 26.6.1](docs/verification.md#iphone-on-usb) | **手动重新打开 Records 后通过。** MCP 填写空输入框，点击一次保存，从界面读回 `Saved: Native 7c9b5a50` 和 `Saves: 1`。第一次尝试因无法确认表单位于前台，在点击前停止。 |
| [USB 连接的 iPad 真机，iPadOS 27.2.1](docs/verification.md#ipad-on-usb) | **通过。** 初始显示 `Saves: 0`。MCP 填入 `Native 869ab322`，点一次保存，再从应用界面读回 `Saved: Native 869ab322` 和 `Saves: 1`。 |
| [USB 连接的 Android 11 真机，API 30、ARM64](docs/verification.md#android-on-usb) | **通过。** 从界面读回 `Saved: Native 49e320f7` 和 `Saves: 1`。另一次测试中，刷新后对旧控件引用的操作被拒绝。只测试了一台手机，不代表所有机型。 |
| [Pixel Tablet 平板模拟器，Android 15 / API 35](docs/verification.md#android-on-usb) | **测试表单位于前台时通过。** 读回 `Saved: Native 67aa78fc` 和 `Saves: 1`。这不是平板真机。 |
| [Windows Server 2025 Datacenter x64，构建 26100](https://github.com/xiaokillua/device-ui-mcp/actions/runs/46893354388/job/143503078756) | **通过。** 原生 x64 程序和驱动在 WinForms 表单填写、保存，并读回 `Saved: Native ce2888db` 和 `Saves: 1`。这是 Server 桌面，不是 Windows 11 x64。 |
| [iPhone 17 模拟器，iOS 26.5](https://github.com/xiaokillua/device-ui-mcp/actions/runs/46876839145/job/143445143742) | **通过。** MCP 在 UIKit 输入框填入 `Native cdfb0210`，点击一次 Save，再从界面读回 `Saved: Native cdfb0210` 和 `Saves: 1`。授权前和锁定后的点击均被拒绝。这是模拟器，不是 iPhone 真机。 |
| iPad (A16) 模拟器 | **未验证保存成功。** [ARM64 环境，iPadOS 26.5](https://github.com/xiaokillua/device-ui-mcp/actions/runs/46893320673/job/143502963132) 读到了 `Ready` 和 `Saves: 0`，但填写操作未收到确认（`outcome_unknown`）。测试没有重复输入，也没有点击保存。[另一次 Intel 测试](https://github.com/xiaokillua/device-ui-mcp/actions/runs/46899311088/job/143524216916) 达到时限，没有验证保存。 |
| [Windows 11 Enterprise ARM64，构建 26200](https://github.com/xiaokillua/device-ui-mcp/actions/runs/46876553707/job/143444175467) | **在填写前被阻止。** 驱动找到 WinForms 窗口，但无法确认它位于前台。MCP 返回 `app_not_focused`。这台运行器没有验证成功填写、点击保存或读回结果。 |
| [Windows 11 ARM64，以仿真方式运行 x64 程序、驱动和表单](https://github.com/xiaokillua/device-ui-mcp/actions/runs/46893354388/job/143503079408) | **在填写前被阻止。** x64 进程成功启动，但未通过同一项窗口前台检查，未验证保存。 |

</details>

### 测试版边界

- **试过但未通过：** 托管 Windows 11 ARM64 未能确认窗口在前台；iPad 模拟器未验证保存；Ubuntu GTK4 可读取表单，但拒绝输入文字。
- **没有原生界面通过记录：** Intel Mac、Wayland、Ubuntu 26.04、Debian、CentOS 和其他未列出的 Linux 桌面；Android 平板真机、折叠屏、电视、手表。能下载对应二进制或模拟器通过，不等于真机通过。
- **配对和客户端：** 私网 TLS 测过 Mac 与 Ubuntu 虚拟机，未测两台独立实体电脑。Codex 跑过演示表单写入；Hermes、Claude Code、OpenClaw 有工具发现或读取记录，没有同等的完整写入实测。没有截图对照性能数据，也不宣称通过独立安全审计。
- **不在本版范围：** ChromeOS 系统界面、watchOS、visionOS、HarmonyOS、Tizen、webOS 和游戏主机。原生窗口截图仅支持 macOS。详见[设备兼容表](docs/compatibility.md)。

## 实际演示

![macOS 测试窗口实录：Device UI MCP 读取输入框，填写 Release checklist，保存后核对结果。](docs/assets/device-ui-demo.gif)

演示使用真实的 macOS 测试窗口。MCP 按名称和类型找到保存按钮、填写输入框、点击保存，并用 `wait_for` 核对结果。截图另外采集，仅用于展示。

<details>
<summary>查看保存成功的效果图</summary>

![MCP 验证后，测试窗口显示 Saved: Release checklist。](docs/assets/device-ui-result.png)

</details>

## 首次连接

按**运行 Agent 的电脑**选择预览版文件，核对 SHA-256 后命名为 `device-ui-mcp`（Windows：`device-ui-mcp.exe`）。[连接教程](docs/connect.zh-CN.md#1-用本地演示确认连接)列出了安装和验收步骤。也可用 Go 1.26.11 或更新版本在源码目录运行 `go install ./cmd/device-ui-mcp` 安装。命令在 PATH 中后执行：

```sh
device-ui-mcp init --demo
device-ui-mcp doctor --device demo
```

先用合成的 Test Records 应用测试，无需安装设备驱动。Agent 找不到命令时，在配置里填完整路径。

```sh
codex mcp add device-ui -- device-ui-mcp serve
claude mcp add --transport stdio device-ui -- device-ui-mcp serve
openclaw mcp add device-ui --command device-ui-mcp --arg serve
openclaw mcp doctor device-ui --probe
```

Hermes 在 `config.yaml` 中添加：

```yaml
mcp_servers:
  device-ui:
    command: /absolute/path/to/device-ui-mcp
    args: ["serve"]
```

重启或刷新 Agent，请它列出设备，再用 `find_element` 找到 `demo` 设备、`records` 应用里的 Save 按钮。要体验填写和保存，在你的终端授予十分钟控制，再让 Agent [按名称操作](#按名称操作)。

```sh
device-ui-mcp grant --device demo --app records --control --minutes 10
```

默认授权给 `local`，不是只给当前 Agent。同一系统账号、同一配置目录下的 Codex、Claude Code、Hermes、OpenClaw 及其他本地 MCP 客户端，都能在有效期内对指定设备和应用使用该授权。远程配对客户端有各自的 ID。

## 接入真实设备

`init` 会显示配置文件路径。需要独立配置目录时，在 CLI 和 Agent 启动环境中设置同一个绝对路径 `DEVICE_UI_MCP_HOME`。参考[配置示例](examples/config.json)，只添加要授权的应用，然后重启 MCP。

- **Mac、Windows、Linux** 安装 [agent-desktop](https://github.com/vercel-labs/agent-desktop) 1.4.0，在配置中填驱动绝对路径与 `agent-desktop list-apps` 显示的准确应用名。桌面必须已登录且解锁。Mac 需要辅助功能授权，Linux 需要 AT-SPI 和可识别的活动图形会话。
- **Android** 安装 Android SDK Platform Tools、Appium 和 UiAutomator2。用 USB 连接并在设备上确认调试，配置 ADB 显示的设备编号。Appium 只绑定本机回环地址。
- **iPhone、iPad** 用装有完整 Xcode 的 Mac 上的 Appium XCUITest。真机先确认信任、开启开发者模式及完成 WebDriverAgent 签名。多设备并行时，为各设备配置独立的 WDA 本地端口。

例如用 `appium --address 127.0.0.1 --port 4723` 启动驱动。首次连接手机后，需要有控制授权并调用一次 `open_app` 才建立测试会话，然后可以读取界面。应用需要预先安装。

## 私网密钥配对

在你自己的私有 VPN 或可信私网内使用。设备防火墙只放行控制端，以下地址仅为示例。在被控电脑运行：

```sh
device-ui-mcp invite --bind 100.64.1.30:7463 --device desktop
device-ui-mcp host --bind 100.64.1.30:7463
```

通过独立可信渠道确认设备证书指纹，然后在控制电脑运行以下命令，在隐藏输入提示中粘贴一次性邀请码：

```sh
device-ui-mcp pair --fingerprint 已核对的证书指纹
device-ui-mcp doctor --paired --device desktop
```

正式密钥存到系统凭据库，由本地 MCP 读取。Agent 仍使用之前的 `stdio` 配置。要开启控制，在设备电脑上用配对成功时显示的客户端 ID 授权：

`device-ui-mcp grant --device desktop --app calculator --client CLIENT_ID --control --minutes 10`

`device-ui-mcp lock --device desktop` 暂停该设备的 MCP 访问并使现有授权失效。在设备端运行 `device-ui-mcp unlock --device desktop` 可恢复只读访问并重新签发短时授权。用 `device-ui-mcp revoke --client CLIENT_ID` 切断单个配对客户端的访问。停止设备端 `host` 会中止该进程的所有远程连接。Google 登录是后续选项，当前通过逐设备密钥配对。

## 按名称操作

已知道控件的确切名称和类型时，可以直接调用：

| MCP 工具 | Test Records 示例参数 |
| --- | --- |
| `find_element` | `{"device_id":"demo","app_id":"records","role":"button","label":"Save"}` |
| `set_element_text` | `{"device_id":"demo","app_id":"records","role":"textfield","label":"Record","text":"Release checklist"}` |
| `click_element` | `{"device_id":"demo","app_id":"records","role":"button","label":"Save"}` |
| `wait_for` | `{"device_id":"demo","app_id":"records","label":"Saved: Release checklist"}` |

填写和点击仍需要控制授权。名称与类型按应用提供的内容精确匹配，区分大小写；多个匹配时只返回候选，不会执行操作。用 `wait_for` 确认应用实际进入了预期状态。

不熟悉界面时，可用 `snapshot` 探索，再用最新的 `snapshot_id` 和 `ref` 操作。截图需要单独授权，目前只支持 macOS 窗口。安全边界见[安全模型](SECURITY.md)，实测范围见[验证说明](docs/verification.md)。
