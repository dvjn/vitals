package commands

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/console"
)

// Health is a container's health check: the image holds nothing else that
// could ask the server.
type Health struct{}

func (*Health) Name() string { return "health" }
func (*Health) Description() string {
	return "Check that the server on this machine answers, for a container's health check"
}

func (*Health) Run(ctx context.Context, c *console.Console) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	port := strconv.Itoa(config.From(ctx).Server.Port)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+net.JoinHostPort("127.0.0.1", port)+"/up", nil)
	if err != nil {
		return err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("the server answered %s", res.Status)
	}
	return nil
}
