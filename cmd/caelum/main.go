// Command caelum runs the blog HTTP and gRPC servers.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
		syscall.SIGQUIT,
	)
	defer stop()
	go func() {
		<-ctx.Done()
		stop()
		signal.Reset(os.Interrupt, syscall.SIGTERM, syscall.SIGQUIT)
	}()
	ExecuteContext(ctx)
}
