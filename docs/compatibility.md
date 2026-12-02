# Device Compatibility / 设备兼容表

Development status as of 2026-12-02. A build verifies compilation. A protocol test verifies the adapter against a simulated driver. Neither certifies hardware or access to a particular app.

| Target / 设备 | Backend / 接入 | Evidence / 验证 |
| --- | --- | --- |
| macOS 26, Apple Silicon | AX via agent-desktop | macOS 26.1 native fixture passed both reference-based and label/role actions, read-back, and separately authorized window capture. |
| macOS Intel | Same backend | Cross-build completed. Requires an Intel driver build and native session test. |
| Windows 11, x64 / ARM64 | UI Automation via agent-desktop | Both binaries build. On [hosted Windows 11 Enterprise ARM64](https://github.com/xiaokillua/device-ui-mcp/actions/runs/46876553707/job/143444175467) the fixture window was listed, but focus was not confirmed and MCP refused before filling. No native save/read-back result on ARM64 or x64 yet. |
| Windows Server with Desktop Experience | Same backend | Candidate, requires an active interactive desktop. |
| Ubuntu 24.04.5, ARM64 | AT-SPI via agent-desktop | Xfce/X11 VM: GTK3 passed reference-based and label/role actions and read-back. The GTK4 fixture was readable, but the driver could not verify text-field bounds and refused to write. |
| Ubuntu 26.04, Debian 13, CentOS Stream 9 / 10 | Same backend | Linux x64/ARM64 cross-builds completed. Per-distro graphical tests and Wayland remain pending. |
| Fedora, RHEL, Rocky, AlmaLinux, Mint, openSUSE, Arch, NixOS | Same backend | Candidate with compatible AT-SPI, desktop session, and driver binary. |
| Raspberry Pi OS (64-bit), SteamOS desktop mode | Same backend | Candidate. Confirm architecture, desktop session and UI coverage on hardware. |
| Android phones, tablets, foldables and emulators | Appium UiAutomator2 with authorized ADB | Android 15 / API 35 ARM64 emulator with a native test APK: text entry, Save, read-back and refusal of a recycled button passed. Physical phones and other device profiles remain unverified. |
| iPhone simulator | XCUITest via Appium on macOS | [iPhone 17, iOS 26.5](https://github.com/xiaokillua/device-ui-mcp/actions/runs/46876839145/job/143445143742): native UIKit entry, one Save, exact saved-label and count read-back passed over MCP stdio. |
| Physical iPhone / iPad; iPad simulator | Same adapter | No native-form run yet. Protocol tests do not verify these targets or real-device signing. |
| Android TV, Google TV, Android-based Fire TV, Wear OS | Android adapter | Experimental. Requires supported debug connectivity and usable app accessibility. TV focus and wear-specific input are unverified. |
| Apple TV | XCUITest adapter, `tvos` | Simulated transport covered tvOS capabilities and scoped actions. Experimental; TV remote focus and physical hardware remain unverified. |
| Chromebook / ChromeOS Flex | Linux container apps where available | Limited candidate. ChromeOS system UI is outside the container. |
| HarmonyOS, watchOS, visionOS, Vega OS, Tizen, webOS, consoles | Vendor-specific dev or test interfaces | No release claim. Separate platform work required. |
| Headless servers, routers, NAS, embedded devices | No interactive UI | Use their application API or service-specific tools. |

Known operation limits: Linux desktop scroll is disabled in the headless driver mode. Linux controls may be readable but unactionable when the driver cannot verify their bounds. Screenshots require a dedicated lease and a native window-isolation path, currently limited to macOS. Watch, TV, and mobile system controls vary by platform. Password fields, security surfaces, and ambiguous selectors are excluded.

References: [agent-desktop platform notes](https://agent-browser.dev/desktop/platforms/linux), [Appium Android](https://github.com/appium/appium-uiautomator2-driver), [Appium Apple](https://appium.github.io/appium-xcuitest-driver/latest/), [ChromeOS Linux environment](https://support.google.com/chromebook/answer/9145439), [Fire TV devices](https://developer.amazon.com/docs/device-specs/identify-fire-tv-devices.html).
