// Package textnorm normalizes text for accent-insensitive matching and slugs.
// It wraps golang.org/x/text and exposes none of its types.
package textnorm

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

// Normalize lowercases s and strips diacritics (NFD without Mn marks, then NFC).
// Example: Normalize("Criação") == "criacao".
func Normalize(s string) string {
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	out, _, err := transform.String(t, strings.ToLower(s))
	if err != nil {
		return strings.ToLower(s)
	}
	return out
}

// Slugify normalizes s and joins its [a-z0-9]+ runs with "-".
// Example: Slugify("Criar audiência!") == "criar-audiencia".
func Slugify(s string) string {
	return strings.Trim(nonSlug.ReplaceAllString(Normalize(s), "-"), "-")
}

// FirstSentence returns s up to the first ". " or newline, excluded and trimmed.
// Example: FirstSentence("Cria audiência. Requer id.") == "Cria audiência".
func FirstSentence(s string) string {
	s = strings.TrimSpace(s)
	end := len(s)
	for _, sep := range []string{". ", "\n"} {
		if i := strings.Index(s, sep); i >= 0 && i < end {
			end = i
		}
	}
	return strings.TrimSpace(s[:end])
}

// CutOnRune shortens s to at most limit bytes without splitting a UTF-8
// rune, so the result is still valid text.
// Example: CutOnRune("aé", 2) == "a".
func CutOnRune(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	cut := limit
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}
