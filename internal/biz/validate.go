package biz

import (
	"strings"
	"unicode/utf8"
)

func requireText(field, value string, maxRunes int) error {
	if strings.TrimSpace(value) == "" {
		return invalidf("%s is required", field)
	}
	return checkMaxRunes(field, value, maxRunes)
}

func checkMaxRunes(field, value string, maxRunes int) error {
	if utf8.RuneCountInString(value) > maxRunes {
		return invalidf("%s must be at most %d characters", field, maxRunes)
	}
	return nil
}
