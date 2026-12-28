package biz

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestSlugify(t *testing.T) {
	tests := []struct {
		name  string
		title string
		want  string
	}{
		{name: "simple", title: "Hello World", want: "hello-world"},
		{name: "punctuation", title: "  Hello,   World!  ", want: "hello-world"},
		{name: "version", title: "Go & Kratos 2.0", want: "go-kratos-2-0"},
		{name: "unicode", title: "你好，世界", want: "你好-世界"},
		{name: "only punctuation", title: "!!!", want: "post"},
		{name: "empty", title: "", want: "post"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Slugify(tt.title); got != tt.want {
				t.Fatalf("Slugify(%q) = %q, want %q", tt.title, got, tt.want)
			}
		})
	}
}

func TestSlugifyTruncates(t *testing.T) {
	got := Slugify(strings.Repeat("a-", 150))
	if utf8.RuneCountInString(got) > maxSlugRunes {
		t.Fatalf("slug length = %d, want <= %d", utf8.RuneCountInString(got), maxSlugRunes)
	}
	if strings.HasSuffix(got, "-") {
		t.Fatalf("slug %q must not end with a hyphen", got)
	}
}

func TestPaginationHelpers(t *testing.T) {
	if got := NormalizePage(0); got != DefaultPage {
		t.Fatalf("NormalizePage(0) = %d, want %d", got, DefaultPage)
	}
	if got := NormalizePage(3); got != 3 {
		t.Fatalf("NormalizePage(3) = %d, want 3", got)
	}
	if got := NormalizePageSize(0); got != DefaultPageSize {
		t.Fatalf("NormalizePageSize(0) = %d, want %d", got, DefaultPageSize)
	}
	if got := NormalizePageSize(MaxPageSize + 1); got != MaxPageSize {
		t.Fatalf("NormalizePageSize(%d) = %d, want %d", MaxPageSize+1, got, MaxPageSize)
	}
}

func FuzzSlugify(f *testing.F) {
	seeds := []string{
		"Hello World",
		"你好，世界",
		"Go & Kratos 2.0",
		"!!!",
		strings.Repeat("a-", 150),
	}
	for _, seed := range seeds {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, title string) {
		slug := Slugify(title)
		if slug == "" {
			t.Fatal("slug must not be empty")
		}
		if utf8.RuneCountInString(slug) > maxSlugRunes {
			t.Fatalf("slug %q exceeds %d runes", slug, maxSlugRunes)
		}
		if strings.HasPrefix(slug, "-") || strings.HasSuffix(slug, "-") {
			t.Fatalf("slug %q must not start or end with a hyphen", slug)
		}
		if strings.Contains(slug, "--") {
			t.Fatalf("slug %q must not contain consecutive hyphens", slug)
		}
	})
}
