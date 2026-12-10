// Package mcpserver exposes the lazyreq engine as MCP tools over stdio.
package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/wblech/lazyreq/internal/engine"
	"github.com/wblech/lazyreq/internal/platform/jsonvalue"
)

// instructions is shown to the model when it connects, so it reaches for
// lazyreq before curl.
const instructions = "Antes de usar curl ou adivinhar endpoints de uma API, use `search` ou `list` do lazyreq. " +
	"Use `get` para ver vars e exemplos. " +
	"Para endpoints que não existem na collection, use `run_raw`. " +
	"Depois que algo novo funcionar, use `save` com uma descrição útil. " +
	"Valores secretos aparecem como ••• e nunca são revelados."

// New builds the MCP server with the seven lazyreq tools backed by e.
//
//	srv := mcpserver.New(eng, "0.1.0")
//	_, err := srv.Connect(ctx, transport, nil)
func New(e *engine.Engine, version string) *mcp.Server {
	srv := mcp.NewServer(
		&mcp.Implementation{Name: "lazyreq", Version: version},
		&mcp.ServerOptions{Instructions: instructions},
	)
	registerTools(srv, e)
	return srv
}

// Serve runs the server over stdin/stdout until ctx ends or the client
// disconnects.
//
//	err := mcpserver.Serve(ctx, eng, "0.1.0")
func Serve(ctx context.Context, e *engine.Engine, version string) error {
	return New(e, version).Run(ctx, &mcp.StdioTransport{})
}

// textTool adapts a text-returning function to an MCP tool handler. Engine
// errors become tool results with IsError (never protocol errors) so the
// model can read them and self-correct. The unused output type is `any`
// because the SDK requires one and `any` omits the output schema.
func textTool[In any](fn func(context.Context, In) (string, error)) mcp.ToolHandlerFor[In, any] {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
		text, err := fn(ctx, in)
		res := &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}
		if err != nil {
			res.Content = []mcp.Content{&mcp.TextContent{Text: err.Error()}}
			res.IsError = true
		}
		return res, nil, nil
	}
}

// parseOptionalJSON turns an optional raw JSON argument into a jsonvalue;
// absent or empty input yields (nil, nil).
//
//	v, err := parseOptionalJSON(json.RawMessage(`{"a":1}`)) // v.Get("a")
func parseOptionalJSON(raw json.RawMessage) (*jsonvalue.Value, error) {
	trimmed := bytes.TrimSpace(raw)
	// the SDK decodes an explicit JSON null into RawMessage("null"); treat it as absent
	if len(trimmed) == 0 || string(trimmed) == "null" {
		return nil, nil
	}
	v, err := jsonvalue.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("%w (esperado um valor JSON válido, recebido %q)", err, truncate(string(raw), 80))
	}
	return &v, nil
}

// truncate keeps at most limit runes of s, so it never cuts inside a rune.
func truncate(s string, limit int) string {
	runes := []rune(s)
	if len(runes) <= limit {
		return s
	}
	return string(runes[:limit]) + "…"
}
