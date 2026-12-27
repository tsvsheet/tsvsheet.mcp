// Command tsvsheet-mcp is the Model Context Protocol (MCP) server for the
// tsvsheet engine. It speaks MCP over stdio (JSON-RPC) so AI agents can compute
// and inspect .tsvt spreadsheets through four tools: tsvsheet_render,
// tsvsheet_check, tsvsheet_explain, and tsvsheet_eval. Every tool consumes the
// same github.com/tsvsheet/go-tsvsheet engine; nothing here re-implements parsing
// or evaluation.
package main

import (
	"context"
	"os"

	app "github.com/gomatic/go-app"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/tsvsheet/tsvsheet.mcp/internal/command"
)

// version is the application version. Set via ldflags: -X main.version=1.0.0
var version = "dev"

func main() {
	env := command.Env{Transport: &mcp.StdioTransport{}, Out: os.Stdout, Err: os.Stderr, Version: version}
	app.Run(context.Background(), command.Root(env), os.Args, os.Exit)
}
