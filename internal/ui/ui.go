package ui

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
)

var (
	Denied      = errors.New("permission_denied: check the device, app, and local approval")
	Stale       = errors.New("stale_ref: take a new snapshot")
	Unsupported = errors.New("unsupported: the driver cannot perform this action within the approved app")
	Locked      = errors.New("device_locked: an unlocked interactive session is required")
	Unknown     = errors.New("outcome_unknown: the action may have been delivered; do not automatically retry. Inspect the UI and ask the operator if the result is unclear")
)

type App struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Target string `json:"target,omitempty"`
}

// Unknown tools are treated as mutations when delivery is uncertain.
func ReadOnlyTool(name string) bool {
	switch name {
	case "list_devices", "list_apps", "snapshot", "find_element", "wait_for", "screenshot":
		return true
	}
	return false
}

type Device struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Platform string `json:"platform"`
	Online   bool   `json:"online"`
}

type Node struct {
	Role           string   `json:"role"`
	Label          string   `json:"label,omitempty"`
	Enabled        bool     `json:"enabled"`
	Ref            string   `json:"ref,omitempty"`
	Actions        []string `json:"actions,omitempty"`
	Native         string   `json:"-"`
	Identity       string   `json:"-"`
	Surface        string   `json:"-"`
	Protected      bool     `json:"-"`
	labelTruncated bool
}

type View struct {
	Nodes      []Node `json:"nodes"`
	SnapshotID string `json:"snapshot_id"`
	Surface    string `json:"-"`
}

type Image struct {
	Data []byte `json:"data"`
	MIME string `json:"mime"`
}

type Driver interface {
	Check(context.Context) error
	Read(context.Context, App) (View, error)
	Open(context.Context, App) error
	Act(context.Context, App, string, Node, string) error
	Screenshot(context.Context, App) (Image, error)
}

type Args struct {
	Device    string `json:"device_id"`
	App       string `json:"app_id,omitempty"`
	Snapshot  string `json:"snapshot_id,omitempty"`
	Ref       string `json:"ref,omitempty"`
	Text      string `json:"text,omitempty"`
	Direction string `json:"direction,omitempty"`
	Role      string `json:"role,omitempty"`
	Label     string `json:"label,omitempty"`
	TimeoutMS int    `json:"timeout_ms,omitempty"`
}

type Principal struct {
	ID    string
	Check func() error
}

type Policy func(Principal, string, string, string) error

type guardKey struct{}

func BeforeAction(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if check, ok := ctx.Value(guardKey{}).(func() error); ok {
		return check()
	}
	return nil
}

type Target struct {
	Device Device
	Apps   []App
	Driver Driver
	mu     sync.Mutex
}

type snapshot struct {
	owner, device, app string
	deadline           time.Time
	view               View
}

type Engine struct {
	Targets   map[string]*Target
	Policy    Policy
	Audit     func(string, string, string, string)
	mu        sync.Mutex
	snapshots map[string]snapshot
}

func RandomID(size int) string {
	b := make([]byte, size)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func (e *Engine) Call(ctx context.Context, p Principal, action string, a Args) (result any, err error) {
	defer func() {
		if e.Audit != nil {
			device := "-"
			if e.Targets[a.Device] != nil {
				device = a.Device
			}
			status := "ok"
			if err != nil {
				status = "rejected_or_failed"
			}
			e.Audit(p.ID, device, action, status)
		}
	}()
	if p.Check != nil {
		if err := p.Check(); err != nil {
			return nil, Denied
		}
	}
	if action == "list_devices" {
		devices := []Device{}
		for id, target := range e.Targets {
			if e.Policy(p, id, "", action) == nil {
				device := target.Device
				target.mu.Lock()
				device.Online = target.Driver.Check(ctx) == nil
				target.mu.Unlock()
				devices = append(devices, device)
			}
		}
		return devices, nil
	}
	target := e.Targets[a.Device]
	if target == nil {
		return nil, Denied
	}
	if err := e.Policy(p, a.Device, a.App, action); err != nil {
		return nil, err
	}
	if action == "list_apps" {
		apps := append([]App{}, target.Apps...)
		for i := range apps {
			apps[i].Target = ""
		}
		return apps, nil
	}
	var app App
	for _, candidate := range target.Apps {
		if candidate.ID == a.App {
			app = candidate
			break
		}
	}
	if app.ID == "" {
		return nil, Denied
	}
	if action == "wait_for" {
		return e.wait(ctx, target, p, app, a)
	}
	ctx = context.WithValue(ctx, guardKey{}, func() error {
		if p.Check != nil && p.Check() != nil {
			return Denied
		}
		return e.Policy(p, a.Device, a.App, action)
	})
	target.mu.Lock()
	defer target.mu.Unlock()
	if err := e.check(ctx, target, p, a, action); err != nil {
		return nil, err
	}
	switch action {
	case "snapshot", "find_element":
		if action == "find_element" {
			if err := validateSelector(a); err != nil {
				return nil, err
			}
		}
		view, err := read(ctx, target, app)
		if err != nil {
			return nil, err
		}
		if err := BeforeAction(ctx); err != nil {
			return nil, err
		}
		view = e.remember(p, a, view)
		if action == "find_element" {
			matches, _ := findElements(view, a)
			matches.SnapshotID = view.SnapshotID
			return matches, nil
		}
		return view, nil
	case "screenshot":
		image, err := target.Driver.Screenshot(ctx, app)
		if err != nil {
			return nil, err
		}
		if err := BeforeAction(ctx); err != nil {
			return nil, err
		}
		return image, nil
	case "open_app":
		e.invalidate(a.Device)
		return done(target.Driver.Open(ctx, app))
	case "click", "set_text", "scroll", "click_element", "set_element_text":
		operation, direct := action, action == "click_element" || action == "set_element_text"
		switch action {
		case "click_element":
			operation = "click"
		case "set_element_text":
			operation = "set_text"
		}
		value := a.Text
		if operation == "set_text" && (len(value) > 4096 || strings.IndexByte(value, 0) >= 0) {
			return nil, errors.New("invalid_input: text must be at most 4096 bytes without NUL")
		}
		if action == "scroll" {
			value = a.Direction
			if value != "up" && value != "down" && value != "left" && value != "right" {
				return nil, errors.New("invalid_input: choose up, down, left, or right")
			}
		}
		var old View
		var node Node
		var err error
		if direct {
			if err := validateSelector(a); err != nil {
				return nil, err
			}
			old, err = read(ctx, target, app)
			if err == nil {
				if err := BeforeAction(ctx); err != nil {
					return nil, err
				}
				matches, selected := findElements(old, a)
				switch {
				case matches.Status != "unique":
					return nil, &ElementSelectionError{Matches: matches}
				case selected.Native == "" || !selected.Enabled || !slices.Contains(selected.Actions, operation):
					matches.Status = "unavailable"
					return nil, &ElementSelectionError{Matches: matches}
				}
				node = selected
			}
		} else {
			old, node, err = e.resolve(p, a, operation)
		}
		if err != nil {
			return nil, err
		}
		current, err := read(ctx, target, app)
		if err != nil {
			return nil, err
		}
		if !sameView(old, current) {
			return nil, Stale
		}
		node.Surface = old.Surface
		if err := e.check(ctx, target, p, a, action); err != nil {
			return nil, err
		}
		e.invalidate(a.Device)
		return done(target.Driver.Act(ctx, app, operation, node, value))
	default:
		return nil, Unsupported
	}
}

func done(err error) (any, error) {
	if err != nil {
		return nil, err
	}
	return map[string]bool{"accepted": true}, nil
}

func (e *Engine) check(ctx context.Context, t *Target, p Principal, a Args, action string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if p.Check != nil && p.Check() != nil {
		return Denied
	}
	if err := e.Policy(p, a.Device, a.App, action); err != nil {
		return err
	}
	return t.Driver.Check(ctx)
}

func read(ctx context.Context, target *Target, app App) (View, error) {
	view, err := target.Driver.Read(ctx, app)
	if err != nil {
		return View{}, err
	}
	if view.Surface == "" {
		return View{}, Unsupported
	}
	if len(view.Nodes) > 300 {
		return View{}, errors.New("view_limit: select a smaller app window")
	}
	view.Nodes = slices.Clone(view.Nodes)
	for i := range view.Nodes {
		n := &view.Nodes[i]
		if n.Protected {
			*n = Node{Role: "protected"}
			continue
		}
		if len(n.Label) > 512 {
			n.Label = strings.ToValidUTF8(n.Label[:512], "")
			n.labelTruncated = true
		}
	}
	if view.Nodes == nil {
		view.Nodes = []Node{}
	}
	return view, nil
}

func sameView(a, b View) bool {
	if a.Surface != b.Surface || len(a.Nodes) != len(b.Nodes) {
		return false
	}
	for i, old := range a.Nodes {
		n := b.Nodes[i]
		if old.Role != n.Role || old.Label != n.Label || old.labelTruncated != n.labelTruncated ||
			old.Identity != n.Identity || old.Enabled != n.Enabled || (old.Native == "") != (n.Native == "") ||
			!slices.Equal(old.Actions, n.Actions) {
			return false
		}
	}
	return true
}

func (e *Engine) remember(p Principal, a Args, view View) View {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.snapshots == nil {
		e.snapshots = make(map[string]snapshot)
	}
	now := time.Now()
	var oldest string
	for id, s := range e.snapshots {
		if now.After(s.deadline) || (s.owner == p.ID && s.device == a.Device && s.app == a.App) {
			delete(e.snapshots, id)
			continue
		}
		if oldest == "" || s.deadline.Before(e.snapshots[oldest].deadline) {
			oldest = id
		}
	}
	if len(e.snapshots) >= 64 {
		delete(e.snapshots, oldest)
	}
	view.SnapshotID = RandomID(16)
	for i := range view.Nodes {
		n := &view.Nodes[i]
		if n.Native != "" && n.Enabled && len(n.Actions) != 0 {
			n.Ref = fmt.Sprintf("e%d", i+1)
		}
	}
	e.snapshots[view.SnapshotID] = snapshot{p.ID, a.Device, a.App, now.Add(30 * time.Second), view}
	return view
}

func (e *Engine) resolve(p Principal, a Args, action string) (View, Node, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	s, ok := e.snapshots[a.Snapshot]
	if !ok || s.owner != p.ID || s.device != a.Device || s.app != a.App || time.Now().After(s.deadline) {
		return View{}, Node{}, Stale
	}
	for _, n := range s.view.Nodes {
		if n.Ref != "" && n.Ref == a.Ref {
			for _, supported := range n.Actions {
				if supported == action {
					return s.view, n, nil
				}
			}
			return View{}, Node{}, Unsupported
		}
	}
	return View{}, Node{}, Stale
}

func (e *Engine) invalidate(device string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for id, s := range e.snapshots {
		if s.device == device {
			delete(e.snapshots, id)
		}
	}
}

func (e *Engine) wait(ctx context.Context, t *Target, p Principal, app App, a Args) (any, error) {
	if a.Role == "" && a.Label == "" {
		return nil, errors.New("invalid_input: specify a role or an exact label")
	}
	ms := a.TimeoutMS
	if ms == 0 {
		ms = 3000
	}
	if ms < 1 || ms > 15000 {
		return nil, errors.New("invalid_input: timeout must be between 1 and 15000 milliseconds")
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(ms)*time.Millisecond)
	defer cancel()
	for {
		t.mu.Lock()
		err := e.check(ctx, t, p, a, "wait_for")
		var view View
		if err == nil {
			view, err = read(ctx, t, app)
		}
		t.mu.Unlock()
		if ctx.Err() != nil {
			return map[string]bool{"matched": false}, nil
		}
		if err != nil {
			return nil, err
		}
		if p.Check != nil && p.Check() != nil {
			return nil, Denied
		}
		if err := e.Policy(p, a.Device, a.App, "wait_for"); err != nil {
			return nil, err
		}
		for _, n := range view.Nodes {
			if n.Role != "protected" && (a.Role == "" || n.Role == a.Role) && (a.Label == "" || (!n.labelTruncated && n.Label == a.Label)) {
				return map[string]bool{"matched": true}, nil
			}
		}
		select {
		case <-ctx.Done():
			return map[string]bool{"matched": false}, nil
		case <-time.After(250 * time.Millisecond):
		}
	}
}
