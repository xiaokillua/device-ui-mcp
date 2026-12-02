package driver

import (
	"errors"
	"os"
	"slices"
	"testing"

	"github.com/xiaokillua/device-ui-mcp/internal/ui"
)

// Run only against a fresh installation of examples/android-fixture.
func TestLiveAndroidRecycledButton(t *testing.T) {
	udid, endpoint := os.Getenv("DEVICE_UI_TEST_ANDROID_UDID"), os.Getenv("DEVICE_UI_TEST_APPIUM")
	if udid == "" || endpoint == "" {
		t.Skip("requires an explicit Android fixture device and loopback Appium endpoint")
	}
	m, err := NewMobile("android", endpoint, udid)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	ctx := t.Context()
	app := ui.App{ID: "records", Target: "dev.deviceuimcp.fixture"}
	engine := ui.Engine{
		Targets: map[string]*ui.Target{"android": {Apps: []ui.App{app}, Driver: m}},
		Policy:  func(ui.Principal, string, string, string) error { return nil },
	}
	call := func(name string, args ui.Args) any {
		t.Helper()
		args.Device, args.App = "android", app.ID
		result, err := engine.Call(ctx, ui.Principal{ID: "fixture"}, name, args)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return result
	}
	call("open_app", ui.Args{})
	call("set_element_text", ui.Args{Role: "textfield", Label: "Record", Text: "QA record"})
	call("click_element", ui.Args{Role: "button", Label: "Save"})
	for _, label := range []string{"Saved: QA record", "Saves: 1"} {
		if !call("wait_for", ui.Args{Label: label}).(map[string]bool)["matched"] {
			t.Fatalf("positive control: missing %q", label)
		}
	}
	view, err := m.Read(ctx, app)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(view.Nodes, func(n ui.Node) bool { return n.Role == "button" && n.Label == "Save" })
	if i < 0 {
		t.Fatal("missing original button")
	}
	old := view.Nodes[i]
	old.Surface = view.Surface
	j := slices.IndexFunc(view.Nodes, func(n ui.Node) bool { return n.Role == "button" && n.Label == "Refresh" })
	if j < 0 {
		t.Fatal("missing Refresh control")
	}
	unchanged := view.Nodes[j]
	unchanged.Surface = view.Surface
	call("click_element", ui.Args{Role: "button", Label: "Refresh"})
	refreshed, err := m.Read(ctx, app)
	if err != nil || !slices.ContainsFunc(refreshed.Nodes, func(n ui.Node) bool { return n.Label == "Archive" && n.Native == old.Native && n.Role == old.Role }) {
		t.Fatalf("fixture did not reuse the native button ID: %v", err)
	}
	if err := m.Act(ctx, app, "click", old, ""); !errors.Is(err, ui.Stale) {
		t.Fatalf("expected driver to refuse the recycled button, got %v", err)
	}
	if err := m.Act(ctx, app, "click", unchanged, ""); !errors.Is(err, ui.Stale) {
		t.Fatalf("unchanged button in a changed screen: got %v", err)
	}
	if !call("wait_for", ui.Args{Label: "Refreshed: 1"}).(map[string]bool)["matched"] {
		t.Fatal("recycled button changed the fixture")
	}
}
