# Device Compatibility / 设备兼容表

Development status as of 2026-12-03. A build verifies compilation. A protocol test verifies the adapter against a simulated driver. Neither certifies hardware or access to a particular app.

| Target / 设备 | Backend / 接入 | Evidence / 验证 |
| --- | --- | --- |
| macOS 26, Apple Silicon | AX via agent-desktop | macOS 26.1 native fixture passed both reference-based and label/role actions, read-back, and separately authorized window capture. |
| macOS Intel | Same backend | Cross-build completed. Requires an Intel driver build and native session test. |
| Windows 11 Home (Chinese edition), x64, build 26300 | UI Automation via agent-desktop | [Local WinForms check](verification.md#local-windows-desktop): the native x64 CLI and driver passed text entry, one Save and exact read-back after the operator focused the window. |
| Windows 11 Enterprise ARM64 | Same backend | On the [hosted ARM64 runner](https://github.com/xiaokillua/device-ui-mcp/actions/runs/46876553707/job/143444175467) the fixture window was listed, but focus was not confirmed and MCP refused before filling. |
| Windows Server 2025 Datacenter x64, build 26100 | Same backend | [Interactive hosted VM](https://github.com/xiaokillua/device-ui-mcp/actions/runs/46893354388/job/143503078756): native x64 CLI, driver and WinForms fixture passed fill, one Save and read-back. On [Windows 11 ARM64 running those x64 binaries](https://github.com/xiaokillua/device-ui-mcp/actions/runs/46893354388/job/143503079408), focus could not be confirmed. Neither run tested an x64 Windows 11 OS. |
| Ubuntu 24.04.5, ARM64 | AT-SPI via agent-desktop | Xfce/X11 VM: GTK3 passed reference-based and label/role actions and read-back. The GTK4 fixture was readable, but the driver could not verify text-field bounds and refused to write. |
| Ubuntu 26.04, Debian 13, CentOS Stream 9 / 10 | Same backend | Linux x64/ARM64 cross-builds completed. Per-distro graphical tests and Wayland remain pending. |
| Fedora, RHEL, Rocky, AlmaLinux, Mint, openSUSE, Arch, NixOS | Same backend | Candidate with compatible AT-SPI, desktop session, and driver binary. |
| Raspberry Pi OS (64-bit), SteamOS desktop mode | Same backend | Candidate. Confirm architecture, desktop session and UI coverage on hardware. |
| Android phone (physical, Android 11/API 30) and Android 15/API 35 ARM64 emulators | Appium UiAutomator2 with authorized ADB | [USB phone and Pixel Tablet emulator](verification.md#android-on-usb): native text entry, exactly one Save, read-back and stale-control rejection passed. The API 35 phone emulator was previously tested. Physical tablets, foldables and other OS versions remain unverified. |
| iPhone simulator | XCUITest via Appium on macOS | [iPhone 17, iOS 26.5](https://github.com/xiaokillua/device-ui-mcp/actions/runs/46876839145/job/143445143742): native UIKit entry, one Save, exact saved-label and count read-back passed over MCP stdio. |
| iPad (A16) simulator | Same adapter | [ARM64-hosted run on iPadOS 26.5](https://github.com/xiaokillua/device-ui-mcp/actions/runs/46893320673/job/143502963132): opened and read the initial form; text entry returned `outcome_unknown`, so the test did not send Save. The [Intel job](https://github.com/xiaokillua/device-ui-mcp/actions/runs/46899311088/job/143524216916) reached its time limit without a verified save. |
| Physical iPad, iPadOS 27.2.1 | Same adapter over USB | [Local hardware test](verification.md#ipad-on-usb): signed UIKit form, exact text entry, one Save and read-back passed. |
| Physical iPhone, iOS 26.6.1 | Same adapter over USB | [Local hardware test](verification.md#iphone-on-usb): with Records reopened in the foreground, text entry, one Save and read-back passed. An earlier foreground refusal dispatched no click. |
| Android TV, Google TV, Android-based Fire TV, Wear OS | Android adapter | Experimental. Requires supported debug connectivity and usable app accessibility. TV focus and wear-specific input are unverified. |
| Apple TV | XCUITest adapter, `tvos` | Simulated transport covered tvOS capabilities and scoped actions. Experimental; TV remote focus and physical hardware remain unverified. |
| Chromebook / ChromeOS Flex | Linux container apps where available | Limited candidate. ChromeOS system UI is outside the container. |
| HarmonyOS, watchOS, visionOS, Vega OS, Tizen, webOS, consoles | Vendor-specific dev or test interfaces | No release claim. Separate platform work required. |
| Headless servers, routers, NAS, embedded devices | No interactive UI | Use their application API or service-specific tools. |

Known operation limits: Linux desktop scroll is disabled in the headless driver mode. Linux controls may be readable but unactionable when the driver cannot verify their bounds. Screenshots require a dedicated lease and a native window-isolation path, currently limited to macOS. Watch, TV, and mobile system controls vary by platform. Password fields, security surfaces, and ambiguous selectors are excluded.

References: [agent-desktop platform notes](https://agent-browser.dev/desktop/platforms/linux), [Appium Android](https://github.com/appium/appium-uiautomator2-driver), [Appium Apple](https://appium.github.io/appium-xcuitest-driver/latest/), [ChromeOS Linux environment](https://support.google.com/chromebook/answer/9145439), [Fire TV devices](https://developer.amazon.com/docs/device-specs/identify-fire-tv-devices.html).
