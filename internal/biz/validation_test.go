package biz

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestCandidateSlugRespectsMaxLength(t *testing.T) {
	base := strings.Repeat("a", maxSlugRunes)
	for attempt := 2; attempt <= maxSlugAttempts; attempt++ {
		suffix := fmt.Sprintf("-%d", attempt)
		want := strings.Repeat("a", maxSlugRunes-len(suffix)) + suffix
		if slug := candidateSlug(base, attempt); slug != want {
			t.Fatalf("candidateSlug(attempt=%d) = %q, want %q", attempt, slug, want)
		}
	}
}

func TestTextValidationRejectsNULAndInvalidUTF8(t *testing.T) {
	if err := requireText("title", "a\x00b", 100); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("NUL title error = %v, want ErrInvalidArgument", err)
	}
	if err := checkMaxRunes("content", string([]byte{0xff}), 100); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("invalid UTF-8 error = %v, want ErrInvalidArgument", err)
	}
	if err := requireText("title", "valid", 100); err != nil {
		t.Fatalf("valid title error = %v", err)
	}
}

func TestSlugValidation(t *testing.T) {
	valid := []string{"go", "go-kratos", "你好", "post-2"}
	for _, slug := range valid {
		if err := validateSlug(slug); err != nil {
			t.Fatalf("validateSlug(%q) error = %v", slug, err)
		}
	}
	invalid := []string{"", "Go", "go kratos", "go--kratos", "-go", "go-", "go/kratos", strings.Repeat("a", maxSlugRunes+1)}
	for _, slug := range invalid {
		if err := validateSlug(slug); !errors.Is(err, ErrInvalidArgument) {
			t.Fatalf("validateSlug(%q) error = %v, want ErrInvalidArgument", slug, err)
		}
	}
}

func TestContactValidation(t *testing.T) {
	if err := checkEmail("alice@example.com"); err != nil {
		t.Fatalf("valid email error = %v", err)
	}
	if err := checkEmail("not-an-email"); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("invalid email error = %v, want ErrInvalidArgument", err)
	}
	if err := checkWebsite("https://example.com/path"); err != nil {
		t.Fatalf("valid website error = %v", err)
	}
	for _, website := range []string{"javascript:alert(1)", "/relative", "ftp://example.com", "https://"} {
		if err := checkWebsite(website); !errors.Is(err, ErrInvalidArgument) {
			t.Fatalf("checkWebsite(%q) error = %v, want ErrInvalidArgument", website, err)
		}
	}
}

func TestPostUseCaseRejectsTooManyTags(t *testing.T) {
	uc := NewPostUseCase(nil, nil, nil)
	tagIDs := make([]uint32, MaxPostTags+1)
	for i := range tagIDs {
		tagIDs[i] = uint32(i + 1)
	}
	_, err := uc.Create(t.Context(), PostInput{
		Title:   "Too many tags",
		Content: "body",
		TagIDs:  tagIDs,
	})
	if !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("Create() error = %v, want ErrInvalidArgument", err)
	}
}

func TestPostUseCaseRejectsInvalidListOptions(t *testing.T) {
	uc := NewPostUseCase(nil, nil, nil)
	if _, _, err := uc.List(t.Context(), &ListOptions{Status: "bogus"}); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("List(invalid status) error = %v, want ErrInvalidArgument", err)
	}
	if _, _, err := uc.List(t.Context(), &ListOptions{Author: strings.Repeat("a", 256)}); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("List(long author) error = %v, want ErrInvalidArgument", err)
	}
}

func TestPostUseCaseRejectsEmptyStatusOnUpdate(t *testing.T) {
	uc := NewPostUseCase(nil, nil, nil)
	_, err := uc.Update(t.Context(), 1, PostInput{Title: "Title", Content: "body"})
	if !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("Update(empty status) error = %v, want ErrInvalidArgument", err)
	}
}
