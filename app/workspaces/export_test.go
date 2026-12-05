package workspaces

import "time"

// SetHeartbeat makes a live stream's heartbeat d, for a test that cannot
// wait 25 seconds, and returns the function that puts it back.
func SetHeartbeat(d time.Duration) func() {
	was := heartbeat
	heartbeat = d
	return func() { heartbeat = was }
}

// SetBeforeWrite has fn run once, in the next invitation or membership
// change, after its request is read and before its transaction begins: where
// a demotion committed by another request lands. It returns what clears it.
func SetBeforeWrite(fn func()) func() {
	beforeWrite = func() {
		beforeWrite = nil
		fn()
	}
	return func() { beforeWrite = nil }
}
