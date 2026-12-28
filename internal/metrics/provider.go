package metrics

import "github.com/google/wire"

// ProviderSet contains the Prometheus registry constructor.
var ProviderSet = wire.NewSet(New)
