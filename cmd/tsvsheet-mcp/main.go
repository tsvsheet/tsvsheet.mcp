// Command tsvsheet-mcp is the Model Context Protocol (MCP) server for the
// tsvsheet engine. It speaks MCP over stdio (JSON-RPC) so AI agents can compute
// and inspect .tsvt spreadsheets through four tools: tsvsheet_render,
// tsvsheet_check, tsvsheet_explain, and tsvsheet_eval. Every tool consumes the
// same github.com/tsvsheet/go-tsvsheet engine; nothing here re-implements parsing
// or evaluation.
package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"

	app "github.com/gomatic/go-app"
	"github.com/gomatic/go-log"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/urfave/cli/v3"

	server "github.com/tsvsheet/tsvsheet.mcp/internal/app"
	"github.com/tsvsheet/tsvsheet.mcp/internal/constants"
)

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

// version is the application version. Set via ldflags: -X main.version=1.0.0
var version = "dev"

func main() {
	app.Run(context.Background(), createApp(&mcp.StdioTransport{}, os.Stdout, os.Stderr), os.Args, os.Exit)
}

// flagInstructions names the flag that prints the server's usage guidance
// instead of serving — the text an agent is given at initialize, so it can be
// piped into a configuration without starting anything.
const flagInstructions = "instructions"

// serve returns the root Action: with --instructions it prints the guidance to
// stdout and returns; otherwise it builds the MCP server and serves it over
// transport until the context is cancelled or the client disconnects.
func serve(transport mcp.Transport, stdout io.Writer) cli.ActionFunc {
	return func(ctx context.Context, c *cli.Command) error {
		if !c.Bool(flagInstructions) {
			return serveUntilDone(ctx, transport)
		}
		// The write is checked: the flag exists to be redirected into a
		// configuration file, and a truncated file reported as success is
		// worse than a failure — the caller cannot tell it happened.
		if _, err := io.WriteString(stdout, string(server.Instructions())); err != nil {
			return constants.ErrWriteInstructions.With(err)
		}
		return nil
	}
}

// serveUntilDone serves until the client disconnects or ctx ends. Both are a
// normal end: a client stops its server with a signal.
func serveUntilDone(ctx context.Context, transport mcp.Transport) error {
	err := server.Run(ctx, server.NewServer(server.Version(version)), transport)
	if !errors.Is(err, ctx.Err()) {
		return err
	}
	return nil
}

// createApp constructs the CLI: a single root command whose Action serves MCP over
// transport. The log goes to logs, because stdout carries the protocol.
func createApp(transport mcp.Transport, stdout, logs io.Writer) *cli.Command {
	return &cli.Command{
		Name:                  name,
		Usage:                 usage,
		Description:           description,
		Version:               version,
		EnableShellCompletion: true,
		Flags: []cli.Flag{
			&cli.BoolFlag{
				Name:    flagInstructions,
				Sources: cli.EnvVars("TSVSHEET_MCP_INSTRUCTIONS"),
				Usage:   "print the usage instructions this server gives an agent, then exit",
			},
		},
		Before: app.LoggerBefore(func(*cli.Command) *slog.Logger { return log.LoggerConfig{}.NewLogger(logs) }),
		Action: serve(transport, stdout),
	}
}
