package dev.deviceuimcp.fixture;

import android.app.Activity;
import android.os.Bundle;
import android.widget.*;

public class Records extends Activity {
    private int clicks;

    @Override public void onCreate(Bundle state) {
        super.onCreate(state);
        LinearLayout layout = new LinearLayout(this);
        layout.setOrientation(LinearLayout.VERTICAL);
        layout.setFitsSystemWindows(true);
        int margin = (int) (40 * getResources().getDisplayMetrics().density);
        layout.setPadding(margin, margin, margin, margin);
        EditText record = new EditText(this);
        record.setId(R.id.record);
        record.setSingleLine();
        record.setHint("Record");
        Button save = new Button(this);
        save.setAllCaps(false);
        save.setId(R.id.save);
        save.setText("Save");
        Button refresh = new Button(this);
        refresh.setAllCaps(false);
        refresh.setId(R.id.refresh);
        refresh.setText("Refresh");
        TextView status = new TextView(this);
        status.setId(R.id.status);
        status.setText("Ready");
        TextView count = new TextView(this);
        count.setId(R.id.count);
        count.setText("Saves: 0");
        save.setOnClickListener(v -> {
            status.setText("Saved: " + record.getText());
            count.setText("Saves: " + (++clicks));
        });
        refresh.setOnClickListener(v -> {
            save.setText("Archive");
            status.setText("Refreshed: " + clicks);
        });
        layout.addView(record);
        layout.addView(save);
        layout.addView(refresh);
        layout.addView(status);
        layout.addView(count);
        setContentView(layout);
    }
}
