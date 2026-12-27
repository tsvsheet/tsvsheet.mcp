package app

import (
	"cmp"
	"context"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	tsvsheet "github.com/tsvsheet/go-tsvsheet"
	"github.com/tsvsheet/go-tsvsheet/render"

	"github.com/tsvsheet/tsvsheet.mcp/internal/constants"
)

// RenderInput is the tsvsheet_render argument set: the spreadsheet source and
// the desired serialization of its computed grid.
type RenderInput struct {
	Source string `json:"source"           jsonschema:"the .tsvt source: a TAB-separated grid of literals and =formulas"`
	Format string `json:"format,omitempty" jsonschema:"grid serialization: tsv (default), csv, html, or markdown"`
}

// RenderOutput is the structured tsvsheet_render result: the computed grid in
// the requested format, plus the format that was applied.
type RenderOutput struct {
	Format   string `json:"format"   jsonschema:"the format the grid was rendered in"`
	Rendered string `json:"rendered" jsonschema:"the computed grid serialized in the requested format"`
}

// renderToolDef describes tsvsheet_render to the agent.
var renderToolDef = &mcp.Tool{
	Name: toolRender,
	Description: "Parse a .tsvt spreadsheet and compute every formula in place, returning the " +
		"resulting value grid serialized as tsv (the default), csv, html, or markdown. A value that holds a TAB " +
		"or a line break has no form in tsv, so use another format for it.",
}

// renderTool parses the source, computes the grid, and serializes it with its hidden
// rows and columns. A parse failure is constants.ErrParse, an unrecognized format is
// render.ErrUnknownFormat, and a value without a form in TSV is
// tsvsheet.ErrInvalidValue. Each becomes MCP tool-error content.
func renderTool(_ context.Context, _ *mcp.CallToolRequest, in RenderInput) (*mcp.CallToolResult, RenderOutput, error) {
	doc, err := tsvsheet.ParseDocumentWith([]byte(in.Source), tsvsheet.DefaultLimits())
	if err != nil {
		return nil, RenderOutput{}, constants.ErrParse.With(err)
	}
	format := cmp.Or(in.Format, string(render.TSV))
	view, _ := doc.View() // tsvsheet_check reports a directive that the engine refuses
	var rendered strings.Builder
	if err := render.All(doc.Sheet().Compute(), view).Write(&rendered, render.Format(format)); err != nil {
		return nil, RenderOutput{}, err
	}
	out := RenderOutput{Format: format, Rendered: rendered.String()}
	return textResult(contentText(out.Rendered)), out, nil
}
