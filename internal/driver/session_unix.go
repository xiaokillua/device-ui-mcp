//go:build darwin || linux

package driver

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"runtime"
	"syscall"
	"time"
)

func desktopUnlocked(ctx context.Context) bool {
	if os.Getuid() == 0 {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if runtime.GOOS == "darwin" {
		info, err := os.Stat("/dev/console")
		if err != nil || int(info.Sys().(*syscall.Stat_t).Uid) != os.Getuid() {
			return false
		}
		data, err := exec.CommandContext(ctx, "/usr/sbin/ioreg", "-n", "Root", "-d", "1").Output()
		return err == nil && bytes.Contains(data, []byte(`"kCGSSessionOnConsoleKey"=Yes`)) &&
			bytes.Contains(data, []byte(`"kCGSessionLoginDoneKey"=Yes`)) &&
			!bytes.Contains(data, []byte(`"CGSSessionScreenIsLocked"=Yes`))
	}
	id := os.Getenv("XDG_SESSION_ID")
	if id == "" {
		id = "self"
	}
	data, err := exec.CommandContext(ctx, "/usr/bin/loginctl", "show-session", "-p", "Active", "-p", "LockedHint", "-p", "Type", "--", id).Output()
	return err == nil && bytes.Contains(data, []byte("Active=yes\n")) && bytes.Contains(data, []byte("LockedHint=no\n")) &&
		(bytes.Contains(data, []byte("Type=wayland\n")) || bytes.Contains(data, []byte("Type=x11\n")))
}
