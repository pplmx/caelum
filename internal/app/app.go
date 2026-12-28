// Package app assembles the Kratos application lifecycle.
package app

import (
	"log/slog"
	"time"

	"github.com/go-kratos/kratos/v3"
	kgrpc "github.com/go-kratos/kratos/v3/transport/grpc"
	khttp "github.com/go-kratos/kratos/v3/transport/http"
)

// Version is the application version reported by the CLI, gRPC, and HTTP.
var Version = "v1.0.0"

// New assembles the Kratos application.
func New(logger *slog.Logger, hs *khttp.Server, gs *kgrpc.Server) *kratos.App {
	return kratos.New(
		kratos.Name("caelum"),
		kratos.Version(Version),
		kratos.Metadata(map[string]string{}),
		kratos.Logger(logger),
		kratos.Server(hs, gs),
		kratos.StopTimeout(10*time.Second),
	)
}
