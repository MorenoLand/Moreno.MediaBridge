package app

import (
	"regexp"
	"strings"
)

var adultWordRE = regexp.MustCompile(`(?i)\b(porn|pornography|brazzers|naughty ?america|onlyfans|hentai|adult|18\+)\b`)
var adultJavRE = regexp.MustCompile(`\bJAV\b`)

// looksAdult flags releases from adult categories, studios, and title tags.
func looksAdult(title string, category int) bool {
	if category >= 6000 && category < 7000 {
		return true
	}
	if strings.Contains(title, "XXX") {
		return true
	}
	if adultJavRE.MatchString(title) || adultWordRE.MatchString(title) {
		return true
	}
	return false
}
