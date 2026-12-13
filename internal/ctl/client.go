package ctl

import (
	"encoding/json"
	"fmt"
	"net"
	"time"
)

// Client talks to a running minitone over its Unix socket.
//
// One connection per request on purpose: a stale socket left by a crashed
// instance, or a restart, never poisons the next command.
type Client struct {
	// Path overrides the socket location; empty means SocketPath().
	Path string
	// Timeout bounds dial, write and read together. Zero means DefaultTimeout.
	Timeout time.Duration
}

// Dial returns a client for the first running instance it can reach.
//
// It fails with ErrNoInstance when nothing answers, which is the common case
// worth a clear message in the CLI.
func Dial() (*Client, error) {
	return DialPath(SocketPath())
}

// DialPath is Dial for an explicit socket, which is what tests use.
func DialPath(path string) (*Client, error) {
	c := &Client{Path: path, Timeout: DefaultTimeout}
	if err := c.check(); err != nil {
		return nil, err
	}
	return c, nil
}

func (c *Client) check() error {
	path := c.socketPath()
	timeout := c.effectiveTimeout()
	conn, err := net.DialTimeout("unix", path, timeout)
	if err != nil {
		return fmt.Errorf("%w (%s)", ErrNoInstance, path)
	}
	return conn.Close()
}

// Do sends one request and waits for its response.
func (c *Client) Do(req Request) (Response, error) {
	if c == nil {
		return Response{}, ErrNoInstance
	}
	path := c.socketPath()
	timeout := c.effectiveTimeout()

	conn, err := net.DialTimeout("unix", path, timeout)
	if err != nil {
		return Response{}, fmt.Errorf("%w (%s)", ErrNoInstance, path)
	}
	defer conn.Close()

	if err := conn.SetDeadline(time.Now().Add(timeout)); err != nil {
		return Response{}, err
	}
	if err := json.NewEncoder(conn).Encode(req.Normalize()); err != nil {
		return Response{}, fmt.Errorf("send request: %w", err)
	}
	var resp Response
	if err := json.NewDecoder(conn).Decode(&resp); err != nil {
		return Response{}, fmt.Errorf("read response: %w", err)
	}
	return resp, nil
}

func (c *Client) socketPath() string {
	if c.Path != "" {
		return c.Path
	}
	return SocketPath()
}

func (c *Client) effectiveTimeout() time.Duration {
	if c.Timeout > 0 {
		return c.Timeout
	}
	return DefaultTimeout
}
