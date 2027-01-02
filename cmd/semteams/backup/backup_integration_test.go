//go:build integration

package backup

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nats-io/nats.go/jetstream"
	"github.com/stretchr/testify/require"

	"github.com/c360studio/semteams/internal/natstest"
)

const configBucket = "semengine_config_acme_dep"

// writerFunc lets a test act between two streams of a copy: the commands
// report each stream as soon as it is done.
type writerFunc func(line string)

func (f writerFunc) Write(p []byte) (int, error) {
	f(string(p))
	return len(p), nil
}

func testContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	t.Cleanup(cancel)
	return ctx
}

func jetStream(t *testing.T, b *natstest.Broker) jetstream.JetStream {
	t.Helper()
	js, err := b.Client.JetStream()
	require.NoError(t, err)
	return js
}

func putKey(t *testing.T, js jetstream.JetStream, bucket, key, value string) {
	t.Helper()
	kv, err := js.KeyValue(testContext(t), bucket)
	require.NoError(t, err)
	_, err = kv.PutString(testContext(t), key, value)
	require.NoError(t, err)
}

// seedDeployment stores what a small deployment holds: its identity, a bucket
// that the backup code does not name, an object, a stream with a durable
// consumer, and a log stream that a backup leaves out.
func seedDeployment(t *testing.T, b *natstest.Broker) jetstream.JetStream {
	t.Helper()
	ctx, js := testContext(t), jetStream(t, b)
	for _, cfg := range []jetstream.KeyValueConfig{{Bucket: configBucket, History: 5}, {Bucket: "ZZ_UNLISTED", History: 5}} {
		_, err := js.CreateKeyValue(ctx, cfg)
		require.NoError(t, err)
	}
	putKey(t, js, configBucket, "platform_identity", `{"org":"acme","stem":"dep","id":"dep-1a2b3c"}`)
	putKey(t, js, "ZZ_UNLISTED", "gone", "x")
	putKey(t, js, "ZZ_UNLISTED", "task", "first")
	putKey(t, js, "ZZ_UNLISTED", "task", "second")

	objects, err := js.CreateObjectStore(ctx, jetstream.ObjectStoreConfig{Bucket: "DOCS"})
	require.NoError(t, err)
	_, err = objects.PutString(ctx, "quote", strings.Repeat("motor ", 50_000))
	require.NoError(t, err)

	queue, err := js.CreateStream(ctx, jetstream.StreamConfig{Name: "QUEUE", Subjects: []string{"queue.>"}, MaxAge: time.Hour})
	require.NoError(t, err)
	_, err = queue.CreateConsumer(ctx, jetstream.ConsumerConfig{Durable: "worker", AckPolicy: jetstream.AckExplicitPolicy})
	require.NoError(t, err)
	_, err = js.CreateStream(ctx, jetstream.StreamConfig{Name: "LOGS", Subjects: []string{"logs.>"}})
	require.NoError(t, err)
	for _, subject := range []string{"queue.one", "queue.two", "logs.one"} {
		_, err = js.Publish(ctx, subject, []byte(subject))
		require.NoError(t, err)
	}
	return js
}

func runCommand(t *testing.T, url string, out io.Writer, args ...string) error {
	t.Helper()
	t.Setenv("SEMTEAMS_NATS_URLS", url)
	return Run(testContext(t), args, "v-test", out)
}

func newBackup(t *testing.T, url string) (string, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "backup")
	var out bytes.Buffer
	require.NoError(t, runCommand(t, url, &out, "backup", dir))
	return dir, out.String()
}

func streamNames(t *testing.T, js jetstream.JetStream) []string {
	t.Helper()
	names := []string{}
	lister := js.StreamNames(testContext(t))
	for name := range lister.Name() {
		names = append(names, name)
	}
	require.NoError(t, lister.Err())
	return names
}

// stored reads every message a stream still holds, as one line each.
func stored(t *testing.T, js jetstream.JetStream, name string) []string {
	t.Helper()
	ctx := testContext(t)
	stream, err := js.Stream(ctx, name)
	require.NoError(t, err)
	info, err := stream.Info(ctx)
	require.NoError(t, err)
	var lines []string
	for seq := info.State.FirstSeq; seq <= info.State.LastSeq; seq++ {
		msg, err := stream.GetMsg(ctx, seq)
		if err != nil {
			require.ErrorIs(t, err, jetstream.ErrMsgNotFound)
			continue
		}
		line, err := json.Marshal([]any{msg.Sequence, msg.Time, msg.Subject, msg.Header, msg.Data})
		require.NoError(t, err)
		lines = append(lines, string(line))
	}
	return lines
}

// spec: backup-and-export / A backup holds all stored state or fails
// spec: backup-and-export / A backup is private and says what it leaves out
// spec: backup-and-export / Restore fills an empty deployment and checks the result
func TestBackupAndRestoreKeepEveryRecord(t *testing.T) {
	source, target := natstest.New(t), natstest.New(t)
	js := seedDeployment(t, source)
	dir, output := newBackup(t, source.URL)

	for _, want := range []string{"dep-1a2b3c", "configuration file", "portfolio file", "sign-in file", "secrets", "report files"} {
		require.Contains(t, output, want)
	}
	require.NoError(t, filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		require.NoError(t, err)
		info, err := entry.Info()
		require.NoError(t, err)
		require.Zero(t, info.Mode().Perm()&0o077, "%s can be read by other users", path)
		return nil
	}))

	var out bytes.Buffer
	require.NoError(t, runCommand(t, target.URL, &out, "restore", dir))
	require.Contains(t, out.String(), "QUEUE (1h0m0s)")
	require.Contains(t, out.String(), "dep-1a2b3c")
	restored := jetStream(t, target)
	kept := []string{"KV_" + configBucket, "KV_ZZ_UNLISTED", "OBJ_DOCS", "QUEUE"}
	require.ElementsMatch(t, kept, streamNames(t, restored))
	for _, name := range kept {
		want := stored(t, js, name)
		require.NotEmpty(t, want)
		require.Equal(t, want, stored(t, restored, name), name)
	}
	_, err := restored.Consumer(testContext(t), "QUEUE", "worker")
	require.NoError(t, err)
}

// spec: backup-and-export / A backup holds all stored state or fails
func TestBackupFailsWhenSomethingChangesDuringTheCopy(t *testing.T) {
	for _, tc := range []struct {
		name, stream string
		change       func(t *testing.T, js jetstream.JetStream)
	}{
		{"a record written", "KV_ZZ_UNLISTED", func(t *testing.T, js jetstream.JetStream) {
			putKey(t, js, "ZZ_UNLISTED", "task", "third")
		}},
		{"a key deleted", "KV_ZZ_UNLISTED", func(t *testing.T, js jetstream.JetStream) {
			kv, err := js.KeyValue(testContext(t), "ZZ_UNLISTED")
			require.NoError(t, err)
			require.NoError(t, kv.Delete(testContext(t), "gone"))
		}},
		{"an object deleted", "OBJ_DOCS", func(t *testing.T, js jetstream.JetStream) {
			objects, err := js.ObjectStore(testContext(t), "DOCS")
			require.NoError(t, err)
			require.NoError(t, objects.Delete(testContext(t), "quote"))
		}},
		{"a consumer that moves on", "QUEUE", func(t *testing.T, js jetstream.JetStream) {
			consumer, err := js.Consumer(testContext(t), "QUEUE", "worker")
			require.NoError(t, err)
			msg, err := consumer.Next()
			require.NoError(t, err)
			require.NoError(t, msg.DoubleAck(testContext(t)))
		}},
		{"a bucket added", "KV_LATE", func(t *testing.T, js jetstream.JetStream) {
			_, err := js.CreateKeyValue(testContext(t), jetstream.KeyValueConfig{Bucket: "LATE"})
			require.NoError(t, err)
		}},
		{"a bucket removed", "KV_ZZ_UNLISTED", func(t *testing.T, js jetstream.JetStream) {
			require.NoError(t, js.DeleteKeyValue(testContext(t), "ZZ_UNLISTED"))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := natstest.New(t)
			js := seedDeployment(t, b)
			dir := filepath.Join(t.TempDir(), "backup")
			var once sync.Once
			out := writerFunc(func(line string) {
				// QUEUE is the last stream in name order, so every stream has been copied.
				if strings.Contains(line, "QUEUE") || (tc.name == "a bucket removed" && strings.Contains(line, "ZZ_UNLISTED")) {
					once.Do(func() { tc.change(t, js) })
				}
			})
			err := runCommand(t, b.URL, out, "backup", dir)
			require.ErrorContains(t, err, tc.stream)
			require.ErrorContains(t, err, "stop SemTeams")
			require.NoFileExists(t, filepath.Join(dir, "manifest.json"))
		})
	}
}

// cuttableProxy forwards to a broker until cut drops every connection and
// refuses new ones, which is what a client sees when the server stops.
func cuttableProxy(t *testing.T, url string) (string, func()) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	var mu sync.Mutex
	conns := []net.Conn{}
	cut := func() {
		_ = listener.Close()
		mu.Lock()
		defer mu.Unlock()
		for _, c := range conns {
			_ = c.Close()
		}
	}
	t.Cleanup(cut)
	go func() {
		for {
			client, err := listener.Accept()
			if err != nil {
				return
			}
			server, err := net.Dial("tcp", strings.TrimPrefix(url, "nats://"))
			if err != nil {
				_ = client.Close()
				return
			}
			mu.Lock()
			conns = append(conns, client, server)
			mu.Unlock()
			go func() { _, _ = io.Copy(server, client) }()
			go func() { _, _ = io.Copy(client, server) }()
		}
	}()
	return "nats://" + listener.Addr().String(), cut
}

// spec: backup-and-export / A backup holds all stored state or fails
// spec: backup-and-export / Restore fills an empty deployment and checks the result
func TestLosingNATSPartWayIsAnError(t *testing.T) {
	source, target := natstest.New(t), natstest.New(t)
	seedDeployment(t, source)
	dir, _ := newBackup(t, source.URL)

	url, cut := cuttableProxy(t, source.URL)
	unfinished := filepath.Join(t.TempDir(), "backup")
	err := runCommand(t, url, writerFunc(func(string) { cut() }), "backup", unfinished)
	require.Error(t, err)
	require.NoFileExists(t, filepath.Join(unfinished, "manifest.json"))

	url, cut = cuttableProxy(t, target.URL)
	err = runCommand(t, url, writerFunc(func(line string) {
		if strings.Contains(line, "OBJ_DOCS") {
			cut()
		}
	}), "restore", dir)
	require.ErrorContains(t, err, "delete its NATS storage")
}

// spec: backup-and-export / A backup holds all stored state or fails
func TestAnInterruptedBackupHasNoManifest(t *testing.T) {
	b := natstest.New(t)
	seedDeployment(t, b)
	dir := filepath.Join(t.TempDir(), "backup")
	t.Setenv("SEMTEAMS_NATS_URLS", b.URL)
	ctx, interrupt := context.WithCancel(testContext(t))
	err := Run(ctx, []string{"backup", dir}, "v-test", writerFunc(func(string) { interrupt() }))
	require.ErrorIs(t, err, context.Canceled)
	require.NoFileExists(t, filepath.Join(dir, "manifest.json"))
	require.NoDirExists(t, filepath.Join(dir, "streams"), "a failed backup leaves private data behind")
}

// spec: backup-and-export / A backup starts only from a SemTeams server
func TestBackupRefusesTheWrongServerAndAUsedDirectory(t *testing.T) {
	b := natstest.New(t)
	dir := filepath.Join(t.TempDir(), "backup")

	require.ErrorContains(t, runCommand(t, "", io.Discard, "backup", dir), "SEMTEAMS_NATS_URLS")
	require.NoDirExists(t, dir)
	_, err := b.CreateKVBucket(testContext(t), "SOMEONE_ELSES")
	require.NoError(t, err)
	require.ErrorContains(t, runCommand(t, b.URL, io.Discard, "backup", dir), "no SemTeams configuration")
	require.NoDirExists(t, dir)

	seedDeployment(t, b)
	used := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(used, "mine.txt"), []byte("keep"), 0o600))
	require.ErrorContains(t, runCommand(t, b.URL, io.Discard, "backup", used), "not empty")
	entries, err := os.ReadDir(used)
	require.NoError(t, err)
	require.Len(t, entries, 1)
}

// spec: backup-and-export / Restore checks the backup before it writes
func TestRestoreRefusesADamagedBackup(t *testing.T) {
	source, target := natstest.New(t), natstest.New(t)
	seedDeployment(t, source)
	// QUEUE is the last stream in name order: a restore that does not check
	// first would have filled the others before it finds the damage.
	archive := filepath.Join("streams", "QUEUE", "stream.arc.s2")
	for _, tc := range []struct {
		name, want string
		damage     func(t *testing.T, dir string)
	}{
		{"a store is missing", "QUEUE", func(t *testing.T, dir string) {
			require.NoError(t, os.RemoveAll(filepath.Join(dir, "streams", "QUEUE")))
		}},
		{"one byte changed", "QUEUE", func(t *testing.T, dir string) {
			data, err := os.ReadFile(filepath.Join(dir, archive))
			require.NoError(t, err)
			data[len(data)/2] ^= 1
			require.NoError(t, os.WriteFile(filepath.Join(dir, archive), data, 0o600))
		}},
		{"a file cut short", "QUEUE", func(t *testing.T, dir string) {
			require.NoError(t, os.Truncate(filepath.Join(dir, archive), 20))
		}},
		{"a file added", "extra", func(t *testing.T, dir string) {
			require.NoError(t, os.WriteFile(filepath.Join(dir, "streams", "extra"), nil, 0o600))
		}},
		{"no manifest", "not finished", func(t *testing.T, dir string) {
			require.NoError(t, os.Remove(filepath.Join(dir, "manifest.json")))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir, _ := newBackup(t, source.URL)
			tc.damage(t, dir)
			require.ErrorContains(t, runCommand(t, target.URL, io.Discard, "restore", dir), tc.want)
			require.Empty(t, streamNames(t, jetStream(t, target)))
		})
	}
}

// spec: backup-and-export / Restore fills an empty deployment and checks the result
func TestRestoreRefusesAServerInUse(t *testing.T) {
	source, target := natstest.New(t), natstest.New(t)
	seedDeployment(t, source)
	dir, _ := newBackup(t, source.URL)
	_, err := target.CreateKVBucket(testContext(t), "LIVE")
	require.NoError(t, err)
	js := jetStream(t, target)
	putKey(t, js, "LIVE", "k", "v")
	before := stored(t, js, "KV_LIVE")

	require.ErrorContains(t, runCommand(t, target.URL, io.Discard, "restore", dir), "KV_LIVE")
	require.Equal(t, []string{"KV_LIVE"}, streamNames(t, js))
	require.Equal(t, before, stored(t, js, "KV_LIVE"))
}

// spec: backup-and-export / Restore fills an empty deployment and checks the result
func TestLateRestoreKeepsAnExpiredStreamsPosition(t *testing.T) {
	const limit = 2 * time.Second
	source, target := natstest.New(t), natstest.New(t)
	js, ctx := seedDeployment(t, source), testContext(t)
	stream, err := js.CreateStream(ctx, jetstream.StreamConfig{Name: "SHORT", Subjects: []string{"short.>"}, MaxAge: limit})
	require.NoError(t, err)
	_, err = stream.CreateConsumer(ctx, jetstream.ConsumerConfig{Durable: "reader", AckPolicy: jetstream.AckExplicitPolicy})
	require.NoError(t, err)
	for range 3 {
		_, err = js.Publish(ctx, "short.x", []byte("x"))
		require.NoError(t, err)
	}
	dir, _ := newBackup(t, source.URL)
	require.Eventually(t, func() bool {
		info, err := stream.Info(ctx)
		return err == nil && info.State.Msgs == 0
	}, 20*time.Second, 50*time.Millisecond, "the messages never expired")

	var out bytes.Buffer
	require.NoError(t, runCommand(t, target.URL, &out, "restore", dir))
	require.Contains(t, out.String(), "SHORT (2s)")
	restored, err := jetStream(t, target).Stream(ctx, "SHORT")
	require.NoError(t, err)
	info, err := restored.Info(ctx)
	require.NoError(t, err)
	require.EqualValues(t, 3, info.State.LastSeq)
	_, err = restored.Consumer(ctx, "reader")
	require.NoError(t, err)
}
