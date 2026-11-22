package app

import (
	"regexp"
	"sort"
	"strings"
)

var releaseLanguageRE = regexp.MustCompile(`(?i)\b(rus|russian|ukr|ukrainian|fre|french|vff|vfq|ger|german|ita|italian|spa|spanish|lat|latino|por|portuguese|hin|hindi|tam|tamil|tel|telugu|jpn|japanese|kor|korean|chi|chinese|mandarin|cantonese|multi|dual)\b`)

var releaseLanguageNames = map[string]string{
	"rus": "ru", "russian": "ru", "ukr": "uk", "ukrainian": "uk",
	"fre": "fr", "french": "fr", "vff": "fr", "vfq": "fr",
	"ger": "de", "german": "de", "ita": "it", "italian": "it",
	"spa": "es", "spanish": "es", "lat": "es", "latino": "es",
	"por": "pt", "portuguese": "pt", "hin": "hi", "hindi": "hi",
	"tam": "ta", "tamil": "ta", "tel": "te", "telugu": "te",
	"jpn": "ja", "japanese": "ja", "kor": "ko", "korean": "ko",
	"chi": "zh", "chinese": "zh", "mandarin": "zh", "cantonese": "zh",
	"multi": "multi", "dual": "multi",
}

// releaseLanguages reads audio tags and Cyrillic titles out of a release name.
func releaseLanguages(title string) []string {
	seen := map[string]bool{}
	for _, match := range releaseLanguageRE.FindAllString(title, -1) {
		if code, ok := releaseLanguageNames[strings.ToLower(match)]; ok {
			seen[code] = true
		}
	}
	for _, r := range title {
		if r >= 0x0400 && r <= 0x04FF {
			seen["ru"] = true
			break
		}
	}
	out := make([]string, 0, len(seen))
	for code := range seen {
		out = append(out, code)
	}
	sort.Strings(out)
	return out
}
