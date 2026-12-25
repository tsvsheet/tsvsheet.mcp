package main

import (
	"bytes"
	"context"
	"io"
	"os"
	"syscall"
	"testing"

	app "github.com/gomatic/go-app"
	errs "github.com/gomatic/go-error"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v3"

	server "github.com/tsvsheet/tsvsheet.mcp/internal/app"
	"github.com/tsvsheet/tsvsheet.mcp/internal/constants"
)

// runMain runs the program, with action in place of its own unless action is nil,
// and returns its exit codes and its log. No client answers on its transport.
func runMain(t *testing.T, stdout io.Writer, action cli.ActionFunc, args ...string) ([]int, string) {
	t.Helper()
	var logs bytes.Buffer
	var codes []int
	cmd := createApp(noTransport{}, stdout, &logs)
	cmd.Writer = io.Discard
	if action != nil {
		cmd.Action = action
	}
	app.Run(t.Context(), cmd, append([]string{name}, args...), func(code int) { codes = append(codes, code) })
	return codes, logs.String()
}

const errNoTransport errs.Const = "no transport"

// noTransport refuses each connection, so a test sees an attempt to serve.
type noTransport struct{}

func (noTransport) Connect(context.Context) (mcp.Connection, error) { return nil, errNoTransport }

func TestVersion(t *testing.T) {
	t.Parallel()
	var stdout bytes.Buffer
	cmd := createApp(noTransport{}, io.Discard, io.Discard)
	cmd.Writer = &stdout
	require.NoError(t, cmd.Run(t.Context(), []string{name, "--version"}))
	assert.Contains(t, stdout.String(), "dev")
}

// The program serves a real client over its transport, and it ends without an
// error when the client leaves.
func TestServesAClient(t *testing.T) {
	t.Parallel()
	near, far := mcp.NewInMemoryTransports()
	served := make(chan error, 1)
	go func() { served <- createApp(near, io.Discard, io.Discard).Run(t.Context(), []string{name}) }()

	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	session, err := client.Connect(t.Context(), far, nil)
	require.NoError(t, err)
	assert.Equal(t, version, session.InitializeResult().ServerInfo.Version)
	tools, err := session.ListTools(t.Context(), nil)
	require.NoError(t, err)
	assert.Len(t, tools.Tools, 4)
	require.NoError(t, session.Close())
	require.NoError(t, <-served)
}

// A signal is a normal end of a server that a client uses.
func TestServingEndsWithoutAnErrorOnASignal(t *testing.T) {
	near, far := mcp.NewInMemoryTransports()
	ctx, cancel := context.WithCancel(t.Context())
	served := make(chan error, 1)
	go func() { served <- createApp(near, io.Discard, io.Discard).Run(ctx, []string{name}) }()
	_, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(t.Context(), far, nil)
	require.NoError(t, err)

	cancel()
	require.NoError(t, <-served)
}

func TestServeFailureIsReported(t *testing.T) {
	codes, logs := runMain(t, io.Discard, nil)
	assert.Equal(t, []int{1}, codes)
	assert.Contains(t, logs, name, "the failure names the command")
	assert.Contains(t, logs, errNoTransport.Error())
}

// TestInstructionsFlagPrintsAndServesNothing pins the flag's contract: it
// writes the server's advertised instructions to stdout and exits 0 without
// opening a transport, so it can be piped into an agent's configuration
// without a server ever starting.
func TestInstructionsFlagPrintsAndServesNothing(t *testing.T) {
	var out bytes.Buffer
	codes, logs := runMain(t, &out, nil, "--instructions")
	assert.Empty(t, codes)
	assert.Empty(t, logs)
	assert.Equal(t, string(server.Instructions()), out.String())
}

const errDiskFull errs.Const = "no space left on device"

// failingWriter fails every write, standing in for a full disk or a closed
// descriptor.
type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errDiskFull }

// TestInstructionsWriteFailureIsReported pins the fix for a defect an
// adversarial pass found: the flag exists to be redirected into a
// configuration file, so a write that does not land must not exit 0. A
// truncated config reported as success is worse than a failure, because the
// caller cannot tell it happened.
func TestInstructionsWriteFailureIsReported(t *testing.T) {
	codes, logs := runMain(t, failingWriter{}, nil, "--instructions")
	assert.Equal(t, []int{1}, codes)
	assert.Contains(t, logs, name, "the failure names the command")
	assert.Contains(t, logs, constants.ErrWriteInstructions.Error(),
		"and the specific sentinel, so a caller can tell a failed write from a transport fault")
}

// TestInstructionsWriteFailureCarriesItsSentinel pins the identity of the
// error, not merely that one occurred: a mutation swapping it for an unrelated
// sentinel previously survived.
func TestInstructionsWriteFailureCarriesItsSentinel(t *testing.T) {
	t.Parallel()
	err := createApp(noTransport{}, failingWriter{}, io.Discard).Run(t.Context(), []string{name, "--instructions"})
	require.ErrorIs(t, err, constants.ErrWriteInstructions)
	require.ErrorIs(t, err, errDiskFull)
}

// Ctrl-C and a plain kill both end the context of the running command.
func TestSignalsEndTheCommand(t *testing.T) {
	for _, tt := range []struct {
		name   string
		cause  string
		signal syscall.Signal
	}{
		{name: "SIGINT", signal: syscall.SIGINT, cause: "interrupt signal received"},
		{name: "SIGTERM", signal: syscall.SIGTERM, cause: "terminated signal received"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			wait := func(ctx context.Context, _ *cli.Command) error {
				if err := syscall.Kill(os.Getpid(), tt.signal); err != nil {
					return err
				}
				<-ctx.Done()
				return ctx.Err()
			}
			codes, logs := runMain(t, io.Discard, wait)
			assert.Equal(t, []int{1}, codes)
			assert.Contains(t, logs, tt.cause)
		})
	}
}

func TestMainRunsTheArguments(t *testing.T) {
	original := os.Args
	t.Cleanup(func() { os.Args = original })
	os.Args = []string{name, "--version"}
	assert.NotPanics(t, main)
}
