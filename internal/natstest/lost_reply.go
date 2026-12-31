package natstest

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/c360studio/semengine/natsclient"
)

// promptReturn is how soon a start must return once its context ends. It is well
// under the five seconds nats.go gives a JetStream request that has no deadline
// of its own, so a request made under another context cannot pass.
const promptReturn = 2 * time.Second

// libraryCleanup is the wait nats.go adds for one request that no caller can
// bound: closing a finished bucket listing deletes its consumer under a context
// of nats.go's own, five seconds at most (nats.go v1.56.0 jsm.go:1833-1839).
const libraryCleanup = 5 * time.Second

// CancelAtEachRequest starts a fresh component again and again. In each round one
// more of the requests the start sends never reaches the broker, so the start
// waits for a reply that never comes; its context is cancelled right then, and
// the start must return that context's error promptly. It ends with the round in
// which nothing was left to lose, and returns the subjects lost, in order.
//
// start gets a client of its own; it returns the stop of what it started, or nil.
func CancelAtEachRequest(
	t *testing.T, b *Broker, start func(context.Context, *natsclient.Client) (func(context.Context) error, error),
) []string {
	t.Helper()
	var order []string
	lost := map[string]int{} // subject -> how many of its requests earlier rounds lost
	for range 200 {
		subject := cancelAtNextRequest(t, b, lost, start)
		if subject == "" {
			return order
		}
		order = append(order, subject)
	}
	t.Fatalf("natstest: the start still sent new requests after %d rounds: %v", len(order), order)
	return nil
}

func cancelAtNextRequest(
	t *testing.T, b *Broker, lost map[string]int, start func(context.Context, *natsclient.Client) (func(context.Context) error, error),
) string {
	t.Helper()
	link := newLosingLink(t, b.URL, lost)
	defer link.close()
	client, err := connectNATSClient(t.Context(), link.url())
	if err != nil {
		t.Fatalf("natstest: connect through the losing link: %v", err)
	}
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.WithoutCancel(t.Context()), clientCloseBudget)
		defer cancel()
		_ = client.Close(closeCtx)
	}()

	type outcome struct {
		stop func(context.Context) error
		err  error
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan outcome, 1)
	link.arm()
	go func() {
		stop, err := start(ctx, client)
		done <- outcome{stop, err}
	}()

	var (
		subject string
		got     outcome
	)
	select {
	case subject = <-link.lost:
		cancel()
		ended := time.Now()
		got = <-done
		limit := promptReturn
		if strings.HasPrefix(subject, "$JS.API.CONSUMER.DELETE.KV_") {
			limit += libraryCleanup
		}
		if waited := time.Since(ended); waited > limit {
			t.Errorf("%s: the start returned %s after its context ended", subject, waited.Round(time.Millisecond))
		}
		if !errors.Is(got.err, context.Canceled) {
			t.Errorf("%s: start = %v, want context.Canceled", subject, got.err)
		}
	case got = <-done:
		if got.err != nil {
			t.Fatalf("natstest: a start that lost nothing failed: %v", got.err)
		}
	}
	if got.stop != nil {
		stopCtx, stopCancel := context.WithTimeout(context.WithoutCancel(t.Context()), clientCloseBudget)
		defer stopCancel()
		if err := got.stop(stopCtx); err != nil {
			t.Errorf("%s: stop: %v", subject, err)
		}
	}
	return subject
}

// losingLink forwards one client's connection to the broker, except for one
// request: the first, once armed, that no earlier round lost.
type losingLink struct {
	listener net.Listener
	broker   string
	lost     chan string

	mu    sync.Mutex
	armed bool
	past  map[string]int
	seen  map[string]int
	conns []net.Conn
}

func newLosingLink(t *testing.T, brokerURL string, past map[string]int) *losingLink {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("natstest: listen: %v", err)
	}
	l := &losingLink{
		listener: listener, broker: strings.TrimPrefix(brokerURL, "nats://"),
		lost: make(chan string, 1), past: past, seen: map[string]int{},
	}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go l.forward(conn)
		}
	}()
	return l
}

func (l *losingLink) url() string { return "nats://" + l.listener.Addr().String() }

func (l *losingLink) arm() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.armed = true
}

func (l *losingLink) close() {
	_ = l.listener.Close()
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, conn := range l.conns {
		_ = conn.Close()
	}
}

func (l *losingLink) forward(client net.Conn) {
	server, err := net.DialTimeout("tcp", l.broker, dialTimeout)
	if err != nil {
		_ = client.Close()
		return
	}
	l.mu.Lock()
	l.conns = append(l.conns, client, server)
	l.mu.Unlock()
	go func() { _, _ = io.Copy(client, server) }()

	from := bufio.NewReader(client)
	for {
		line, err := from.ReadString('\n')
		if err != nil {
			return
		}
		frame := []byte(line)
		subject, size := parsePublish(line)
		if size >= 0 {
			payload := make([]byte, size+len("\r\n"))
			if _, err := io.ReadFull(from, payload); err != nil {
				return
			}
			frame = append(frame, payload...)
		}
		if subject != "" && l.lose(subject) {
			continue
		}
		if _, err := server.Write(frame); err != nil {
			return
		}
	}
}

// parsePublish reads a NATS publish line. size is -1 for any other line; subject
// is empty unless the publish asks for a reply, "PUB subject reply size" or
// "HPUB subject reply headers size".
func parsePublish(line string) (subject string, size int) {
	fields := strings.Fields(line)
	if len(fields) < 3 || (fields[0] != "PUB" && fields[0] != "HPUB") {
		return "", -1
	}
	size, err := strconv.Atoi(fields[len(fields)-1])
	if err != nil {
		return "", -1
	}
	if withReply := map[string]int{"PUB": 4, "HPUB": 5}[fields[0]]; len(fields) == withReply {
		subject = fields[1]
	}
	return subject, size
}

// lose reports whether this request is the one the round loses. A consumer's
// pulls are its continuing work, not setup. A bucket read names its consumer at
// random, so those requests are counted by bucket.
func (l *losingLink) lose(subject string) bool {
	if strings.HasPrefix(subject, "$JS.API.CONSUMER.MSG.NEXT.") {
		return false
	}
	if tokens := strings.Split(subject, "."); len(tokens) > 5 && strings.HasPrefix(tokens[4], "KV_") {
		subject = strings.Join(tokens[:5], ".")
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.armed {
		return false
	}
	l.seen[subject]++
	if l.seen[subject] <= l.past[subject] {
		return false
	}
	l.armed = false
	l.past[subject]++
	l.lost <- subject
	return true
}
