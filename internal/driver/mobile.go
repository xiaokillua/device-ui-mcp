package driver

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/xiaokillua/device-ui-mcp/internal/ui"
)

var wireID = regexp.MustCompile(`^[a-zA-Z0-9_.:-]{1,128}$`)
var appID = regexp.MustCompile(`^[a-zA-Z0-9_-]+(\.[a-zA-Z0-9_-]+)+$`)
var errAppiumSessionLost = errors.New("app_session_expired: call open_app with a current control grant")

type Mobile struct {
	platform, endpoint, udid string
	session, current         string
	client                   *http.Client
}

func NewMobile(platform, endpoint, udid string) (*Mobile, error) {
	if platform != "android" && platform != "ios" && platform != "tvos" {
		return nil, ui.Unsupported
	}
	if !wireID.MatchString(udid) {
		return nil, errors.New("configure an explicit Appium device UDID")
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "http" || u.User != nil || u.Port() == "" || u.Path != "" || u.ForceQuery || u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("Appium endpoint must be a literal loopback HTTP address with a port")
	}
	ip, err := netip.ParseAddr(u.Hostname())
	if err != nil || !ip.IsLoopback() {
		return nil, errors.New("Appium endpoint must be on loopback")
	}
	return &Mobile{platform: platform, endpoint: endpoint, udid: udid, client: &http.Client{
		Transport: &http.Transport{}, CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("Appium redirects are disabled") },
	}}, nil
}

func apple(platform string) bool { return platform == "ios" || platform == "tvos" }

func (m *Mobile) request(ctx context.Context, method, path string, payload, dst any) error {
	timeout := 10 * time.Second
	if method == http.MethodPost && path == "/session" {
		timeout = 100 * time.Second
	}
	if path == "/status" {
		timeout = 3 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var body io.Reader
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, m.endpoint+path, body)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := m.client.Do(req)
	if err != nil {
		return errors.New("driver_unavailable: verify the loopback Appium server and device")
	}
	defer resp.Body.Close()
	var result struct{ Value json.RawMessage }
	dec := json.NewDecoder(io.LimitReader(resp.Body, 5<<20))
	if dec.Decode(&result) != nil || len(result.Value) == 0 {
		return errors.New("driver_error: Appium request failed")
	}
	if resp.StatusCode == http.StatusNotFound {
		var issue struct{ Error string }
		if json.Unmarshal(result.Value, &issue) == nil && issue.Error == "invalid session id" {
			return errAppiumSessionLost
		}
	}
	if resp.StatusCode != http.StatusOK {
		return errors.New("driver_error: Appium request failed")
	}
	if dst != nil && json.Unmarshal(result.Value, dst) != nil {
		return errors.New("driver_error: incompatible Appium response")
	}
	return nil
}

func (m *Mobile) sessionRequest(ctx context.Context, method, route string, payload, dst any) error {
	if m.session == "" {
		return errors.New("app_not_open: request local control approval, then open the app")
	}
	err := m.request(ctx, method, "/session/"+url.PathEscape(m.session)+route, payload, dst)
	if errors.Is(err, errAppiumSessionLost) {
		m.session, m.current = "", ""
	}
	return err
}

func (m *Mobile) execute(ctx context.Context, script string, params map[string]any, dst any) error {
	args := []any{}
	if params != nil {
		args = append(args, params)
	}
	return m.sessionRequest(ctx, http.MethodPost, "/execute/sync", map[string]any{"script": script, "args": args}, dst)
}

func (m *Mobile) Check(ctx context.Context) error {
	var status struct{ Ready bool }
	if err := m.request(ctx, http.MethodGet, "/status", nil, &status); err != nil {
		return err
	}
	if !status.Ready && m.session == "" {
		return errors.New("driver_unavailable: Appium is not ready")
	}
	return nil
}

func (m *Mobile) unlocked(ctx context.Context) error {
	var locked *bool
	var err error
	if apple(m.platform) {
		err = m.execute(ctx, "mobile: isLocked", nil, &locked)
	} else {
		err = m.sessionRequest(ctx, http.MethodPost, "/appium/device/is_locked", struct{}{}, &locked)
	}
	if err != nil {
		return err
	}
	if locked == nil || *locked {
		return ui.Locked
	}
	return nil
}

func (m *Mobile) active(ctx context.Context, app ui.App) error {
	if m.session == "" {
		return errors.New("app_not_open: request local control approval, then open the app")
	}
	if m.current != app.Target {
		return ui.Stale
	}
	if err := m.unlocked(ctx); err != nil {
		return err
	}
	var active int
	var err error
	if apple(m.platform) {
		err = m.execute(ctx, "mobile: queryAppState", map[string]any{"bundleId": app.Target}, &active)
	} else {
		err = m.sessionRequest(ctx, http.MethodPost, "/appium/device/app_state", map[string]string{"appId": app.Target}, &active)
	}
	if err != nil {
		return err
	}
	if active != 4 {
		return errors.New("app_not_focused: bring the approved app to the foreground")
	}
	if apple(m.platform) {
		var status struct {
			BundleID string `json:"bundleId"`
		}
		if m.execute(ctx, "mobile: activeAppInfo", nil, &status) != nil || status.BundleID != app.Target {
			return ui.Stale
		}
	}
	return nil
}

func (m *Mobile) Open(ctx context.Context, app ui.App) error {
	if !appID.MatchString(app.Target) || blockedPackage(app.Target) {
		return ui.Denied
	}
	if err := ui.BeforeAction(ctx); err != nil {
		return err
	}
	if m.session == "" || m.current != app.Target {
		if m.session != "" {
			if err := m.sessionRequest(ctx, http.MethodDelete, "", nil, nil); err != nil && !errors.Is(err, errAppiumSessionLost) {
				return ui.Unknown
			}
			m.session, m.current = "", ""
		}
		caps := map[string]any{"platformName": "Android", "appium:automationName": "UiAutomator2", "appium:udid": m.udid,
			"appium:noReset": true, "appium:autoLaunch": false}
		if apple(m.platform) {
			caps["platformName"], caps["appium:automationName"] = "iOS", "XCUITest"
			if m.platform == "tvos" {
				caps["platformName"] = "tvOS"
			}
			caps["appium:autoAcceptAlerts"], caps["appium:autoDismissAlerts"] = false, false
		} else {
			caps["appium:skipUnlock"] = true
			caps["appium:autoGrantPermissions"] = false
		}
		var response struct {
			SessionID string `json:"sessionId"`
		}
		if err := m.request(ctx, http.MethodPost, "/session", map[string]any{"capabilities": map[string]any{"alwaysMatch": caps}}, &response); err != nil || !wireID.MatchString(response.SessionID) {
			return ui.Unknown
		}
		m.session, m.current = response.SessionID, app.Target
	}
	if err := m.unlocked(ctx); err != nil {
		return err
	}
	if err := ui.BeforeAction(ctx); err != nil {
		return err
	}
	var err error
	if apple(m.platform) {
		err = m.execute(ctx, "mobile: launchApp", map[string]any{"bundleId": app.Target}, nil)
	} else {
		err = m.sessionRequest(ctx, http.MethodPost, "/appium/device/activate_app", map[string]string{"appId": app.Target}, nil)
	}
	if err != nil {
		return ui.Unknown
	}
	return nil
}

func (m *Mobile) Close() {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if m.session != "" {
		_ = m.sessionRequest(ctx, http.MethodDelete, "", nil, nil)
	}
	m.client.CloseIdleConnections()
}

func blockedPackage(id string) bool {
	switch strings.ToLower(id) {
	case "com.apple.springboard", "com.apple.pineboard", "com.apple.preferences", "com.apple.securityagent", "com.android.systemui", "com.android.settings",
		"com.android.permissioncontroller", "com.google.android.permissioncontroller", "com.android.packageinstaller", "com.google.android.packageinstaller":
		return true
	}
	return false
}

type mobileElement struct {
	ui.Node
	key   string
	depth int
}

func mobileRole(kind, platform string) string {
	kind = strings.TrimPrefix(kind, "XCUIElementType")
	if pos := strings.LastIndexByte(kind, '.'); pos >= 0 {
		kind = kind[pos+1:]
	}
	role := strings.ToLower(kind)
	if role == "statictext" || (platform == "android" && role == "textview") {
		return "text"
	}
	if platform == "android" && role == "edittext" {
		return "textfield"
	}
	return role
}

// Read hints for editable controls, never their current text.
func androidLabelFallback(role string) string {
	switch role {
	case "textfield":
		return "hint"
	case "searchfield", "textview":
		return ""
	default:
		return "text"
	}
}

func parseView(source, platform, target string) ([]mobileElement, error) {
	out := []mobileElement{}
	counts := map[string]int{}
	parser := xml.NewDecoder(strings.NewReader(source))
	depth, skip := 0, 0
	hasApp := false
	for {
		token, err := parser.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, errors.New("driver_error: Appium returned malformed XML")
		}
		switch tag := token.(type) {
		case xml.StartElement:
			depth++
			if depth > 128 {
				return nil, ui.Unsupported
			}
			if skip != 0 {
				continue
			}
			a := map[string]string{}
			for _, attr := range tag.Attr {
				a[attr.Name.Local] = attr.Value
			}
			role := tag.Name.Local
			if platform == "android" && a["class"] != "" {
				role = a["class"]
			}
			role = mobileRole(role, platform)
			if (apple(platform) && role == "application") || a["package"] == target {
				hasApp = true
			}
			if role == "alert" || role == "sheet" || (a["package"] != "" && blockedPackage(a["package"])) {
				return nil, ui.Denied
			}
			if a["visible"] == "false" || a["displayed"] == "false" ||
				(platform == "android" && a["package"] != "" && a["package"] != target) {
				skip = depth
				continue
			}
			if a["password"] == "true" || strings.Contains(role, "secure") || strings.Contains(role, "password") {
				out = append(out, mobileElement{Node: ui.Node{Protected: true}})
				skip = depth
				continue
			}
			key, label := a["resource-id"], a["content-desc"]
			if apple(platform) {
				key, label = a["name"], a["label"]
			} else if a["package"] != target {
				// Unattributed containers may have descendants, but are not app controls.
				continue
			}
			if platform == "android" && label == "" {
				label = a[androidLabelFallback(role)]
			}
			n := ui.Node{Role: role, Label: label, Enabled: a["enabled"] == "true"}
			if len(key) > 256 {
				key = ""
			}
			if key != "" {
				n.Identity = key
				counts[key]++
				if n.Enabled {
					if a["clickable"] == "true" || (apple(platform) && (role == "button" || role == "switch" || role == "cell" || role == "link")) {
						n.Actions = append(n.Actions, "click")
					}
					if role == "textfield" || (apple(platform) && role == "textview") {
						n.Actions = append(n.Actions, "set_text")
					}
					if a["scrollable"] == "true" || (apple(platform) && (role == "scrollview" || role == "table" || role == "collectionview")) {
						n.Actions = append(n.Actions, "scroll")
					}
				}
			}
			out = append(out, mobileElement{Node: n, key: key, depth: depth})
			if len(out) > 300 {
				return nil, errors.New("view_limit: select a smaller app screen")
			}
		case xml.EndElement:
			if depth == skip {
				skip = 0
			}
			depth--
		}
	}
	if !hasApp {
		return nil, ui.Stale
	}
	for i := range out {
		if out[i].key == "" || counts[out[i].key] != 1 {
			out[i].Actions = nil
		} else if len(out[i].Actions) != 0 {
			out[i].Native = out[i].key
		}
	}
	return out, nil
}

func (m *Mobile) Read(ctx context.Context, app ui.App) (ui.View, error) {
	if err := m.active(ctx, app); err != nil {
		return ui.View{}, err
	}
	var source string
	if err := m.sessionRequest(ctx, http.MethodGet, "/source", nil, &source); err != nil {
		return ui.View{}, err
	}
	rows, err := parseView(source, m.platform, app.Target)
	if err != nil {
		return ui.View{}, err
	}
	if err := m.active(ctx, app); err != nil {
		return ui.View{}, err
	}
	view := ui.View{Surface: m.session + ":" + app.Target}
	// Bind a click to the observed screen, including accessible list-row
	// context. Exclude volatile bounds, focus and editable values.
	h := sha256.New()
	enc := json.NewEncoder(h)
	for _, row := range rows {
		view.Nodes = append(view.Nodes, row.Node)
		_ = enc.Encode(row.depth)
		_ = enc.Encode(row.key)
		_ = enc.Encode(row.Node)
	}
	view.Surface += ":" + hex.EncodeToString(h.Sum(nil))
	return view, nil
}

func (m *Mobile) Act(ctx context.Context, app ui.App, action string, node ui.Node, value string) error {
	if err := m.active(ctx, app); err != nil {
		return err
	}
	strategy := "id"
	if apple(m.platform) {
		strategy = "accessibility id"
	}
	var found []map[string]string
	if m.sessionRequest(ctx, http.MethodPost, "/elements", map[string]string{"using": strategy, "value": node.Native}, &found) != nil || len(found) != 1 {
		return ui.Stale
	}
	id := found[0]["element-6066-11e4-a52e-4f735466cecf"]
	if !wireID.MatchString(id) {
		return ui.Stale
	}
	p := "/element/" + url.PathEscape(id)
	guard := func() error {
		if err := m.active(ctx, app); err != nil {
			return err
		}
		if err := m.verifyElement(ctx, app, p, node, action == "click"); err != nil {
			return err
		}
		if err := m.active(ctx, app); err != nil {
			return err
		}
		return ui.BeforeAction(ctx)
	}
	if action == "set_text" {
		for _, ch := range value {
			if unicode.IsControl(ch) || unicode.Is(unicode.Co, ch) {
				return errors.New("invalid_input: mobile text does not accept control keys")
			}
		}
	}
	if err := guard(); err != nil {
		return err
	}
	switch action {
	case "click":
		if m.sessionRequest(ctx, http.MethodPost, p+"/click", struct{}{}, nil) != nil {
			return ui.Unknown
		}
	case "set_text":
		if m.sessionRequest(ctx, http.MethodPost, p+"/clear", struct{}{}, nil) != nil {
			return ui.Unknown
		}
		if value != "" && (guard() != nil || m.sessionRequest(ctx, http.MethodPost, p+"/value", map[string]string{"text": value}, nil) != nil) {
			return ui.Unknown
		}
	case "scroll":
		if m.platform == "android" {
			if m.execute(ctx, "mobile: scrollGesture", map[string]any{"elementId": id, "direction": value, "percent": 0.6}, nil) != nil {
				return ui.Unknown
			}
		} else if m.execute(ctx, "mobile: scroll", map[string]any{"elementId": id, "direction": value}, nil) != nil {
			return ui.Unknown
		}
	default:
		return ui.Unsupported
	}
	return nil
}

func (m *Mobile) verifyElement(ctx context.Context, app ui.App, p string, node ui.Node, checkScreen bool) error {
	attr := func(name string, dst *string) bool {
		return m.sessionRequest(ctx, http.MethodGet, p+"/attribute/"+name, nil, dst) == nil
	}
	for _, property := range []string{"displayed", "enabled"} {
		var ok bool
		if m.sessionRequest(ctx, http.MethodGet, p+"/"+property, nil, &ok) != nil || !ok {
			return ui.Stale
		}
	}
	var kind, key, label string
	if apple(m.platform) {
		if !attr("type", &kind) || mobileRole(kind, m.platform) != node.Role ||
			!attr("name", &key) || key != node.Native || !attr("label", &label) {
			return ui.Stale
		}
	} else {
		var owner string
		if !attr("package", &owner) || owner != app.Target {
			return ui.Stale
		}
		var password string
		if !attr("password", &password) || password != "false" {
			return ui.Denied
		}
		if !attr("class", &kind) || mobileRole(kind, m.platform) != node.Role ||
			!attr("resource-id", &key) || key != node.Native || !attr("content-desc", &label) {
			return ui.Stale
		}
		if fallback := androidLabelFallback(node.Role); label == "" && fallback != "" && !attr(fallback, &label) {
			return ui.Stale
		}
	}
	// UiAutomator2 can stringify an absent attribute as "null". Distinguish
	// that from a literal label using the current scoped XML tree.
	ambiguousNull := m.platform == "android" && label == "null"
	if !ambiguousNull && label != node.Label {
		return ui.Stale
	}
	if checkScreen || ambiguousNull {
		view, err := m.Read(ctx, app)
		if err != nil {
			return err
		}
		if checkScreen && view.Surface != node.Surface {
			return ui.Stale
		}
		for _, n := range view.Nodes {
			if n.Native == node.Native && n.Role == node.Role && n.Label == node.Label && n.Enabled {
				return nil
			}
		}
		return ui.Stale
	}
	return nil
}

func (*Mobile) Screenshot(context.Context, ui.App) (ui.Image, error) {
	return ui.Image{}, ui.Unsupported
}
