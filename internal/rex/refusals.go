package rex

import "context"

func (c *Client) IntegrationStatus(context.Context) ([]byte, error) { return []byte("{}"), nil }

func (c *Client) Close() error { return nil }
