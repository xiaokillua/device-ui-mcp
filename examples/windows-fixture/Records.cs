using System;
using System.Windows.Forms;

internal static class Records {
    [STAThread]
    private static void Main() {
        Application.EnableVisualStyles();
        var window = new Form { Text = "Device UI MCP Records", Width = 460, Height = 260 };
        var field = new TextBox { Name = "RecordInput", AccessibleName = "Record", Left = 20, Top = 20, Width = 350 };
        var save = new Button { Name = "SaveButton", Text = "Save", Left = 20, Top = 62 };
        var result = new Label { Name = "Result", Text = "Ready", Left = 20, Top = 105, Width = 390 };
        var count = new Label { Name = "Count", Text = "Saves: 0", Left = 20, Top = 145, Width = 390 };
        int saves = 0;
        save.Click += delegate {
            result.Text = "Saved: " + field.Text;
            count.Text = "Saves: " + (++saves);
        };
        window.Controls.AddRange(new Control[] {field, save, result, count});
        window.Shown += delegate { window.Activate(); field.Focus(); };
        Application.Run(window);
    }
}
