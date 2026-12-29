package test

import (
	"fmt"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/pplmx/caelum/internal/config"
)

func TestHTTPReadTimeoutClosesSlowBody(t *testing.T) {
	t.Parallel()
	env := newTestEnvWithConfig(t, func(cfg *config.Config) {
		cfg.HTTP.ReadHeaderTimeout = 500 * time.Millisecond
		cfg.HTTP.ReadTimeout = 500 * time.Millisecond
		cfg.HTTP.WriteTimeout = 500 * time.Millisecond
	})

	addr := strings.TrimPrefix(env.httpServer.URL, "http://")
	conn, err := net.DialTimeout("tcp", addr, time.Second)
	if err != nil {
		t.Fatalf("dial HTTP server: %v", err)
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatalf("set connection deadline: %v", err)
	}
	if _, err := fmt.Fprintf(
		conn,
		"POST /api/v1/posts HTTP/1.1\r\nHost: %s\r\n"+
			"Content-Type: application/json\r\nContent-Length: 100\r\n\r\n{",
		addr,
	); err != nil {
		t.Fatalf("write partial request: %v", err)
	}

	start := time.Now()
	_, _ = io.ReadAll(conn)
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("server did not enforce ReadTimeout: connection stayed open for %s", elapsed)
	}
}
