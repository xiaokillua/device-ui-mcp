package driver

import (
	"context"

	"github.com/xiaokillua/device-ui-mcp/internal/ui"
)

// Demo is an isolated UI fixture. It has no filesystem, device, or network effects.
type Demo struct{ Text, Saved string }

func (*Demo) Check(context.Context) error        { return nil }
func (*Demo) Open(context.Context, ui.App) error { return nil }
func (d *Demo) Read(context.Context, ui.App) (ui.View, error) {
	items := []ui.Node{
		{Role: "textfield", Label: "Record", Enabled: true, Native: "record", Actions: []string{"set_text"}},
		{Role: "button", Label: "Save", Enabled: true, Native: "save", Actions: []string{"click"}},
	}
	if d.Saved != "" {
		items = append(items, ui.Node{Role: "text", Label: "Saved: " + d.Saved, Enabled: true})
	}
	return ui.View{Surface: "demo", Nodes: items}, nil
}
func (d *Demo) Act(ctx context.Context, _ ui.App, action string, node ui.Node, value string) error {
	if err := ui.BeforeAction(ctx); err != nil {
		return err
	}
	if action == "set_text" && node.Native == "record" {
		d.Text = value
		return nil
	}
	if action == "click" && node.Native == "save" {
		d.Saved = d.Text
		return nil
	}
	return ui.Unsupported
}
func (*Demo) Screenshot(context.Context, ui.App) (ui.Image, error) { return ui.Image{}, ui.Unsupported }
