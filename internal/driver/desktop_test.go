package driver

import (
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
)

func TestDesktopOutputLimit(t *testing.T) {
	b := &cappedBuffer{limit: 4}
	if _, err := io.Copy(b, struct{ io.Reader }{strings.NewReader("1234")}); err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(b, struct{ io.Reader }{strings.NewReader("5")}); err == nil || b.buf.String() != "1234" {
		t.Fatalf("output limit not enforced: %q, %v", b.buf.String(), err)
	}
}

func TestDesktopActionFailure(t *testing.T) {
	const bounds = `{"kind":"actionability_timeout","last_report":{"phase":"preflight","report":{"checks":[{"check":"visible","status":"unknown","reason":"bounds unavailable"},{"check":"editable","status":"pass"}]}}}`
	for _, tc := range []struct {
		name, code, command, delivery, details, want string
		notDelivered                                 bool
	}{
		{"missing bounds", "TIMEOUT", "set-value", "not_delivered", bounds, "action_not_delivered: the desktop driver could not verify the control was actionable; control bounds unavailable", true},
		{"other timeout", "TIMEOUT", "click", "not_delivered", `{"kind":"request_timeout"}`, errDesktopNotDelivered.Error(), true},
		{"different error", "ACTION_FAILED", "set-value", "not_delivered", bounds, errDesktopNotDelivered.Error(), true},
		{"uncertain delivery", "TIMEOUT", "set-value", "unknown", bounds, "driver_error: desktop operation failed", false},
		{"non-action command", "TIMEOUT", "snapshot", "not_delivered", bounds, "driver_error: desktop operation failed", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var reply envelope
			reply.Error.Code = tc.code
			reply.Error.Disposition.Delivery = tc.delivery
			reply.Error.Details = json.RawMessage(tc.details)
			err := reply.actionFailure(tc.command)
			if err.Error() != tc.want || errors.Is(err, errDesktopNotDelivered) != tc.notDelivered {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}
