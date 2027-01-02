// Package backup holds the operator commands that copy a SemTeams deployment
// (`semteams backup`), bring a copy back (`semteams restore`) and write its work
// to a file that other programs read (`semteams export`).
//
// A backup is NATS's own snapshot of every JetStream stream, so a new bucket is
// backed up without a change here. leftOut names the few streams that are not.
package backup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/nats-io/nats.go"
)

const envNATSURLs = "SEMTEAMS_NATS_URLS"

// Usage describes the commands, for --help.
const Usage = `Commands (the address of the NATS server comes from SEMTEAMS_NATS_URLS):
  backup <dir>    Copy everything SemTeams stores to a new directory.
                  Stop SemTeams first and leave NATS running. The command fails if
                  it sees a change, but it cannot prove that SemTeams is stopped.
  restore <dir>   Bring a backup back. The NATS server must be empty, and SemTeams
                  must not be running on it.
  export <file>   Write work items, goals, links and costs to a new JSON-LD file.
`

// IsCommand reports whether a first argument names one of the commands.
func IsCommand(arg string) bool {
	return arg == "backup" || arg == "restore" || arg == "export"
}

// Run runs the command in args[0] on the path in args[1]. It reports progress to
// out, one line for each stream.
func Run(ctx context.Context, args []string, version string, out io.Writer) error {
	if len(args) == 2 && (args[1] == "--help" || args[1] == "-h") {
		_, err := fmt.Fprint(out, Usage)
		return err
	}
	if len(args) != 2 || !IsCommand(args[0]) || args[1] == "" || strings.HasPrefix(args[1], "-") {
		return fmt.Errorf("a command and one path are needed\n\n%s", Usage)
	}
	url := os.Getenv(envNATSURLs)
	if url == "" {
		return fmt.Errorf("%s is not set: it names the NATS server to use", envNATSURLs)
	}
	command, path := args[0], args[1]
	if command == "export" {
		return exportWork(ctx, url, path, out)
	}

	ctx, nc, err := connect(ctx, url)
	if err != nil {
		return err
	}
	defer nc.Close()
	if command == "backup" {
		err = takeBackup(ctx, nc, path, version, out)
	} else {
		err = restoreBackup(ctx, nc, path, version, out)
	}
	// A lost connection ends ctx, and its cause says more than the "context
	// canceled" that the interrupted step returns.
	if cause := context.Cause(ctx); err != nil && cause != nil {
		return fmt.Errorf("%w (%w)", err, cause)
	}
	return err
}

// connect returns a connection and a context that ends when the caller's does
// or when the connection is lost: NATS's copy protocol would otherwise wait for
// a server that is gone.
func connect(ctx context.Context, url string) (context.Context, *nats.Conn, error) {
	ctx, cancel := context.WithCancelCause(ctx)
	nc, err := nats.Connect(url, nats.Name("semteams-backup"), nats.NoReconnect(),
		nats.ClosedHandler(func(*nats.Conn) { cancel(errors.New("the connection to NATS was lost")) }))
	if err != nil {
		cancel(nil)
		return nil, nil, fmt.Errorf("connect to the NATS server in %s: %w", envNATSURLs, err)
	}
	// Closing the connection also ends a request that waits without ctx, such as
	// the last step of a restore, which waits up to an hour.
	context.AfterFunc(ctx, nc.Close)
	return ctx, nc, nil
}
