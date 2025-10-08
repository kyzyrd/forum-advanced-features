package web

import (
	"html"
	"regexp"
)

//--------------------------------------------------------------------------------------|

// Simple sanitization to remove script tags and event handlers
var scriptTag = regexp.MustCompile(`(?i)<script.*?>.*?</script>`)
var eventAttr = regexp.MustCompile(`(?i)on\w+=".*?"`)

//--------------------------------------------------------------------------------------|

// Sanitize removes potentially harmful content from user input.
func Sanitize(input string) string {
	// Remove script tags and event handler attributes
	safe := scriptTag.ReplaceAllString(input, "")
	// Remove event handler attributes
	safe = eventAttr.ReplaceAllString(safe, "")
	// Escape remaining HTML to prevent XSS
	return html.EscapeString(safe)
}
