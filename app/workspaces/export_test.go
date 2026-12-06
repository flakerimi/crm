package workspaces

import (
	"net/http"
	"time"
)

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

// SetWebhookClient has deliveries sent with c, such as an httptest TLS
// server's client, in place of the client that refuses addresses that are
// not public; it returns what puts the default back.
func SetWebhookClient(c *http.Client) func() {
	was := webhookClient
	webhookClient = c
	return func() { webhookClient = was }
}

// SetWebhookPace makes the worker look for due deliveries every poll and
// wait waits between attempts, for a test that cannot wait minutes; it
// returns what puts both back.
func SetWebhookPace(poll time.Duration, waits ...time.Duration) func() {
	wasPoll, wasWaits := webhookPoll, webhookWaits
	webhookPoll, webhookWaits = poll, waits
	return func() { webhookPoll, webhookWaits = wasPoll, wasWaits }
}

// SetAfterQueue has fn run inside each change's transaction right after its
// event is queued; an error from it rolls the change back. nil clears it.
func SetAfterQueue(fn func() error) func() {
	afterQueue = fn
	return func() { afterQueue = nil }
}
