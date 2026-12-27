package app

import "github.com/modelcontextprotocol/go-sdk/mcp"

// contentText is the text that a tool gives an agent to read.
type contentText string

// textResult is a result whose content is the text alone, not the JSON of the output.
func textResult(text contentText) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(text)}}}
}
