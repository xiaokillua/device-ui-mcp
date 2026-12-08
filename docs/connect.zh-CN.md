# 连接 Device UI MCP

[English Connection Guide](connect.md) · [兼容表](compatibility.md) · [安全说明](../SECURITY.md)

先在运行 Agent 的电脑接入本地 MCP。需要连接其他电脑时，再在目标设备所在的电脑配置私网配对，Agent 仍使用同一个本地 MCP。

## 1. 用本地演示确认连接

从[预览版下载页](https://github.com/xiaokillua/device-ui-mcp/releases/tag/v0.1.0-beta.1)下载一个程序和 `SHA256SUMS`。按**运行 Agent 的电脑**选择：Mac 选 `darwin`，其余选 `linux` 或 `windows`；Apple 芯片或 ARM64 选 `arm64`，Intel/AMD x64 选 `amd64`。例如在 Mac 上用 `shasum -a 256 device-ui-mcp-darwin-arm64`、Linux 用 `sha256sum device-ui-mcp-linux-amd64`、Windows PowerShell 用 `Get-FileHash .\device-ui-mcp-windows-amd64.exe -Algorithm SHA256`，与原文件名对应的完整摘要比对。摘要用于发现下载损坏或选错文件；预览版二进制未签名，也未做 Apple 公证。

核对后将程序命名为 `device-ui-mcp`（Windows：`device-ui-mcp.exe`），Mac/Linux 还需运行 `chmod u+x device-ui-mcp`。将程序放在 PATH 中，或用绝对路径代替后续命令中的程序名。若从源码安装，则用 Go 1.26.11 或更新版本在项目目录运行 `go install ./cmd/device-ui-mcp`。

```sh
device-ui-mcp init --demo
device-ui-mcp doctor --device demo
```

`init --demo` 只需运行一次，创建一个合成表单测试配置。已有配置时，可设置独立的绝对路径 `DEVICE_UI_MCP_HOME`。实际安装位置以 `go env GOBIN` 为准。为空时，到 `go env GOPATH` 返回的第一个目录下找 `bin`。

| Agent | 注册 | 检查 |
| --- | --- | --- |
| Codex | `codex mcp add device-ui -- device-ui-mcp serve` | `codex mcp get device-ui`，然后在新会话发一次只读调用。 |
| Claude Code | `claude mcp add --transport stdio device-ui -- device-ui-mcp serve` | `claude mcp list` |
| OpenClaw | `openclaw mcp add device-ui --command device-ui-mcp --arg serve` | `openclaw mcp doctor device-ui --probe` |
| Hermes | 按下方示例编辑 `config.yaml`。 | `hermes mcp test device-ui` |

```yaml
mcp_servers:
  device-ui:
    command: '/absolute/path/to/device-ui-mcp'
    args: ['serve']
```

Agent 找不到命令时，将可执行文件改成完整路径。Windows 使用 `device-ui-mcp.exe` 的路径。使用独立配置目录时，确保 Agent 启动的 MCP 和你在终端运行的 CLI 都使用同一个 `DEVICE_UI_MCP_HOME`。可参考英文版的 [环境变量设置](connect.md#1-verify-the-local-connection)。

重启或重新加载 Agent，请它调用 `list_devices`，再用 `find_element` 查找 `demo` 设备、`records` 应用的 `Save` 按钮。体验写入时，先在自己的终端运行 `device-ui-mcp grant --device demo --app records --control --minutes 10`，再让 Agent 用 `set_element_text` 填写、用 `click_element` 保存，最后用 `wait_for` 核对提示。[查看完整工具参数](../README.zh-CN.md#按名称操作)。

**怎样判断真的接通了？** 在全新的演示配置里，按顺序检查：

| 操作 | 实测结果 |
| --- | --- |
| 运行 `doctor --device demo` | 显示 `MCP handshake and discovery OK (12 tools)` 和 `demo: ready`。 |
| 告诉 Agent：「在 demo/records 找到 Save 按钮，不要点击。」 | `find_element` 返回 `unique`，类型是 `button`，名称是 `Save`。 |
| 未授权时让它点击 | 返回 `permission_denied`，不会执行点击。 |
| 授权后告诉 Agent：「把 Record 填成 Release checklist，点一次 Save，核对保存结果。」 | 写入工具返回 `accepted: true`；用 `wait_for` 等待 `Saved: Release checklist`，返回 `matched: true`。不需要截图。 |
| 运行 `device-ui-mcp lock --device demo` 后再点 | 再次返回 `permission_denied`。要重新演示，先解锁，再授权。 |

以上完整流程已通过 Codex App Server 验证。Hermes 实际发现 12 个工具；Claude Code 和 OpenClaw 各自将演示设备结果返回给本地测试模型。客户端接通不代表所有真机都已验证。[查看 macOS 实录](../README.zh-CN.md#实际演示)或[分平台验证情况](compatibility.md)。

如果 Device UI MCP 帮到了你，可以在 [Ko-fi 提供一次性赞助](https://ko-fi.com/templatepilotco/?hidefeed=true&widget=true&embed=true)，支持项目维护。

## 2. 接入电脑和 USB 设备

`grant` 默认使用 `--client local`。同一系统账号、同一配置目录下的 Codex、Claude Code、Hermes、OpenClaw 和其他本地 Agent 共用该设备、应用和有效期内的控制或截图授权，不按 Agent 或对话区分。独立配置目录可防误用；需要真正的权限隔离时，用不同系统账号。远程配对客户端则按各自的客户端 ID 授权。

用 `device-ui-mcp init` 创建配置，下一步在它打印的 `config.json` 中添加目标设备。按[示例配置](../examples/config.json)只复制你需要的一段，填入应用白名单，再重启 MCP。

- **Mac、Windows、Linux** 安装 [agent-desktop 1.4.0](https://github.com/vercel-labs/agent-desktop/releases/tag/v1.4.0) 对应系统的二进制和配套文件。填写驱动绝对路径和 `agent-desktop list-apps` 显示的准确应用名。设备须保持图形会话已登录、已解锁，目标窗口置于前台。Mac 还需给驱动辅助功能权限。
- **Android** 安装 Android SDK、Appium 和 UiAutomator2。通过 USB 接入，在手机上确认调试授权。用 `adb devices -l` 取得设备编号，目标应用填写包名。
- **iPhone、iPad** 用装有 Xcode 的 Mac 运行 Appium XCUITest。填写模拟器或真机 UDID 和已安装应用的 Bundle ID。真机还需确认信任、开启开发者模式并完成 [WebDriverAgent 配置](https://appium.github.io/appium-xcuitest-driver/latest/device-preparation/#real-devices)。

Appium 只监听回环地址，例如 `appium --address 127.0.0.1 --port 4723`，配置的 `endpoint` 是 `http://127.0.0.1:4723`。先领取指定应用的短时控制授权，再让 Agent 调用一次 `open_app` 建立测试会话。随后用 `snapshot` 验证设备与应用接通。

## 3. 私网配对

两端使用私有网络或 VPN，防火墙只给控制端开放所需端口。先在目标设备所在电脑配置应用，在该电脑运行以下命令并保持第二条命令运行。这里的 IP 仅示例。

```sh
device-ui-mcp invite --device desktop --bind 100.64.1.30:7463
device-ui-mcp host --bind 100.64.1.30:7463
```

通过独立可信渠道确认设备上的证书指纹。控制端在隐藏输入提示里粘贴邀请码，邀请码五分钟有效且只能用一次。

```sh
device-ui-mcp pair --fingerprint 已核对的指纹
device-ui-mcp doctor --paired --device desktop
```

密钥留在控制电脑的系统凭据库。配对后 Agent 可以用 `list_devices` 查看设备。需要控制时，用配对成功显示的客户端 ID 在设备端授权：

```sh
device-ui-mcp grant --device desktop --app calculator --client CLIENT_ID --control --minutes 10
```

需要立即暂停设备访问时，在设备端运行 `device-ui-mcp lock --device desktop`。用 `unlock` 恢复读取，再重新签发控制授权。用 `revoke --client CLIENT_ID` 切断单个客户端，控制端可用 `forget --device desktop` 删除保存的连接。

配对失败先检查地址、防火墙和指纹。证书过期时，重新创建邀请码、重启目标端的 `host`，然后在控制端移除旧连接并重新配对。遇到过期控件引用就重新读取。若收到 `outcome_unknown`，点击或写入可能已生效，不要自动重发；重连后先检查结果，界面无法判断时请用户确认。再次调用会被视为新的操作。

如果报 `ambiguous_element`，表示有多个控件名称和类型完全一样，操作没有执行。请核对候选；如果无法区分，请先确认要操作哪一个。

如果报 `action_not_delivered` 并带有 `control bounds unavailable`，表示驱动无法验证控件的可见范围，未执行操作。确认窗口在前台、控件可见并重新读取一次；若仍报错，该应用先用只读模式。在 Ubuntu 24.04.5 X11 上已复现 GTK4 测试窗口的问题。要验证写入链路，可以用已通过测试的 [GTK3 测试窗口](verification.md#ubuntu-native-fixture)或内置演示。
