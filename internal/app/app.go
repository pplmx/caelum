// Package app assembles the Kratos application lifecycle.
package app

import (
	"log/slog"
	"time"

	"github.com/go-kratos/kratos/v3"
	kgrpc "github.com/go-kratos/kratos/v3/transport/grpc"
	khttp "github.com/go-kratos/kratos/v3/transport/http"
)

// Version is the application version reported by the CLI and attached to logs and traces.
var Version = "v1.0.0"

// New assembles the Kratos application. Signal handling is owned by the CLI so
// graceful shutdown can stop Kratos without cancelling in-flight request contexts.
func New(logger *slog.Logger, hs *khttp.Server, gs *kgrpc.Server) *kratos.App {
	return kratos.New(
		kratos.Name("caelum"),
		kratos.Version(Version),
		kratos.Logger(logger),
		kratos.Signal(),
		kratos.Server(hs, gs),
		kratos.StopTimeout(10*time.Second),
	)
}
