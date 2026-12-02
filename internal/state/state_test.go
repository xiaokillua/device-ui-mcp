package state

import (
	"errors"
	"testing"
	"time"

	"github.com/xiaokillua/device-ui-mcp/internal/ui"
)

func TestLateGrantCannotSurviveLockAndUnlock(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	const device, app = "device", "test"
	client := ui.Principal{ID: "local"}
	if err := s.Grant(client.ID, device, app, time.Minute, true, false); err != nil {
		t.Fatal(err)
	}
	path := s.leasePath(client.ID, device, app)
	var old Lease
	if err := Read(path, &old); err != nil {
		t.Fatal(err)
	}
	if err := s.Lock(device); err != nil {
		t.Fatal(err)
	}
	if err := s.Policy(client, device, app, "snapshot"); !errors.Is(err, ui.Denied) {
		t.Fatalf("locked device should also deny reads: %v", err)
	}
	if err := s.Unlock(device); err != nil {
		t.Fatal(err)
	}
	// Model a concurrent grant that completed its disk write after unlock.
	if err := Write(path, old); err != nil {
		t.Fatal(err)
	}
	if err := s.Policy(client, device, app, "click"); !errors.Is(err, ui.Denied) {
		t.Fatalf("the old grant became active: %v", err)
	}
	if err := s.Grant(client.ID, device, app, time.Minute, true, false); err != nil {
		t.Fatal(err)
	}
	if err := s.Policy(client, device, app, "click"); err != nil {
		t.Fatalf("the new grant did not work: %v", err)
	}
}

func TestLegacyPauseSurvivesUpgrade(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	if err := Write(s.lockPath("device"), struct{}{}); err != nil {
		t.Fatal(err)
	}
	err := s.Policy(ui.Principal{ID: "local"}, "device", "test", "snapshot")
	if !errors.Is(err, ui.Denied) {
		t.Fatalf("legacy pause did not block the read: %v", err)
	}
}
