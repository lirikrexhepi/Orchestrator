//go:build !windows

package process

import "time"

func StartedLaterWork(int, time.Duration) bool { return true }
