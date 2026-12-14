package api

import (
	"context"
	"net/http"
)

// Ping checks that the server accepts the token.
func (c *Client) Ping(ctx context.Context) error {
	return c.doJSON(ctx, http.MethodGet, "/api2/auth/ping/", nil, nil, "", nil)
}
