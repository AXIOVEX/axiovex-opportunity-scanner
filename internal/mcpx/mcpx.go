// Package mcpx is the thin MCP stdio layer shared by the three
// scanner servers. Tools return JSON text. Scanner failures return
// the spec's error object {"error", "message"} as the tool result
// instead of a protocol error, so a calling agent reads the code.
package mcpx

import (
	"context"
	"encoding/json"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/AXIOVEX/axiovex-opportunity-scanner/internal/apierrors"
	"github.com/AXIOVEX/axiovex-opportunity-scanner/internal/version"
)

// Tool is one MCP tool definition. Handler receives the raw JSON
// arguments and returns the JSON text of the tool result (a success
// payload or an error object).
type Tool struct {
	Name        string
	Description string
	InputSchema any
	Handler     func(ctx context.Context, args json.RawMessage) string
}

// Serve runs a stdio MCP server with the given tools until stdin
// closes.
func Serve(name string, tools []Tool) error {
	server := mcp.NewServer(&mcp.Implementation{Name: name, Version: version.Version}, nil)
	for _, t := range tools {
		handler := t.Handler
		server.AddTool(&mcp.Tool{
			Name:        t.Name,
			Description: t.Description,
			InputSchema: t.InputSchema,
		}, func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			var args json.RawMessage
			if req.Params != nil {
				args = req.Params.Arguments
			}
			return &mcp.CallToolResult{
				Content: []mcp.Content{&mcp.TextContent{Text: handler(ctx, args)}},
			}, nil
		})
	}
	return server.Run(context.Background(), &mcp.StdioTransport{})
}

// Schema parses a JSON schema literal for a tool definition.
func Schema(literal string) any {
	var schema any
	if err := json.Unmarshal([]byte(literal), &schema); err != nil {
		panic("mcpx: bad schema literal: " + err.Error())
	}
	return schema
}

// Result renders a success payload as indented JSON text.
func Result(payload any) string {
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return ErrorText(apierrors.New("internal_error", err.Error()))
	}
	return string(data)
}

// ErrorText renders a failure as the spec's error object. Non-scanner
// errors are reported under internal_error.
func ErrorText(err error) string {
	if ae, ok := apierrors.As(err); ok {
		data, _ := json.MarshalIndent(ae, "", "  ")
		return string(data)
	}
	data, _ := json.MarshalIndent(apierrors.New("internal_error", err.Error()), "", "  ")
	return string(data)
}

// Guard runs fn and renders its payload or its error.
func Guard(fn func() (any, error)) string {
	payload, err := fn()
	if err != nil {
		return ErrorText(err)
	}
	return Result(payload)
}

// Decode unmarshals tool arguments into T. Empty arguments decode as
// the zero value.
func Decode[T any](args json.RawMessage) (T, error) {
	var value T
	if len(args) == 0 {
		return value, nil
	}
	if err := json.Unmarshal(args, &value); err != nil {
		return value, apierrors.New("invalid_arguments", "tool arguments are not valid JSON for this tool: "+err.Error())
	}
	return value, nil
}
