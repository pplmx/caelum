package biz

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	maxSlugRunes    = 100
	maxSlugAttempts = 100
)

// Slugify converts a title into a URL-friendly slug. Non-alphanumeric runes
// collapse into single hyphens; unknown scripts are preserved.
func Slugify(title string) string {
	var b strings.Builder
	b.Grow(len(title))

	length := 0
	separator := false
	for _, r := range strings.TrimSpace(strings.ToLower(title)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if length >= maxSlugRunes {
				break
			}
			b.WriteRune(r)
			length++
			separator = false
			continue
		}
		if length > 0 && !separator && length < maxSlugRunes {
			b.WriteByte('-')
			length++
			separator = true
		}
	}

	slug := strings.Trim(b.String(), "-")
	if slug == "" {
		return "post"
	}
	return slug
}

func candidateSlug(base string, attempt int) string {
	if attempt <= 1 {
		return base
	}
	suffix := fmt.Sprintf("-%d", attempt)
	runes := []rune(base)
	maxBase := max(1, maxSlugRunes-utf8.RuneCountInString(suffix))
	if len(runes) > maxBase {
		runes = runes[:maxBase]
	}
	trimmed := strings.TrimRight(string(runes), "-")
	if trimmed == "" {
		trimmed = "post"
	}
	return trimmed + suffix
}

// withUniqueSlug retries a create or update operation with suffixed slugs when
// a unique constraint fails. nameConflict, when provided, distinguishes a
// duplicate taxonomy name from a slug collision.
func withUniqueSlug[T any](
	base string,
	try func(slug string) (T, error),
	nameConflict func() (bool, error),
) (T, error) {
	var zero T
	for attempt := 1; attempt <= maxSlugAttempts; attempt++ {
		result, err := try(candidateSlug(base, attempt))
		if err == nil {
			return result, nil
		}
		if !errors.Is(err, ErrConflict) {
			return zero, err
		}
		if nameConflict != nil {
			conflict, checkErr := nameConflict()
			if checkErr != nil {
				return zero, checkErr
			}
			if conflict {
				return zero, fmt.Errorf("%w: name already exists", ErrConflict)
			}
		}
	}
	return zero, fmt.Errorf("%w: unable to allocate a unique slug", ErrConflict)
}
