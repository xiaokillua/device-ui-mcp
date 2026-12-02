"""Small native GTK fixture for accessibility tests."""

import os

import gi

gtk_version = os.environ.get("DEVICE_UI_TEST_GTK", "3.0")
gi.require_version("Gtk", gtk_version)
from gi.repository import GLib, Gtk


def activate(app):
    window = Gtk.ApplicationWindow(application=app, title="Device UI MCP Fixture")
    window.set_default_size(400, 180)
    layout = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=12)
    for place in ("top", "bottom", "start", "end"):
        setattr(layout.props, f"margin_{place}", 20)
    entry = Gtk.Entry(placeholder_text="Record", hexpand=True)
    if gtk_version == "3.0":
        entry.get_accessible().set_name("Record")
    label = Gtk.Label(label="_Record", use_underline=True, xalign=0)
    label.set_mnemonic_widget(entry)
    save = Gtk.Button(label="Save")
    status = Gtk.Label(label="Ready", xalign=0)
    save.connect("clicked", lambda *_: status.set_label(f"Saved: {entry.get_text()}"))
    for widget in (label, entry, save, status):
        if gtk_version == "3.0":
            layout.pack_start(widget, False, True, 0)
        else:
            layout.append(widget)
    if gtk_version == "3.0":
        window.add(layout)
        window.show_all()
    else:
        window.set_child(layout)
    window.present()


GLib.set_application_name("Device UI MCP Fixture")
app = Gtk.Application(application_id="dev.deviceuimcp.Fixture")
app.connect("activate", activate)
app.run()
