package biz

const (
	// DefaultPage is the first page used when pagination is omitted.
	DefaultPage uint32 = 1
	// DefaultPageSize is used when no page size is supplied.
	DefaultPageSize uint32 = 10
	// MaxPageSize caps the page size accepted from callers.
	MaxPageSize uint32 = 100
	// MaxPageOffset bounds offsets so they fit in a 32-bit int on every target.
	MaxPageOffset int64 = 1<<31 - 1
)

// NormalizePage returns a valid 1-based page number.
func NormalizePage(page uint32) uint32 {
	if page == 0 {
		return DefaultPage
	}
	return page
}

// NormalizePageSize returns a page size within [1, MaxPageSize].
func NormalizePageSize(size uint32) uint32 {
	if size == 0 {
		return DefaultPageSize
	}
	if size > MaxPageSize {
		return MaxPageSize
	}
	return size
}
