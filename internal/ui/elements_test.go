package ui

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type selectorFixture struct {
	read  func(int) View
	reads int
	acted []Node
}

func (*selectorFixture) Check(context.Context) error     { return nil }
func (*selectorFixture) Open(context.Context, App) error { return nil }
func (*selectorFixture) Screenshot(context.Context, App) (Image, error) {
	return Image{}, Unsupported
}

func (s *selectorFixture) Read(context.Context, App) (View, error) {
	s.reads++
	return s.read(s.reads), nil
}

func (s *selectorFixture) Act(ctx context.Context, _ App, _ string, n Node, _ string) error {
	if err := BeforeAction(ctx); err != nil {
		return err
	}
	s.acted = append(s.acted, n)
	return nil
}

func selectorEngine(d Driver) *Engine {
	return &Engine{
		Targets: map[string]*Target{"device": {Driver: d, Apps: []App{{ID: "app"}}}},
		Policy:  func(Principal, string, string, string) error { return nil },
	}
}

func TestSelectorExactMatchAndRefusals(t *testing.T) {
	const save = "\u4fdd\u5b58"
	button := Node{Role: "button", Label: save, Native: "one", Enabled: true, Actions: []string{"click"}}
	another := Node{Role: "button", Label: save}
	protected := Node{Role: "button", Label: save, Native: "secret", Protected: true}
	text := Node{Role: "text", Label: save}
	long := button
	long.Label = strings.Repeat("a", 513)
	for _, tc := range []struct {
		name, label, selection string
		nodes                  []Node
	}{
		{"unique across roles", save, "", []Node{button, text, protected}},
		{"disabled duplicate", save, "ambiguous", []Node{button, another}},
		{"single disabled", save, "unavailable", []Node{another}},
		{"protected field", save, "not_found", []Node{protected}},
		{"no partial match", "\u4fdd", "not_found", []Node{button}},
		{"no truncated match", strings.Repeat("a", 512), "not_found", []Node{long}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			driver := &selectorFixture{read: func(int) View { return View{Surface: "window", Nodes: tc.nodes} }}
			engine := selectorEngine(driver)
			args := Args{Device: "device", App: "app", Role: "button", Label: tc.label}
			_, err := engine.Call(t.Context(), Principal{ID: "local"}, "click_element", args)
			if tc.selection == "" {
				if err != nil || len(driver.acted) != 1 || driver.acted[0].Native != button.Native {
					t.Fatalf("expected exactly one action on the matching control, got %v (%+v)", err, driver.acted)
				}
				return
			}
			var e *ElementSelectionError
			if !errors.As(err, &e) || e.Matches.Status != tc.selection || len(driver.acted) != 0 {
				t.Fatalf("expected %s and no action, got %v (%+v)", tc.selection, err, driver.acted)
			}
			if tc.selection == "ambiguous" && len(e.Matches.Candidates) != 2 {
				t.Fatalf("expected two inspectable candidates, got %+v", e.Matches)
			}
		})
	}
}

func TestSelectorRejectsMutationBeforeDispatch(t *testing.T) {
	for _, change := range []string{"window", "identity", "revoked"} {
		t.Run(change, func(t *testing.T) {
			revoked := false
			driver := &selectorFixture{read: func(n int) View {
				node := Node{Role: "button", Label: "Save", Identity: "original", Native: "e1", Enabled: true, Actions: []string{"click"}}
				surface := "first"
				if n == 2 {
					switch change {
					case "window":
						surface = "second"
					case "identity":
						node.Identity = "replacement"
					case "revoked":
						revoked = true
					}
				}
				return View{Surface: surface, Nodes: []Node{node}}
			}}
			p := Principal{ID: "local", Check: func() error {
				if revoked {
					return Denied
				}
				return nil
			}}
			want := Stale
			if change == "revoked" {
				want = Denied
			}
			_, err := selectorEngine(driver).Call(t.Context(), p, "click_element", Args{Device: "device", App: "app", Label: "Save", Role: "button"})
			if !errors.Is(err, want) || len(driver.acted) != 0 {
				t.Fatalf("expected %v and no action, got %v (%+v)", want, err, driver.acted)
			}
		})
	}
}

func TestWaitChecksPrincipalAfterReading(t *testing.T) {
	revoked := false
	driver := &selectorFixture{read: func(int) View {
		revoked = true
		return View{Surface: "window", Nodes: []Node{{Role: "text", Label: "Saved"}}}
	}}
	p := Principal{ID: "remote", Check: func() error {
		if revoked {
			return Denied
		}
		return nil
	}}
	got, err := selectorEngine(driver).Call(t.Context(), p, "wait_for", Args{Device: "device", App: "app", Label: "Saved"})
	if !errors.Is(err, Denied) || got != nil {
		t.Fatalf("returned a result after revocation: %v, %v", got, err)
	}
}

func TestWaitRequiresCompleteLabel(t *testing.T) {
	prefix := strings.Repeat("x", 512)
	for _, tc := range []struct {
		name, actual, query string
		want                bool
	}{
		{"exact limit", prefix, prefix, true},
		{"truncated prefix", prefix + " pending", prefix, false},
		{"role only", prefix + " pending", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := &selectorFixture{read: func(int) View { return View{Surface: "form", Nodes: []Node{{Role: "text", Label: tc.actual}}} }}
			got, err := selectorEngine(d).Call(t.Context(), Principal{ID: "local"}, "wait_for", Args{Device: "device", App: "app", Role: "text", Label: tc.query, TimeoutMS: 50})
			if err != nil || got.(map[string]bool)["matched"] != tc.want {
				t.Fatalf("got %v, %v", got, err)
			}
		})
	}
}
