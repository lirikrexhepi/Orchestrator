//go:build !windows

package presence

import "time"

func userIdleDuration() (time.Duration, bool) {
	return 0, false
}
