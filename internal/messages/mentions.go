package messages

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var mentionPattern = regexp.MustCompile(`@[A-Za-z0-9_]+`)

func MentionNames(body string) []string {
	names := make([]string, 0)
	seen := make(map[string]bool)

	for _, span := range mentionPattern.FindAllStringIndex(body, -1) {
		start, end := span[0], span[1]
		left, _ := utf8.DecodeLastRuneInString(body[:start])
		right, _ := utf8.DecodeRuneInString(body[end:])
		if left == '@' || mentionWordRune(left) || mentionWordRune(right) {
			continue
		}

		name := strings.ToLower(body[start+1 : end])
		if len(name) < 3 || len(name) > 32 || seen[name] {
			continue
		}

		seen[name] = true
		names = append(names, name)
	}

	return names
}

func mentionWordRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsNumber(r)
}
