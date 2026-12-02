//go:build !darwin && !linux && !windows

package driver

import "context"

func desktopUnlocked(context.Context) bool { return false }
