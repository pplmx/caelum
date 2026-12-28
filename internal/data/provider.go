package data

import "github.com/google/wire"

// ProviderSet contains database connectivity, readiness, and repositories.
var ProviderSet = wire.NewSet(
	NewDBConn,
	NewDBChecker,
	NewCategoryRepository,
	NewCommentRepository,
	NewPostRepository,
	NewTagRepository,
)
