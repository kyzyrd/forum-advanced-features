package ui

import (
	"regexp"
)

var scriptTag = regexp.MustCompile(`(?i)<script.*?>.*?</script>`)

// Sanitize removes dangerous tags
func Sanitize(input string) string {
	return scriptTag.ReplaceAllString(input, "")
}
