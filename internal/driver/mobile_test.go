package driver

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/xiaokillua/device-ui-mcp/internal/ui"
)

func TestAndroidTreeDoesNotExposePasswordsOrAmbiguousElements(t *testing.T) {
	const source = `<hierarchy><node package="dev.fixture" class="android.widget.FrameLayout">
	  <node package="dev.fixture" class="android.widget.EditText" resource-id="dev.fixture:id/password" text="sensitive" password="true" enabled="true"/>
	  <node package="dev.fixture" class="android.widget.Button" resource-id="duplicate" text="First" enabled="true" clickable="true"/>
	  <node package="dev.fixture" class="android.widget.Button" resource-id="duplicate" text="Second" enabled="true" clickable="true"/>
	  <node package="other.app" class="android.widget.TextView" text="other app"/>
	</node></hierarchy>`
	nodes, err := parseView(source, "android", "dev.fixture")
	if err != nil {
		t.Fatal(err)
	}
	if len(nodes) != 4 || !nodes[1].Protected || nodes[1].Label != "" {
		t.Fatalf("unexpected tree: %+v", nodes)
	}
	for _, node := range nodes {
		if len(node.Actions) != 0 || node.Native != "" || node.Label == "other app" {
			t.Fatal("an out-of-scope or ambiguous node is actionable")
		}
	}
	_, err = parseView(strings.ReplaceAll(source, "other.app", "com.android.permissioncontroller"), "android", "dev.fixture")
	if !errors.Is(err, ui.Denied) {
		t.Fatalf("expected permission dialog to block, got %v", err)
	}
}

func TestAppiumScopedFlow(t *testing.T) {
	for _, platform := range []string{"android", "ios", "tvos"} {
		t.Run(platform, func(t *testing.T) {
			const target = "dev.fixture"
			var mu sync.Mutex
			var entered, saved string
			locked := false
			expired := false
			owner := target
			recordLabel, saveLabel := "Record", "Save"
			rebindOnClear := false
			var clicks, values int
			h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				defer mu.Unlock()
				out := func(v any) {
					if err := json.NewEncoder(w).Encode(map[string]any{"value": v}); err != nil {
						t.Error(err)
					}
				}
				if expired && strings.HasPrefix(r.URL.Path, "/session/") {
					w.WriteHeader(http.StatusNotFound)
					out(map[string]string{"error": "invalid session id"})
					return
				}
				path := strings.TrimPrefix(r.URL.Path, "/session/test-session")
				switch path {
				case "/status":
					out(map[string]bool{"ready": true})
				case "/session":
					expired = false
					var request struct {
						Capabilities struct{ AlwaysMatch map[string]any }
					}
					if json.NewDecoder(r.Body).Decode(&request) != nil ||
						request.Capabilities.AlwaysMatch["appium:udid"] != "fixture-unit-01" ||
						request.Capabilities.AlwaysMatch["appium:autoLaunch"] != false {
						t.Error("session is not bound to the test device or disables auto-launch")
					}
					wantPlatform := map[string]string{"android": "Android", "ios": "iOS", "tvos": "tvOS"}[platform]
					if request.Capabilities.AlwaysMatch["platformName"] != wantPlatform {
						t.Error("wrong Appium platformName")
					}
					out(map[string]string{"sessionId": "test-session"})
				case "":
					out(nil)
				case "/appium/device/activate_app", "/appium/device/app_state":
					var request map[string]string
					if platform != "android" || json.NewDecoder(r.Body).Decode(&request) != nil || request["appId"] != target {
						t.Error("Android app request was not scoped to the approved package")
					}
					if path == "/appium/device/app_state" {
						out(4)
					} else {
						out(nil)
					}
				case "/appium/device/is_locked":
					out(locked)
				case "/execute/sync":
					var request struct {
						Script string
						Args   []map[string]string
					}
					if !apple(platform) || json.NewDecoder(r.Body).Decode(&request) != nil {
						t.Error("expected an XCUITest command")
					}
					switch request.Script {
					case "mobile: queryAppState", "mobile: launchApp":
						if len(request.Args) != 1 || request.Args[0]["bundleId"] != target {
							t.Error("XCUITest command was not scoped to the approved bundle")
						}
						if request.Script == "mobile: queryAppState" {
							out(4)
						} else {
							out(nil)
						}
					case "mobile: isLocked":
						out(locked)
					case "mobile: activeAppInfo":
						out(map[string]string{"bundleId": target})
					default:
						t.Error("unexpected execute command")
						http.NotFound(w, r)
					}
				case "/source":
					if apple(platform) {
						out(`<XCUIElementTypeApplication><XCUIElementTypeTextField name="Record" label="Record" enabled="true"/>
						<XCUIElementTypeButton name="Save" label="Save" enabled="true"/>
						<XCUIElementTypeStaticText label="` + saved + `" enabled="true"/></XCUIElementTypeApplication>`)
					} else {
						out(`<hierarchy><node package="dev.fixture" class="android.widget.EditText" resource-id="record" hint="Record" text="Private note" enabled="true"/>
						<node package="dev.fixture" class="android.widget.Button" resource-id="save" content-desc="Save" enabled="true" clickable="true"/>
						<node package="dev.fixture" class="android.widget.TextView" text="` + saved + `" enabled="true"/></hierarchy>`)
					}
				case "/elements":
					var input map[string]string
					_ = json.NewDecoder(r.Body).Decode(&input)
					id := strings.ToLower(input["value"])
					out([]map[string]string{{"element-6066-11e4-a52e-4f735466cecf": id}})
				case "/element/record/displayed", "/element/record/enabled", "/element/save/displayed", "/element/save/enabled":
					out(true)
				case "/element/record/attribute/type":
					out("XCUIElementTypeTextField")
				case "/element/save/attribute/type":
					out("XCUIElementTypeButton")
				case "/element/record/attribute/class":
					out("android.widget.EditText")
				case "/element/save/attribute/class":
					out("android.widget.Button")
				case "/element/record/attribute/name":
					out("Record")
				case "/element/save/attribute/name":
					out("Save")
				case "/element/record/attribute/resource-id":
					out("record")
				case "/element/save/attribute/resource-id":
					out("save")
				case "/element/record/attribute/content-desc":
					out(nil)
				case "/element/record/attribute/hint", "/element/record/attribute/label":
					out(recordLabel)
				case "/element/save/attribute/content-desc", "/element/save/attribute/label":
					out(saveLabel)
				case "/element/record/attribute/password", "/element/save/attribute/password":
					out("false")
				case "/element/record/attribute/package", "/element/save/attribute/package":
					out(owner)
				case "/element/record/clear":
					entered = ""
					if rebindOnClear {
						recordLabel = "Different record"
					}
					out(nil)
				case "/element/record/value":
					values++
					var body map[string]string
					_ = json.NewDecoder(r.Body).Decode(&body)
					entered = body["text"]
					out(nil)
				case "/element/save/click":
					clicks++
					saved = "Saved: " + entered
					out(nil)
				default:
					http.NotFound(w, r)
				}
			}))
			defer h.Close()
			device, err := NewMobile(platform, h.URL, "fixture-unit-01")
			if err != nil {
				t.Fatal(err)
			}
			defer device.Close()
			ctx := t.Context()
			app := ui.App{ID: "records", Target: target}
			if err := device.Check(ctx); err != nil {
				t.Fatal(err)
			}
			if err := device.Open(ctx, app); err != nil {
				t.Fatal(err)
			}
			view, err := device.Read(ctx, app)
			if err != nil {
				t.Fatal(err)
			}
			n := slices.IndexFunc(view.Nodes, func(n ui.Node) bool { return n.Label == "Record" && slices.Contains(n.Actions, "set_text") })
			if n < 0 {
				t.Fatal("missing editable field")
			}
			engine := ui.Engine{
				Targets: map[string]*ui.Target{"fixture": {Device: ui.Device{ID: "fixture"}, Apps: []ui.App{app}, Driver: device}},
				Policy:  func(ui.Principal, string, string, string) error { return nil },
			}
			p := ui.Principal{ID: "local"}
			form := ui.Args{Device: "fixture", App: "records", Role: "textfield", Label: "Record", Text: "Test 42"}
			button := ui.Args{Device: "fixture", App: "records", Role: "button", Label: "Save"}
			mu.Lock()
			saveLabel, rebindOnClear = "Archive", true
			mu.Unlock()
			if _, err := engine.Call(ctx, p, "click_element", button); !errors.Is(err, ui.Stale) {
				t.Fatalf("rebound button: got %v", err)
			}
			if _, err := engine.Call(ctx, p, "set_element_text", form); !errors.Is(err, ui.Unknown) {
				t.Fatalf("field changed after clear: got %v", err)
			}
			mu.Lock()
			if clicks != 0 || values != 0 {
				t.Errorf("rebound controls received %d clicks and %d value writes", clicks, values)
			}
			saveLabel, recordLabel, rebindOnClear = "Save", "Record", false
			mu.Unlock()
			if platform == "android" {
				mu.Lock()
				owner = "different.app"
				mu.Unlock()
				if _, err := engine.Call(ctx, p, "set_element_text", form); !errors.Is(err, ui.Stale) {
					t.Fatalf("foreign element returned %v", err)
				}
				mu.Lock()
				owner = target
				mu.Unlock()
			}
			if _, err := engine.Call(ctx, p, "set_element_text", form); err != nil {
				t.Fatal(err)
			}
			if _, err := engine.Call(ctx, p, "click_element", ui.Args{Device: "fixture", App: "records", Role: "button", Label: "Save"}); err != nil {
				t.Fatal(err)
			}
			view, err = device.Read(ctx, app)
			if err != nil || !slices.ContainsFunc(view.Nodes, func(n ui.Node) bool { return n.Label == "Saved: Test 42" }) {
				t.Fatalf("save not observed: %v", err)
			}
			mu.Lock()
			locked = true
			mu.Unlock()
			if _, err := device.Read(ctx, app); !errors.Is(err, ui.Locked) {
				t.Fatalf("locked device returned %v", err)
			}
			mu.Lock()
			locked, expired = false, true
			mu.Unlock()
			if _, err := device.Read(ctx, app); !errors.Is(err, errAppiumSessionLost) {
				t.Fatalf("expired session returned %v", err)
			}
			if err := device.Open(ctx, app); err != nil {
				t.Fatalf("the next authorized open did not recover: %v", err)
			}
		})
	}
}

func TestMobileRefusesNetworkAppium(t *testing.T) {
	for _, address := range []string{"http://192.168.1.20:4723", "http://localhost:4723", "http://127.0.0.1:4723?", "http://127.0.0.1:4723/?x=1", "http://127.0.0.1:4723/proxy"} {
		if _, err := NewMobile("ios", address, "fixture"); err == nil {
			t.Errorf("accepted %q", address)
		}
	}
}
