import AppKit

@MainActor
final class Fixture: NSObject, NSApplicationDelegate {
    private var window: NSWindow!
    private let entry = NSTextField()
    private let status = NSTextField(labelWithString: "Ready")

    func applicationDidFinishLaunching(_ notification: Notification) {
        window = NSWindow(
            contentRect: NSRect(x: 0, y: 0, width: 380, height: 170),
            styleMask: [.titled, .closable, .miniaturizable],
            backing: .buffered,
            defer: false
        )
        window.title = "Device UI MCP Fixture"
        entry.placeholderString = "Record"
        entry.setAccessibilityLabel("Record")
        entry.setAccessibilityIdentifier("record")
        status.setAccessibilityIdentifier("status")
        let save = NSButton(title: "Save", target: self, action: #selector(saveRecord))
        save.setAccessibilityIdentifier("save")
        let stack = NSStackView(views: [entry, save, status])
        stack.orientation = .vertical
        stack.alignment = .leading
        stack.spacing = 12
        stack.edgeInsets = NSEdgeInsets(top: 20, left: 20, bottom: 20, right: 20)
        entry.widthAnchor.constraint(equalToConstant: 300).isActive = true
        window.contentView = stack
        window.center()
        window.makeKeyAndOrderFront(nil)
        NSApp.activate(ignoringOtherApps: true)
    }

    @objc func saveRecord() {
        status.stringValue = "Saved: " + entry.stringValue
    }

    func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool { true }
}

MainActor.assumeIsolated {
    let app = NSApplication.shared
    let fixture = Fixture()
    app.setActivationPolicy(.regular)
    app.delegate = fixture
    app.run()
    withExtendedLifetime(fixture) {}
}
