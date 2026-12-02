package protocol

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/xiaokillua/device-ui-mcp/internal/state"
	"github.com/xiaokillua/device-ui-mcp/internal/ui"
)

func TestHostedNativeForm(t *testing.T) {
	platform := os.Getenv("DEVICE_UI_NATIVE")
	if platform == "" {
		t.Skip("requires an explicitly selected native fixture device")
	}
	s := state.Store{Dir: t.TempDir()}
	d := state.DeviceConfig{ID: "fixture", Name: "Native form", Driver: platform}
	var target string
	switch platform {
	case "desktop":
		d.Executable, target = os.Getenv("NATIVE_DRIVER"), os.Getenv("NATIVE_APP")
	case "ios", "android":
		d.Endpoint, d.UDID, target = os.Getenv("NATIVE_APPIUM"), os.Getenv("NATIVE_UDID"), "dev.deviceuimcp.records"
		if d.Endpoint == "" {
			d.Endpoint = "http://127.0.0.1:4723"
		}
		if platform == "android" {
			target = "dev.deviceuimcp.fixture"
		} else if prefix := os.Getenv("NATIVE_IOS_FIXTURE_PREFIX"); prefix != "" {
			target = prefix + ".deviceuimcp.records"
		}
	default:
		t.Fatal("unexpected platform")
	}
	d.Apps = []ui.App{{ID: "records", Name: "Records", Target: target}}
	if err := state.Write(filepath.Join(s.Dir, "config.json"), state.Config{Devices: []state.DeviceConfig{d}}); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Getenv("NATIVE_CLI"), "serve")
	cmd.Env = append(os.Environ(), "DEVICE_UI_MCP_HOME="+s.Dir)
	session, err := mcp.NewClient(&mcp.Implementation{Name: "native-form-check", Version: "1"}, nil).Connect(t.Context(), &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	call := func(name string, params map[string]any, wantError bool) string {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 115*time.Second)
		defer cancel()
		params["device_id"], params["app_id"] = "fixture", "records"
		r, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: params})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if r.IsError {
			msg := r.Content[0].(*mcp.TextContent).Text
			if !wantError || !strings.HasPrefix(msg, "permission_denied:") {
				t.Fatalf("%s: %s", name, msg)
			}
			t.Logf("%s: permission_denied", name)
			return ""
		}
		if wantError {
			t.Fatalf("%s: expected rejection", name)
		}
		b, err := json.Marshal(r.StructuredContent)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%s: %s", name, b)
		return string(b)
	}
	save := map[string]any{"role": "button", "label": "Save"}
	call("click_element", save, true)
	// Use a temporary, app-scoped lease only inside this isolated runner.
	if err := s.Grant("local", "fixture", "records", 5*time.Minute, true, false); err != nil {
		t.Fatal(err)
	}
	if platform == "ios" || platform == "android" {
		call("open_app", map[string]any{}, false)
	}
	for _, label := range []string{"Saves: 0", "Ready"} {
		if call("wait_for", map[string]any{"label": label, "timeout_ms": 6000}, false) != `{"result":{"matched":true}}` {
			t.Fatalf("fixture did not start at %q", label)
		}
	}
	record := "Native " + ui.RandomID(4)
	t.Logf("expected record: %s", record)
	call("set_element_text", map[string]any{"role": "textfield", "label": "Record", "text": record}, false)
	call("click_element", save, false)
	for _, label := range []string{"Saved: " + record, "Saves: 1"} {
		if call("wait_for", map[string]any{"label": label, "timeout_ms": 6000}, false) != `{"result":{"matched":true}}` {
			t.Fatalf("could not read back %q", label)
		}
		t.Logf("observed %q", label)
	}
	if err := s.Lock("fixture"); err != nil {
		t.Fatal(err)
	}
	call("click_element", save, true)
}
