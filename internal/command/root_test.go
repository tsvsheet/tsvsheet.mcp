package command

import (
	"bytes"
	"context"
	"io"
	"strings"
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
	cmd := Root(Env{Transport: noTransport{}, Out: stdout, Err: &logs, Version: "9.9.9"})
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
	cmd := Root(Env{Transport: noTransport{}, Out: &stdout, Err: io.Discard, Version: "9.9.9"})
	require.NoError(t, cmd.Run(t.Context(), []string{name, "--version"}))
	assert.Contains(t, stdout.String(), "9.9.9")
}

// The program writes the completion script of a shell, which cli has off by default.
func TestRootWritesACompletionScript(t *testing.T) {
	t.Parallel()
	var stdout bytes.Buffer
	cmd := Root(Env{Transport: noTransport{}, Out: &stdout, Err: io.Discard, Version: "9.9.9"})
	require.NoError(t, cmd.Run(t.Context(), []string{name, "completion", "bash"}))
	assert.Contains(t, stdout.String(), name)
}

// The program serves a real client over its transport, and it ends without an
// error when the client leaves.
func TestServesAClient(t *testing.T) {
	t.Parallel()
	near, far := mcp.NewInMemoryTransports()
	served := make(chan error, 1)
	go func() {
		served <- Root(Env{Transport: near, Out: io.Discard, Err: io.Discard, Version: "9.9.9"}).Run(t.Context(), []string{name})
	}()

	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	session, err := client.Connect(t.Context(), far, nil)
	require.NoError(t, err)
	assert.Equal(t, "9.9.9", session.InitializeResult().ServerInfo.Version)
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
	go func() {
		served <- Root(Env{Transport: near, Out: io.Discard, Err: io.Discard, Version: "9.9.9"}).Run(ctx, []string{name})
	}()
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
	err := Root(
		Env{Transport: noTransport{}, Out: failingWriter{}, Err: io.Discard, Version: "9.9.9"},
	).Run(t.Context(), []string{name, "--instructions"})
	require.ErrorIs(t, err, constants.ErrWriteInstructions)
	require.ErrorIs(t, err, errDiskFull)
}

// A client reads the output as messages, so an error of a flag writes nothing there.
func TestAWrongFlagLeavesTheOutputEmpty(t *testing.T) {
	t.Parallel()
	var out strings.Builder
	cmd := Root(Env{Transport: noTransport{}, Out: &out, Err: io.Discard, Version: "9.9.9"})
	require.Error(t, cmd.Run(t.Context(), []string{name, "--bogus"}))
	assert.Empty(t, out.String())
}

func TestAnArgumentIsRefused(t *testing.T) {
	t.Parallel()
	cmd := Root(Env{Transport: noTransport{}, Out: io.Discard, Err: io.Discard, Version: "9.9.9"})
	require.ErrorIs(t, cmd.Run(t.Context(), []string{name, "instructions"}), constants.ErrArguments)
}
