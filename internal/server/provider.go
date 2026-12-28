package server

import "github.com/google/wire"

// ProviderSet contains transport server constructors.
var ProviderSet = wire.NewSet(
	NewHTTPServer,
	NewGRPCServer,
)
