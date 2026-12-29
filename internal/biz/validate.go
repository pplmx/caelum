package biz

import (
	"net/mail"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"
)

func requireText(field, value string, maxRunes int) error {
	if strings.TrimSpace(value) == "" {
		return invalidf("%s is required", field)
	}
	return checkMaxRunes(field, value, maxRunes)
}

func checkMaxRunes(field, value string, maxRunes int) error {
	if !utf8.ValidString(value) {
		return invalidf("%s must be valid UTF-8", field)
	}
	if strings.IndexByte(value, 0) >= 0 {
		return invalidf("%s must not contain NUL bytes", field)
	}
	if utf8.RuneCountInString(value) > maxRunes {
		return invalidf("%s must be at most %d characters", field, maxRunes)
	}
	return nil
}

func normalizeNameSlug(name, slug *string) error {
	trimmed := strings.TrimSpace(*name)
	if err := requireText("name", trimmed, 255); err != nil {
		return err
	}
	*name = trimmed
	if *slug == "" {
		*slug = Slugify(trimmed)
	} else {
		*slug = strings.TrimSpace(*slug)
	}
	return validateSlug(*slug)
}

func validateSlug(slug string) error {
	if slug == "" {
		return invalidf("slug is required")
	}
	if err := checkMaxRunes("slug", slug, maxSlugRunes); err != nil {
		return err
	}
	for _, r := range slug {
		if unicode.IsUpper(r) {
			return invalidf("slug must be lowercase")
		}
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '-' {
			return invalidf("slug may contain only letters, digits, and hyphens")
		}
	}
	if strings.HasPrefix(slug, "-") || strings.HasSuffix(slug, "-") || strings.Contains(slug, "--") {
		return invalidf("slug must not have leading, trailing, or repeated hyphens")
	}
	return nil
}

func checkEmail(email string) error {
	if email == "" {
		return nil
	}
	if err := checkMaxRunes("email", email, 255); err != nil {
		return err
	}
	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email {
		return invalidf("email is invalid")
	}
	return nil
}

func checkWebsite(website string) error {
	if website == "" {
		return nil
	}
	if err := checkMaxRunes("website", website, 255); err != nil {
		return err
	}
	parsed, err := url.ParseRequestURI(website)
	if err != nil || parsed.Host == "" {
		return invalidf("website must be an absolute HTTP(S) URL")
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return invalidf("website must use http or https")
	}
	return nil
}
