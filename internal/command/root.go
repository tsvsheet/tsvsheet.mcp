// Package command holds the command line of the program. It connects the MCP server to the
// arguments and the streams of a process.
package command

import (
	"context"
	"errors"
	"io"
	"log/slog"

	app "github.com/gomatic/go-app"
	"github.com/gomatic/go-log"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/urfave/cli/v3"

	server "github.com/tsvsheet/tsvsheet.mcp/internal/app"
	"github.com/tsvsheet/tsvsheet.mcp/internal/constants"
)

// Env is what the program takes from its process.
type Env struct {
	Transport mcp.Transport
	Out       io.Writer
	Err       io.Writer
	Version   string
}

const (
	name  = `tsvsheet-mcp`
	usage = `Model Context Protocol server exposing the tsvsheet engine over stdio.`

	description = `tsvsheet-mcp is the Model Context Protocol (MCP) server for tsvsheet.

It speaks MCP over stdio (JSON-RPC) so AI agents can compute and inspect .tsvt
spreadsheets. A .tsvt is a single TAB-separated grid whose cells are literal
values or =formulas addressing other cells in A1 notation.

Tools:
  tsvsheet_render   compute the sheet and render the grid (tsv, csv, html, markdown)
  tsvsheet_check    report static diagnostics for the sheet
  tsvsheet_explain  explain one cell: value, formula, and the inputs it reads
  tsvsheet_eval     compute a single formula and return its value`
)

// flagInstructions names the flag that prints the server's usage guidance
// instead of serving — the text an agent is given at initialize, so it can be
// piped into a configuration without starting anything.
const flagInstructions = "instructions"

// serve returns the root Action: with --instructions it prints the guidance to
// stdout and returns; otherwise it builds the MCP server and serves it over
// the transport until the context is cancelled or the client disconnects.
func serve(env Env) cli.ActionFunc {
	return func(ctx context.Context, c *cli.Command) error {
		if c.Args().Present() {
			return constants.ErrArguments.With(nil, c.Args().First())
		}
		if !c.Bool(flagInstructions) {
			return serveUntilDone(ctx, env)
		}
		// The write is checked: the flag exists to be redirected into a
		// configuration file, and a truncated file reported as success is
		// worse than a failure — the caller cannot tell it happened.
		if _, err := io.WriteString(env.Out, string(server.Instructions())); err != nil {
			return constants.ErrWriteInstructions.With(err)
		}
		return nil
	}
}

// serveUntilDone serves until the client disconnects or ctx ends. Both are a
// normal end: a client stops its server with a signal.
func serveUntilDone(ctx context.Context, env Env) error {
	err := server.Run(ctx, server.NewServer(server.Version(env.Version)), env.Transport)
	if !errors.Is(err, ctx.Err()) {
		return err
	}
	return nil
}

// Root returns the command. Its action serves MCP over the transport, and its log goes to
// env.Err, because env.Out carries the protocol.
func Root(env Env) *cli.Command {
	return &cli.Command{
		Name:                  name,
		Usage:                 usage,
		Description:           description,
		Version:               env.Version,
		EnableShellCompletion: true,
		Writer:                env.Out,
		ErrWriter:             env.Err,
		OnUsageError:          usageError,
		Flags: []cli.Flag{
			&cli.BoolFlag{
				Name:    flagInstructions,
				Sources: cli.EnvVars("TSVSHEET_MCP_INSTRUCTIONS"),
				Usage:   "print the usage instructions this server gives an agent, then exit",
			},
		},
		Before: app.LoggerBefore(func(*cli.Command) *slog.Logger { return log.LoggerConfig{}.NewLogger(env.Err) }),
		Action: serve(env),
	}
}

// usageError returns the error of a flag as it is. Without it, the library prints the
// help to the stream that carries the protocol.
func usageError(_ context.Context, _ *cli.Command, err error, _ bool) error { return err }
