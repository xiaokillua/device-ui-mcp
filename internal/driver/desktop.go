package driver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/xiaokillua/device-ui-mcp/internal/ui"
)

type Desktop struct {
	Executable string
	Home       string
}

type envelope struct {
	OK    bool            `json:"ok"`
	Data  json.RawMessage `json:"data"`
	Error struct {
		Code        string          `json:"code"`
		Details     json.RawMessage `json:"details"`
		Disposition struct {
			Delivery string `json:"delivery"`
		} `json:"disposition"`
	}
}

var errDesktopNotDelivered = errors.New("action_not_delivered: the desktop driver could not verify the control was actionable")

func (e envelope) actionFailure(command string) error {
	if e.Error.Disposition.Delivery != "not_delivered" ||
		(command != "click" && command != "set-value" && command != "scroll") {
		return errors.New("driver_error: desktop operation failed")
	}
	var details struct {
		Kind       string
		LastReport struct {
			Phase  string
			Report struct {
				Checks []struct{ Check, Status, Reason string }
			}
		} `json:"last_report"`
	}
	if e.Error.Code == "TIMEOUT" && json.Unmarshal(e.Error.Details, &details) == nil &&
		details.Kind == "actionability_timeout" && details.LastReport.Phase == "preflight" {
		for _, check := range details.LastReport.Report.Checks {
			if check.Check == "visible" && check.Status == "unknown" && check.Reason == "bounds unavailable" {
				return fmt.Errorf("%w; control bounds unavailable", errDesktopNotDelivered)
			}
		}
	}
	return errDesktopNotDelivered
}

type cappedBuffer struct {
	buf   bytes.Buffer
	limit int
}

func (b *cappedBuffer) Write(p []byte) (int, error) {
	if len(p) > b.limit-b.buf.Len() {
		return 0, errors.New("driver output exceeded limit")
	}
	return b.buf.Write(p)
}

func (d Desktop) run(ctx context.Context, data any, input string, args ...string) error {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	path := d.Executable
	if path == "" {
		path = "agent-desktop"
	}
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Stdin = strings.NewReader(input)
	cmd.WaitDelay = time.Second
	output := &cappedBuffer{limit: 10 << 20}
	cmd.Stdout = output
	for _, item := range os.Environ() {
		name, _, _ := strings.Cut(item, "=")
		switch strings.ToUpper(name) {
		case "PATH", "HOME", "USER", "LOGNAME", "SYSTEMROOT", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "TEMP", "TMP", "TMPDIR",
			"DISPLAY", "WAYLAND_DISPLAY", "XAUTHORITY", "XDG_RUNTIME_DIR", "XDG_SESSION_ID", "XDG_SESSION_TYPE", "DBUS_SESSION_BUS_ADDRESS", "AT_SPI_BUS_ADDRESS", "LANG":
			cmd.Env = append(cmd.Env, item)
		}
	}
	cmd.Env = append(cmd.Env, "AGENT_DESKTOP_HOME="+d.Home)
	runErr := cmd.Run()
	var answer envelope
	if json.Unmarshal(output.buf.Bytes(), &answer) != nil {
		if errors.Is(runErr, exec.ErrNotFound) {
			return errors.New("driver_unavailable: install agent-desktop and set an absolute executable path")
		}
		return errors.New("driver_unavailable: desktop driver did not return a usable response")
	}
	if !answer.OK || runErr != nil {
		switch answer.Error.Code {
		case "STALE_REF", "AMBIGUOUS_TARGET", "SNAPSHOT_NOT_FOUND", "ELEMENT_NOT_FOUND", "WINDOW_NOT_FOUND":
			return ui.Stale
		case "PERM_DENIED", "PERMISSION_DENIED", "POLICY_DENIED":
			return ui.Denied
		case "PLATFORM_NOT_SUPPORTED", "ACTION_NOT_SUPPORTED":
			return ui.Unsupported
		default:
			if len(args) == 0 {
				return answer.actionFailure("")
			}
			return answer.actionFailure(args[0])
		}
	}
	if data == nil {
		return nil
	}
	if json.Unmarshal(answer.Data, data) != nil {
		return errors.New("driver_error: incompatible desktop response")
	}
	return nil
}

func (d Desktop) Check(ctx context.Context) error {
	if !desktopUnlocked(ctx) {
		return ui.Locked
	}
	var status struct {
		Permissions map[string]struct{ State string }
		Surfaces    []string `json:"supported_surfaces"`
	}
	if err := d.run(ctx, &status, "", "status"); err != nil {
		return err
	}
	if status.Permissions["accessibility"].State != "granted" || !slices.Contains(status.Surfaces, "window") {
		return errors.New("driver_unavailable: enable desktop accessibility in the interactive session")
	}
	return nil
}

type window struct {
	ID      string `json:"id"`
	PID     int    `json:"pid"`
	Focused bool   `json:"is_focused"`
	Process string `json:"process_instance"`
}

func (d Desktop) focused(ctx context.Context, app ui.App) (window, error) {
	if blockedDesktop(app.Target) {
		return window{}, ui.Denied
	}
	var windows []window
	if err := d.run(ctx, &windows, "", "list-windows", "--app="+app.Target); err != nil {
		return window{}, err
	}
	var found window
	for _, w := range windows {
		if !w.Focused || w.ID == "" || w.PID <= 0 {
			continue
		}
		if found.ID != "" {
			return window{}, ui.Stale
		}
		found = w
	}
	if found.ID == "" {
		return window{}, errors.New("app_not_focused: bring the approved app window to the foreground")
	}
	return found, nil
}

type nativeNode struct {
	Role     string
	Name     string
	Ref      string `json:"ref_id"`
	States   []string
	Actions  []string                     `json:"available_actions"`
	Identity struct{ Kind, Value string } `json:"native_id"`
	Children []nativeNode
}

var nativeRef = regexp.MustCompile(`^@[a-zA-Z0-9_-]+:e[0-9]+$`)

func desktopNodes(n nativeNode, out *[]ui.Node) error {
	if len(*out) > 300 {
		return nil
	}
	role := strings.ToLower(n.Role)
	if slices.Contains(n.States, "hidden") || slices.Contains(n.States, "offscreen") {
		return nil
	}
	if strings.Contains(role, "password") || strings.Contains(role, "secure") || slices.Contains(n.States, "secure") || slices.Contains(n.States, "protected") {
		*out = append(*out, ui.Node{Protected: true})
		return nil
	}
	if role == "alert" || role == "dialog" || slices.Contains(n.States, "modal") {
		return ui.Denied
	}
	item := ui.Node{Role: role, Label: n.Name, Identity: n.Identity.Kind + ":" + n.Identity.Value, Enabled: !slices.Contains(n.States, "disabled")}
	if nativeRef.MatchString(n.Ref) {
		item.Native = n.Ref
		for _, action := range n.Actions {
			switch strings.ToLower(action) {
			case "click", "press", "invoke":
				if !slices.Contains(item.Actions, "click") {
					item.Actions = append(item.Actions, "click")
				}
			case "setvalue", "set-value", "set_value", "type":
				if (role == "textfield" || role == "text area" || role == "textbox" || role == "textarea") &&
					!slices.Contains(n.States, "readonly") && !slices.Contains(item.Actions, "set_text") {
					item.Actions = append(item.Actions, "set_text")
				}
			case "scroll":
				if runtime.GOOS != "linux" && !slices.Contains(item.Actions, "scroll") {
					item.Actions = append(item.Actions, "scroll")
				}
			}
		}
	}
	*out = append(*out, item)
	for _, child := range n.Children {
		if err := desktopNodes(child, out); err != nil {
			return err
		}
	}
	return nil
}

func (d Desktop) Read(ctx context.Context, app ui.App) (ui.View, error) {
	w, err := d.focused(ctx, app)
	if err != nil {
		return ui.View{}, err
	}
	var snap struct {
		Complete bool
		Window   window
		Tree     nativeNode
	}
	if err := d.run(ctx, &snap, "", "snapshot", "--window-id="+w.ID, "--max-depth=24"); err != nil {
		return ui.View{}, err
	}
	if !snap.Complete || snap.Window.ID != w.ID || (snap.Window.PID != 0 && snap.Window.PID != w.PID) || snap.Tree.Role == "" {
		return ui.View{}, errors.New("incomplete_snapshot: cannot prove the target window and accessible tree")
	}
	current, err := d.focused(ctx, app)
	if err != nil || current != w {
		return ui.View{}, ui.Stale
	}
	view := ui.View{Surface: w.surface()}
	if err := desktopNodes(snap.Tree, &view.Nodes); err != nil {
		return ui.View{}, err
	}
	if len(view.Nodes) > 300 {
		return ui.View{}, errors.New("view_limit: select a smaller app window")
	}
	return view, nil
}

func (w window) surface() string { return fmt.Sprintf("%d:%s:%s", w.PID, w.Process, w.ID) }

func (d Desktop) Open(ctx context.Context, app ui.App) error {
	if blockedDesktop(app.Target) {
		return ui.Denied
	}
	if !desktopUnlocked(ctx) {
		return ui.Locked
	}
	if err := ui.BeforeAction(ctx); err != nil {
		return err
	}
	args := []string{"launch", app.Target}
	if runtime.GOOS != "linux" {
		args = []string{"--headed", "launch", app.Target, "--activate"}
	}
	if d.run(ctx, nil, "", args...) != nil {
		return ui.Unknown
	}
	return nil
}

func (d Desktop) Act(ctx context.Context, app ui.App, action string, node ui.Node, value string) error {
	if !nativeRef.MatchString(node.Native) {
		return ui.Stale
	}
	w, err := d.focused(ctx, app)
	if err != nil {
		return err
	}
	if w.surface() != node.Surface {
		return ui.Stale
	}
	if !desktopUnlocked(ctx) {
		return ui.Locked
	}
	if err := ui.BeforeAction(ctx); err != nil {
		return err
	}
	switch action {
	case "click":
		err = d.run(ctx, nil, "", "click", node.Native)
	case "set_text":
		err = d.run(ctx, nil, value, "set-value", node.Native, "--stdin")
	case "scroll":
		err = d.run(ctx, nil, "", "scroll", node.Native, "--direction="+value)
	default:
		return ui.Unsupported
	}
	if err != nil && !errors.Is(err, ui.Stale) && !errors.Is(err, ui.Denied) && !errors.Is(err, ui.Unsupported) && !errors.Is(err, errDesktopNotDelivered) {
		return ui.Unknown
	}
	return err
}

func (d Desktop) Screenshot(ctx context.Context, app ui.App) (ui.Image, error) {
	// Only the macOS window capture path is enabled pending isolation checks on other platforms.
	if runtime.GOOS != "darwin" {
		return ui.Image{}, ui.Unsupported
	}
	view, err := d.Read(ctx, app)
	if err != nil {
		return ui.Image{}, err
	}
	for _, node := range view.Nodes {
		if node.Protected {
			return ui.Image{}, ui.Denied
		}
	}
	w, err := d.focused(ctx, app)
	if err != nil || view.Surface != w.surface() {
		return ui.Image{}, ui.Stale
	}
	if err := ui.BeforeAction(ctx); err != nil {
		return ui.Image{}, err
	}
	var capture struct {
		Data   []byte
		Format string
	}
	if err := d.run(ctx, &capture, "", "screenshot", "--window-id="+w.ID); err != nil {
		return ui.Image{}, err
	}
	if capture.Format != "png" || len(capture.Data) > 5<<20 || !bytes.HasPrefix(capture.Data, []byte("\x89PNG\r\n\x1a\n")) {
		return ui.Image{}, ui.Unsupported
	}
	current, err := d.focused(ctx, app)
	if !desktopUnlocked(ctx) || err != nil || current != w {
		return ui.Image{}, ui.Stale
	}
	after, err := d.Read(ctx, app)
	if err != nil || after.Surface != view.Surface {
		return ui.Image{}, ui.Stale
	}
	for _, node := range after.Nodes {
		if node.Protected {
			return ui.Image{}, ui.Denied
		}
	}
	return ui.Image{Data: capture.Data, MIME: "image/png"}, nil
}

func blockedDesktop(name string) bool {
	name = strings.ToLower(filepath.Base(name))
	for _, suffix := range []string{".app", ".exe", ".desktop"} {
		name = strings.TrimSuffix(name, suffix)
	}
	switch name {
	case "terminal", "com.apple.terminal", "iterm2", "gnome-terminal", "konsole", "xterm", "alacritty",
		"powershell", "pwsh", "cmd", "windowsterminal", "wt", "regedit", "systemsettings", "system settings", "system preferences",
		"com.apple.systempreferences", "com.apple.securityagent", "securityagent", "loginwindow", "logonui", "consent", "gnome-control-center":
		return true
	}
	return false
}
