package validate

import (
	"net/mail"
	"strings"
)

func Email(s string) bool {
	s = strings.TrimSpace(s)
	addr, err := mail.ParseAddress(s)
	return err == nil && addr.Name == "" && addr.Address == s
}

func NonEmpty(s string) bool {
	return strings.TrimSpace(s) != ""
}

func MinLength(s string, min int) bool {
	return len(s) >= min
}

func MaxLength(s string, max int) bool {
	return len(s) <= max
}

func StringLength(s string, min, max int) bool {
	l := len(s)
	return l >= min && l <= max
}
