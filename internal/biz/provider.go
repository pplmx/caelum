package biz

import "github.com/google/wire"

// ProviderSet contains the domain use cases.
var ProviderSet = wire.NewSet(
	NewCategoryUseCase,
	NewCommentUseCase,
	NewPostUseCase,
	NewTagUseCase,
)
