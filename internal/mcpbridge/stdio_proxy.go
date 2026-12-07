package mcpbridge

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type bearerRoundTripper struct {
	base  http.RoundTripper
	token string
}

func (rt *bearerRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	cloned := req.Clone(req.Context())
	cloned.Header.Set("Authorization", "Bearer "+rt.token)
	base := rt.base
	if base == nil {
		base = http.DefaultTransport
	}
	return base.RoundTrip(cloned)
}

// RunStdioProxy bridges a stdio MCP client (used by `aish --mcp-bridge <url>`)
// to the active tab's authenticated loopback Streamable HTTP MCP server.
func RunStdioProxy(ctx context.Context, endpointURL, bearerToken string, stdioTransport mcp.Transport) error {
	if strings.TrimSpace(endpointURL) == "" {
		return errors.New("mcpbridge: endpoint URL is required")
	}
	if strings.TrimSpace(bearerToken) == "" {
		return errors.New("mcpbridge: bearer token is required")
	}
	if stdioTransport == nil {
		stdioTransport = &mcp.StdioTransport{}
	}

	httpClient := &http.Client{
		Transport: &bearerRoundTripper{token: bearerToken},
	}

	upstreamClient := mcp.NewClient(&mcp.Implementation{
		Name:    "aish-mcp-bridge",
		Version: "0.1.0",
	}, nil)

	upstreamSession, err := upstreamClient.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint:   endpointURL,
		HTTPClient: httpClient,
	}, nil)
	if err != nil {
		return fmt.Errorf("mcpbridge: connect upstream %s: %w", endpointURL, err)
	}
	defer upstreamSession.Close()

	toolsRes, err := upstreamSession.ListTools(ctx, nil)
	if err != nil {
		return fmt.Errorf("mcpbridge: list upstream tools: %w", err)
	}

	proxyServer := mcp.NewServer(&mcp.Implementation{
		Name:    "aish-stdio-bridge",
		Version: "0.1.0",
	}, nil)

	for _, tool := range toolsRes.Tools {
		toolCopy := *tool
		toolName := toolCopy.Name
		proxyServer.AddTool(&toolCopy, func(callCtx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return upstreamSession.CallTool(callCtx, &mcp.CallToolParams{
				Name:      toolName,
				Arguments: req.Params.Arguments,
			})
		})
	}

	return proxyServer.Run(ctx, stdioTransport)
}
