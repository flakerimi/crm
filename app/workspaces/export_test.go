package workspaces

import "time"

// SetHeartbeat makes a live stream's heartbeat d, for a test that cannot
// wait 25 seconds, and returns the function that puts it back.
func SetHeartbeat(d time.Duration) func() {
	was := heartbeat
	heartbeat = d
	return func() { heartbeat = was }
}
