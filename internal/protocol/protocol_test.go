package protocol

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/xiaokillua/device-ui-mcp/internal/driver"
	"github.com/xiaokillua/device-ui-mcp/internal/link"
	"github.com/xiaokillua/device-ui-mcp/internal/state"
	"github.com/xiaokillua/device-ui-mcp/internal/ui"
	"github.com/zalando/go-keyring"
)

func clientFor(t *testing.T, server *mcp.Server) *mcp.ClientSession {
	t.Helper()
	ctx := t.Context()
	clientTransport, serverTransport := mcp.NewInMemoryTransports()
	s, err := server.Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1.0"}, nil)
	session, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { session.Close() })
	return session
}

func toolCall(t *testing.T, c *mcp.ClientSession, tool string, args map[string]any, fail bool) *mcp.CallToolResult {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	r, err := c.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		t.Fatal(err)
	}
	if r.IsError != fail {
		t.Fatalf("%s (wanted error %t): %v", tool, fail, r.Content[0].(*mcp.TextContent).Text)
	}
	return r
}

func fixtureEngine(driver ui.Driver, target string, store state.Store) *ui.Engine {
	app := ui.App{ID: "records", Name: "Test Records", Target: target}
	return &ui.Engine{Targets: map[string]*ui.Target{"demo": {Device: ui.Device{ID: "demo", Name: "Test device"}, Apps: []ui.App{app}, Driver: driver}}, Policy: store.Policy}
}

func snapshotFor(t *testing.T, c *mcp.ClientSession) ui.View {
	r := toolCall(t, c, "snapshot", map[string]any{"device_id": "demo", "app_id": "records"}, false)
	data, err := json.Marshal(r.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	var reply struct{ Result ui.View }
	if err := json.Unmarshal(data, &reply); err != nil {
		t.Fatal(err)
	}
	if reply.Result.SnapshotID == "" {
		t.Fatal("MCP did not return a snapshot ID")
	}
	return reply.Result
}

func refFor(t *testing.T, view ui.View, action, label string) string {
	t.Helper()
	for _, n := range view.Nodes {
		if slices.Contains(n.Actions, action) && n.Label == label && n.Ref != "" {
			return n.Ref
		}
	}
	t.Fatalf("missing %s %q in %+v", action, label, view.Nodes)
	return ""
}

func fillAndSave(t *testing.T, c *mcp.ClientSession) {
	t.Helper()
	record := "Sample " + ui.RandomID(4)
	view := snapshotFor(t, c)
	toolCall(t, c, "set_text", map[string]any{"device_id": "demo", "app_id": "records", "snapshot_id": view.SnapshotID, "ref": refFor(t, view, "set_text", "Record"), "text": record}, false)
	view = snapshotFor(t, c)
	toolCall(t, c, "click", map[string]any{"device_id": "demo", "app_id": "records", "snapshot_id": view.SnapshotID, "ref": refFor(t, view, "click", "Save")}, false)
	verifySaved(t, c, record)
}

func fillByLabel(t *testing.T, c *mcp.ClientSession, capture func(string)) {
	t.Helper()
	record := "By label " + ui.RandomID(4)
	save := map[string]any{"device_id": "demo", "app_id": "records", "label": "Save", "role": "button"}
	if capture != nil {
		record = "Release checklist"
		candidate := toolCall(t, c, "find_element", save, false)
		data, _ := json.Marshal(candidate.StructuredContent)
		if !strings.Contains(string(data), `"status":"unique"`) {
			t.Fatalf("expected a unique Save button, got %s", data)
		}
		capture("01-find-element")
	}
	toolCall(t, c, "set_element_text", map[string]any{"device_id": "demo", "app_id": "records", "label": "Record", "role": "textfield", "text": record}, false)
	if capture != nil {
		capture("02-set-text")
	}
	toolCall(t, c, "click_element", save, false)
	verifySaved(t, c, record)
	if capture != nil {
		capture("03-saved")
	}
}

func verifySaved(t *testing.T, c *mcp.ClientSession, record string) {
	t.Helper()
	result := toolCall(t, c, "wait_for", map[string]any{"device_id": "demo", "app_id": "records", "label": "Saved: " + record, "timeout_ms": 6000}, false)
	data, _ := json.Marshal(result.StructuredContent)
	if string(data) != `{"result":{"matched":true}}` {
		t.Fatalf("save was not observed: %s", data)
	}
}

func TestMCPSelectors(t *testing.T) {
	store := state.Store{Dir: t.TempDir()}
	c := clientFor(t, Local(fixtureEngine(&driver.Demo{}, "fixture", store), store))
	args := map[string]any{"device_id": "demo", "app_id": "records", "label": "Save", "role": "button"}
	match := toolCall(t, c, "find_element", args, false)
	encoded, _ := json.Marshal(match.StructuredContent)
	if !strings.Contains(string(encoded), `"status":"unique"`) || !strings.Contains(string(encoded), `"snapshot_id":`) ||
		!strings.Contains(string(encoded), `"ref":"e2"`) {
		t.Fatalf("expected a scoped reference, got %s", encoded)
	}
	toolCall(t, c, "click_element", args, true)
	toolCall(t, c, "find_element", map[string]any{"device_id": "demo", "app_id": "other", "label": "Save", "role": "button"}, true)
	toolCall(t, c, "click_element", map[string]any{"device_id": "demo", "app_id": "records", "label": "Save"}, true)
	if err := store.Grant("local", "demo", "records", time.Minute, false, true); err != nil {
		t.Fatal(err)
	}
	toolCall(t, c, "click_element", args, true)
	if err := store.Grant("local", "demo", "records", time.Minute, true, false); err != nil {
		t.Fatal(err)
	}
	fillByLabel(t, c, nil)
	args["label"] = "save"
	rejected := toolCall(t, c, "click_element", args, true)
	encoded, _ = json.Marshal(rejected.StructuredContent)
	if !strings.Contains(string(encoded), `"status":"not_found"`) {
		t.Fatalf("expected case-sensitive lookup: %s", encoded)
	}
	if err := store.Lock("demo"); err != nil {
		t.Fatal(err)
	}
	toolCall(t, c, "find_element", args, true)
	toolCall(t, c, "click_element", args, true)
}

type duplicateSaveFixture struct{ driver.Demo }

func (d *duplicateSaveFixture) Read(ctx context.Context, app ui.App) (ui.View, error) {
	view, err := d.Demo.Read(ctx, app)
	view.Nodes = append(view.Nodes, ui.Node{Label: "Save", Role: "button"})
	return view, err
}

func TestMCPAmbiguousSelectorReturnsCandidatesWithoutClicking(t *testing.T) {
	store := state.Store{Dir: t.TempDir()}
	demo := &duplicateSaveFixture{Demo: driver.Demo{Text: "must stay unsaved"}}
	c := clientFor(t, Local(fixtureEngine(demo, "fixture", store), store))
	if err := store.Grant("local", "demo", "records", time.Minute, true, false); err != nil {
		t.Fatal(err)
	}
	args := map[string]any{"device_id": "demo", "app_id": "records", "label": "Save", "role": "button"}
	result := toolCall(t, c, "click_element", args, true)
	encoded, err := json.Marshal(result.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	var decoded struct{ Result ui.ElementMatches }
	if err := json.Unmarshal(encoded, &decoded); err != nil || decoded.Result.Status != "ambiguous" ||
		len(decoded.Result.Candidates) != 2 || decoded.Result.Candidates[0].Ref != "" || demo.Saved != "" {
		t.Fatalf("expected two candidates and no click, got %s", encoded)
	}
}

func TestMCPFlowAndPermissions(t *testing.T) {
	s := state.Store{Dir: t.TempDir()}
	demo := &driver.Demo{}
	e := fixtureEngine(demo, "fixture", s)
	c := clientFor(t, Local(e, s))
	tools, err := c.ListTools(t.Context(), nil)
	if err != nil || len(tools.Tools) != 12 {
		t.Fatalf("tool discovery: %+v, %v", tools, err)
	}
	view := snapshotFor(t, c)
	args := map[string]any{"device_id": "demo", "app_id": "records", "snapshot_id": view.SnapshotID, "ref": refFor(t, view, "click", "Save")}
	toolCall(t, c, "click", args, true)
	toolCall(t, c, "snapshot", map[string]any{"device_id": "demo", "app_id": "forbidden"}, true)
	toolCall(t, c, "snapshot", map[string]any{"device_id": "demo", "app_id": "records", "scope": "desktop"}, true)
	if err := s.Grant("local", "demo", "records", time.Minute, true, false); err != nil {
		t.Fatal(err)
	}
	fillAndSave(t, c)
	toolCall(t, c, "click", args, true)
	toolCall(t, c, "screenshot", map[string]any{"device_id": "demo", "app_id": "records"}, true)
	view = snapshotFor(t, c)
	if err := s.Lock("demo"); err != nil {
		t.Fatal(err)
	}
	args["snapshot_id"], args["ref"] = view.SnapshotID, refFor(t, view, "click", "Save")
	toolCall(t, c, "click", args, true)
	toolCall(t, c, "snapshot", map[string]any{"device_id": "demo", "app_id": "records"}, true)
	if err := s.Unlock("demo"); err != nil {
		t.Fatal(err)
	}
	newView := snapshotFor(t, c)
	args["snapshot_id"], args["ref"] = newView.SnapshotID, refFor(t, newView, "click", "Save")
	toolCall(t, c, "click", args, true)
}

func TestSnapshotCannotCrossClients(t *testing.T) {
	s := state.Store{Dir: t.TempDir()}
	e := fixtureEngine(&driver.Demo{}, "fixture", s)
	client, _, err := s.Register("demo")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Grant(client.ID, "demo", "records", time.Minute, true, false); err != nil {
		t.Fatal(err)
	}
	r, err := e.Call(t.Context(), ui.Principal{ID: "local"}, "snapshot", ui.Args{Device: "demo", App: "records"})
	if err != nil {
		t.Fatal(err)
	}
	view := r.(ui.View)
	_, err = e.Call(t.Context(), ui.Principal{ID: client.ID}, "click", ui.Args{Device: "demo", App: "records", Snapshot: view.SnapshotID, Ref: "e2"})
	if !errors.Is(err, ui.Stale) {
		t.Fatalf("expected stale, got %v", err)
	}
}

func TestNativeMacFixture(t *testing.T) {
	path := os.Getenv("DEVICE_UI_TEST_DESKTOP")
	if path == "" {
		t.Skip("requires a focused macOS fixture window and approved agent-desktop")
	}
	s := state.Store{Dir: t.TempDir()}
	home := t.TempDir()
	if err := os.Chmod(home, 0700); err != nil {
		t.Fatal(err)
	}
	e := fixtureEngine(driver.Desktop{Executable: path, Home: home}, "Device UI MCP Fixture", s)
	if err := s.Grant("local", "demo", "records", time.Minute, true, false); err != nil {
		t.Fatal(err)
	}
	client := clientFor(t, Local(e, s))
	frames := os.Getenv("DEVICE_UI_TEST_DEMO_FRAMES")
	var capture func(string)
	if os.Getenv("DEVICE_UI_TEST_SCREENSHOT") == "1" || frames != "" {
		args := map[string]any{"device_id": "demo", "app_id": "records"}
		toolCall(t, client, "screenshot", args, true)
		if err := s.Grant("local", "demo", "records", time.Minute, true, true); err != nil {
			t.Fatal(err)
		}
		capture = func(name string) {
			t.Helper()
			result := toolCall(t, client, "screenshot", args, false)
			img, ok := result.Content[0].(*mcp.ImageContent)
			if !ok || img.MIMEType != "image/png" || len(img.Data) < 256 {
				t.Fatal("scoped screenshot did not return a PNG")
			}
			if frames != "" {
				if err := os.WriteFile(filepath.Join(frames, name+".png"), img.Data, 0600); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	if frames == "" {
		fillAndSave(t, client)
		fillByLabel(t, client, nil)
		if capture != nil {
			capture("03-saved")
		}
	} else {
		fillByLabel(t, client, capture)
	}
}

func TestNativeLinuxFixture(t *testing.T) {
	executable := os.Getenv("DEVICE_UI_TEST_LINUX_DESKTOP")
	target := os.Getenv("DEVICE_UI_TEST_LINUX_APP")
	if executable == "" || target == "" {
		t.Skip("requires a Linux graphical session and a focused GTK fixture")
	}
	s := state.Store{Dir: t.TempDir()}
	home := t.TempDir()
	if err := os.Chmod(home, 0700); err != nil {
		t.Fatal(err)
	}
	e := fixtureEngine(driver.Desktop{Executable: executable, Home: home}, target, s)
	if err := s.Grant("local", "demo", "records", time.Minute, true, false); err != nil {
		t.Fatal(err)
	}
	client := clientFor(t, Local(e, s))
	if os.Getenv("DEVICE_UI_TEST_LINUX_EXPECT_NO_BOUNDS") == "1" {
		result := toolCall(t, client, "set_element_text", map[string]any{
			"device_id": "demo", "app_id": "records", "role": "textfield",
			"label": "Record", "text": "Must not be delivered",
		}, true)
		if got := result.Content[0].(*mcp.TextContent).Text; !strings.HasPrefix(got, "action_not_delivered:") ||
			!strings.HasSuffix(got, "; control bounds unavailable") {
			t.Fatalf("expected the missing-bounds refusal, got %q", got)
		}
		return
	}
	fillAndSave(t, client)
	fillByLabel(t, client, nil)
}

func TestPrivateTLSAndMultiDeviceMCP(t *testing.T) {
	ip := os.Getenv("DEVICE_UI_TEST_PRIVATE_IP")
	if ip == "" {
		t.Skip("requires a private IP on a local interface")
	}
	if os.Getenv("DEVICE_UI_TEST_REAL_KEYRING") != "1" {
		keyring.MockInit()
	}
	listener, err := net.Listen("tcp", net.JoinHostPort(ip, "0"))
	if err != nil {
		t.Fatal(err)
	}
	bind := listener.Addr().String()
	listener.Close()
	host := state.Store{Dir: t.TempDir()}
	controller := state.Store{Dir: t.TempDir()}
	bundle, hash, err := link.CreateInvite(host, bind, "demo")
	if err != nil {
		t.Fatal(err)
	}
	e := fixtureEngine(&driver.Demo{}, "fixture", host)
	e.Targets["another"] = &ui.Target{Device: ui.Device{ID: "another"}, Driver: &driver.Demo{}}
	ctx, cancel := context.WithCancel(t.Context())
	finished := make(chan error, 1)
	reader, writer := io.Pipe()
	go func() { finished <- link.Host(ctx, host, bind, Remote(e, host), writer); writer.Close() }()
	t.Cleanup(func() {
		cancel()
		reader.Close()
		if err := <-finished; err != nil {
			t.Error(err)
		}
	})
	b := make([]byte, 500)
	if _, err := reader.Read(b); err != nil {
		t.Fatal(err)
	}
	if _, err := link.Pair(ctx, controller, bundle, hash[:63]+"z"); err == nil {
		t.Fatal("mismatched fingerprint accepted")
	}
	p, err := link.Pair(ctx, controller, bundle, hash)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := link.Forget(controller, p.Device); err != nil {
			t.Error(err)
		}
	})
	otherBundle, _, err := link.CreateInvite(state.Store{Dir: t.TempDir()}, bind, "demo")
	if err != nil {
		t.Fatal(err)
	}
	untrusted, err := base64.RawURLEncoding.DecodeString(otherBundle)
	if err != nil {
		t.Fatal(err)
	}
	var alternate link.Invite
	if err := json.Unmarshal(untrusted, &alternate); err != nil {
		t.Fatal(err)
	}
	replaced := p
	replaced.Cert = alternate.Cert
	if _, err := replaced.Call(ctx, "list_devices", map[string]any{}); err == nil {
		t.Fatal("a different certificate for the same IP was accepted")
	}
	if _, err := link.Pair(ctx, state.Store{Dir: t.TempDir()}, bundle, hash); err == nil {
		t.Fatal("invite accepted twice")
	}
	r, err := p.Call(ctx, "list_devices", map[string]any{})
	if err != nil || r.IsError {
		t.Fatalf("remote discovery failed: %v, %v", r, err)
	}
	data, _ := json.Marshal(r.StructuredContent)
	var info struct{ Result []ui.Device }
	if json.Unmarshal(data, &info) != nil || len(info.Result) != 1 || info.Result[0].ID != "demo" || !info.Result[0].Online {
		t.Fatalf("device scope failed: %s", data)
	}
	r, err = p.Call(ctx, "list_apps", map[string]any{"device_id": "another"})
	if err != nil || !r.IsError {
		t.Fatalf("cross-device call was not rejected: %v %v", r, err)
	}
	local := fixtureEngine(&driver.Demo{}, "fixture", controller)
	local.Targets["local-fixture"] = local.Targets["demo"]
	local.Targets["local-fixture"].Device.ID = "local-fixture"
	delete(local.Targets, "demo")
	mux := clientFor(t, Local(local, controller))
	toolCall(t, mux, "snapshot", map[string]any{"device_id": "local-fixture", "app_id": "records"}, false)
	toolCall(t, mux, "open_app", map[string]any{"device_id": "demo", "app_id": "records"}, true)
	if err := host.Grant(p.Client, "demo", "records", time.Minute, true, false); err != nil {
		t.Fatal(err)
	}
	fillAndSave(t, mux)
	fillByLabel(t, mux, nil)
	if err := host.Lock(p.Device); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Status(ctx); err == nil {
		t.Fatal("a paused device should not report as healthy")
	}
	if err := host.Unlock(p.Device); err != nil {
		t.Fatal(err)
	}
	if device, err := p.Status(ctx); err != nil || !device.Online {
		t.Fatalf("unlocked device should report as online: %v", err)
	}
	if err := host.Revoke(p.Client); err != nil {
		t.Fatal(err)
	}
	toolCall(t, mux, "snapshot", map[string]any{"device_id": "demo", "app_id": "records"}, true)
}
