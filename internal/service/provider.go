package service

import "github.com/google/wire"

// ProviderSet contains the HTTP and gRPC service adapters.
var ProviderSet = wire.NewSet(
	NewCategoryService,
	NewCommentService,
	NewPostService,
	NewTagService,
)
