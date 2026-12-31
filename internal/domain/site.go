package domain

import "strings"

type SiteURL string

func (s SiteURL) Owns(address string) bool {
	return s != "" && strings.HasPrefix(address, string(s)+"/")
}
