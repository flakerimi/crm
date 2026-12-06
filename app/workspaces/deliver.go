package workspaces

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base32"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/flakerimi/weft/warp/data"
)

// The pace of deliveries (docs/webhooks.md, Delivery and retries); tests
// change them through SetWebhookPace and SetWebhookClient.
var (
	webhookPoll   atomic.Int64                    // how often the worker looks for due deliveries
	webhookWaits  atomic.Pointer[[]time.Duration] // the waits after the first to the eighth failed attempt
	webhookClient atomic.Pointer[http.Client]     // nil: the client that sends to public addresses alone
	afterQueue    func() error                    // a test's failure after the queue, inside the change
	beforeSettle  atomic.Pointer[func()]          // a test's pause between an attempt's answer and its record
)

func init() {
	webhookPoll.Store(int64(time.Second))
	waits := []time.Duration{10 * time.Second, time.Minute, 5 * time.Minute, 30 * time.Minute, 2 * time.Hour, 6 * time.Hour, 12 * time.Hour, 24 * time.Hour}
	webhookWaits.Store(&waits)
}

const (
	maxAttempts   = 9
	sendLimit     = 10 * time.Second
	lease         = time.Minute // how long a delivery being sent is kept from the next look
	maxRetryAfter = 24 * time.Hour
	batch         = 16
)

// The sentences a delivery's last_error says; none holds the address.
const (
	notPublic   = "This address is not public."
	noAnswer    = "No answer within 10 seconds."
	unreachable = "The address could not be reached."
)

var eventIDs = base32.StdEncoding.WithPadding(base32.NoPadding)

// queue writes the event of a change of resource (singular one) in workspace
// ws, and a delivery of it for each of the workspace's active webhooks that
// chose the resource and the action, in the change's own transaction.
func queue(ctx context.Context, db *data.DB, ws int64, resource, singular, action string, recordID int64) error {
	rows, err := db.Query(ctx, `SELECT id, url, resources, actions FROM webhooks WHERE workspace_id = ? AND active = ? AND removed_at IS NULL`, ws, true)
	if err != nil {
		return err
	}
	type hook struct {
		id  int64
		url string
	}
	var to []hook
	for rows.Next() {
		var h hook
		var resources, actions string
		if err := rows.Scan(&h.id, &h.url, &resources, &actions); err != nil {
			rows.Close()
			return err
		}
		if slices.Contains(strings.Split(resources, ","), resource) && slices.Contains(strings.Split(actions, ","), action) {
			to = append(to, h)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if len(to) > 0 {
		raw := make([]byte, 16)
		if _, err := rand.Read(raw); err != nil {
			return err
		}
		now := db.Now().UTC().Format(storedTime)
		res, err := db.Exec(ctx, `INSERT INTO webhook_events (created_at, updated_at, workspace_id, event_id, type, resource, action, record_id, occurred_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			now, now, ws, "evt_"+eventIDs.EncodeToString(raw), singular+"."+action, resource, action, recordID, now)
		if err != nil {
			return err
		}
		event, err := res.LastInsertId()
		if err != nil {
			return err
		}
		for _, h := range to {
			if _, err := db.Exec(ctx, `INSERT INTO webhook_deliveries (created_at, updated_at, workspace_id, webhook_id, event_row, url, state, attempts, last_status, last_error, next_at, claim) VALUES (?, ?, ?, ?, ?, ?, 'pending', 0, 0, '', ?, '')`,
				now, now, ws, h.id, event, h.url, now); err != nil {
				return err
			}
		}
	}
	if afterQueue != nil {
		return afterQueue()
	}
	return nil
}

// worker sends what is due until ctx ends.
type worker struct {
	db     *data.DB
	stop   context.CancelFunc
	done   sync.WaitGroup
	client *http.Client // the default: public addresses alone, no proxy, no redirects
}

func startWorker(db *data.DB) *worker {
	ctx, cancel := context.WithCancel(context.Background())
	w := &worker{db: db, stop: cancel, client: publicClient()}
	w.done.Add(1)
	go func() {
		defer w.done.Done()
		for {
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Duration(webhookPoll.Load())):
			}
			if err := w.sendDue(ctx); err != nil && ctx.Err() == nil {
				slog.Error("webhooks: the deliveries due could not be read", "err", err)
			}
		}
	}()
	return w
}

// Stop ends the worker, waiting for the attempts in flight.
func (w *worker) Stop() {
	w.stop()
	w.done.Wait()
}

// claimed is a delivery taken for one attempt, and the claim that attempt
// alone may settle.
type claimed struct {
	id    int64
	claim string
}

// sendDue takes the deliveries due, each under a claim of its own, keeps
// them from the next look for a lease, and sends each. A delivery whose
// attempt the server did not finish is due again when its lease ends: at
// least once, never none. A cancel or a replay clears the claim, so an
// attempt answered after either records nothing.
func (w *worker) sendDue(ctx context.Context) error {
	var due []claimed
	err := w.db.Tx(ctx, func(ctx context.Context) error {
		now := w.db.Now().UTC()
		rows, err := w.db.Query(ctx, `SELECT id FROM webhook_deliveries WHERE state = 'pending' AND next_at <= ? ORDER BY next_at, id LIMIT ?`, now.Format(storedTime), batch)
		if err != nil {
			return err
		}
		for rows.Next() {
			var d claimed
			if err := rows.Scan(&d.id); err != nil {
				rows.Close()
				return err
			}
			raw := make([]byte, 12)
			if _, err := rand.Read(raw); err != nil {
				rows.Close()
				return err
			}
			d.claim = hex.EncodeToString(raw)
			due = append(due, d)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, d := range due {
			if _, err := w.db.Exec(ctx, `UPDATE webhook_deliveries SET next_at = ?, claim = ? WHERE id = ?`, now.Add(lease).Format(storedTime), d.claim, d.id); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	var sending sync.WaitGroup
	for _, d := range due {
		sending.Add(1)
		go func() {
			defer sending.Done()
			if err := w.send(ctx, d); err != nil && ctx.Err() == nil {
				slog.Error("webhooks: a delivery could not be recorded", "delivery", d.id, "err", err)
			}
		}()
	}
	sending.Wait()
	return nil
}

// outcome is how one attempt went.
type outcome struct {
	status     int
	err        string
	ok, retry  bool
	retryAfter time.Duration
}

// send makes one attempt of delivery d and records how it went.
func (w *worker) send(ctx context.Context, d claimed) error {
	var (
		url, secret, eventID, typ, resource, action, occurred string
		ws, recID                                             int64
		attempts                                              int
	)
	err := w.db.QueryRow(ctx, `SELECT d.url, d.attempts, h.secret, e.event_id, e.type, e.workspace_id, e.resource, e.action, e.record_id, e.occurred_at
		FROM webhook_deliveries d JOIN webhooks h ON h.id = d.webhook_id JOIN webhook_events e ON e.id = d.event_row WHERE d.id = ? AND d.state = 'pending' AND d.claim = ?`, d.id, d.claim).
		Scan(&url, &attempts, &secret, &eventID, &typ, &ws, &resource, &action, &recID, &occurred)
	if errors.Is(err, sql.ErrNoRows) {
		return nil // cancelled or replayed since it was taken
	}
	if err != nil {
		return err
	}
	body, err := json.Marshal(WebhookEvent{ID: eventID, Type: typ, WorkspaceID: ws, Resource: resource, Action: action, RecordID: recID, OccurredAt: parsed(occurred)})
	if err != nil {
		return err
	}
	o := w.attempt(ctx, url, secret, eventID, body)
	if fn := beforeSettle.Load(); fn != nil {
		(*fn)()
	}
	if ctx.Err() != nil {
		return nil // the server is stopping: the lease brings it back
	}
	return w.settle(ctx, d, ws, attempts+1, o)
}

// attempt posts body, signed, to url.
func (w *worker) attempt(ctx context.Context, url, secret, eventID string, body []byte) outcome {
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(ts + "."))
	mac.Write(body)
	ctx, cancel := context.WithTimeout(ctx, sendLimit)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return outcome{err: unreachable}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "CRM-Webhooks/1")
	req.Header.Set("Webhook-Id", eventID)
	req.Header.Set("Webhook-Timestamp", ts)
	req.Header.Set("Webhook-Signature", "v1="+hex.EncodeToString(mac.Sum(nil)))

	client := w.client
	if c := webhookClient.Load(); c != nil {
		own := *c
		own.CheckRedirect = noRedirects
		client = &own
	}
	res, err := client.Do(req)
	switch {
	case errors.Is(err, errNotPublic):
		return outcome{err: notPublic}
	case err != nil && errors.Is(err, context.DeadlineExceeded):
		return outcome{err: noAnswer, retry: true}
	case err != nil:
		return outcome{err: unreachable, retry: true}
	}
	defer res.Body.Close()
	o := outcome{status: res.StatusCode}
	switch s := res.StatusCode; {
	case s >= 200 && s < 300:
		o.ok = true
		return o
	case s == 408 || s == 425 || s == 429 || s >= 500:
		o.retry = true
		if s == 429 || s == 503 {
			o.retryAfter = retryAfter(res.Header.Get("Retry-After"))
		}
	}
	o.err = fmt.Sprintf("The address answered %d.", res.StatusCode)
	return o
}

// settle records attempt n of delivery d under its claim; a delivery
// cancelled or replayed meanwhile has another claim, or none, and is left as
// it is now.
func (w *worker) settle(ctx context.Context, d claimed, ws int64, n int, o outcome) error {
	id, claim := d.id, d.claim
	now := w.db.Now().UTC()
	if o.ok {
		_, err := w.db.Exec(ctx, `UPDATE webhook_deliveries SET state = 'delivered', attempts = ?, last_status = ?, last_error = '', delivered_at = ?, claim = '' WHERE id = ? AND state = 'pending' AND claim = ?`,
			n, o.status, now.Format(storedTime), id, claim)
		return err
	}
	if o.retry && n < maxAttempts {
		wait := waitAfter(n)
		if o.retryAfter > wait {
			wait = min(o.retryAfter, maxRetryAfter)
		}
		_, err := w.db.Exec(ctx, `UPDATE webhook_deliveries SET attempts = ?, last_status = ?, last_error = ?, next_at = ?, claim = '' WHERE id = ? AND state = 'pending' AND claim = ?`,
			n, o.status, o.err, now.Add(wait).Format(storedTime), id, claim)
		return err
	}
	return w.db.Tx(ctx, func(ctx context.Context) error {
		res, err := w.db.Exec(ctx, `UPDATE webhook_deliveries SET state = 'failed', attempts = ?, last_status = ?, last_error = ?, claim = '' WHERE id = ? AND state = 'pending' AND claim = ?`, n, o.status, o.err, id, claim)
		if err != nil {
			return err
		}
		if changed, _ := res.RowsAffected(); changed == 0 {
			return nil
		}
		var hook int64
		var url string
		if err := w.db.QueryRow(ctx, `SELECT d.webhook_id, d.url FROM webhook_deliveries d WHERE d.id = ?`, id).Scan(&hook, &url); err != nil {
			return err
		}
		return record(ctx, w.db, ws, "system", "delivery.failed", fmt.Sprintf("delivery %d of webhook %d %s: %s", id, hook, redacted(url), o.err))
	})
}

// waitAfter is the wait after failed attempt n (from 1).
func waitAfter(n int) time.Duration {
	waits := *webhookWaits.Load()
	if len(waits) == 0 {
		return time.Second
	}
	return waits[min(n, len(waits))-1]
}

// retryAfter reads a Retry-After of seconds or of an HTTP date; 0 when there
// is none or it does not parse.
func retryAfter(v string) time.Duration {
	if v == "" {
		return 0
	}
	if s, err := strconv.Atoi(v); err == nil && s > 0 {
		return time.Duration(s) * time.Second
	}
	if t, err := http.ParseTime(v); err == nil {
		return time.Until(t)
	}
	return 0
}

func noRedirects(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

var errNotPublic = errors.New(notPublic)

// publicClient sends to public addresses alone: each address a name
// resolves to is checked as it is dialed, so a name cannot point a webhook
// at the server's own network. It uses no proxy and follows no redirect.
func publicClient() *http.Client {
	dialer := &net.Dialer{Timeout: sendLimit, Control: func(_, address string, _ syscall.RawConn) error {
		host, _, err := net.SplitHostPort(address)
		if err != nil {
			return errNotPublic
		}
		ip, err := netip.ParseAddr(host)
		if err != nil || !public(ip) {
			return errNotPublic
		}
		return nil
	}}
	return &http.Client{
		Transport: &http.Transport{
			Proxy:               nil,
			DialContext:         dialer.DialContext,
			TLSHandshakeTimeout: sendLimit,
			MaxIdleConns:        16,
			IdleConnTimeout:     90 * time.Second,
		},
		CheckRedirect: noRedirects,
	}
}

// sharedAddressSpace is 100.64.0.0/10, a carrier's own network.
var sharedAddressSpace = netip.MustParsePrefix("100.64.0.0/10")

// public reports whether ip is an address on the internet at large.
func public(ip netip.Addr) bool {
	ip = ip.Unmap()
	return ip.IsGlobalUnicast() && !ip.IsPrivate() && !ip.IsLoopback() && !ip.IsLinkLocalUnicast() && !sharedAddressSpace.Contains(ip)
}
