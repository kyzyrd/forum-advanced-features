package ui

import (
	"html"
	"regexp"
)

//--------------------------------------------------------------------------------------|

var scriptTag = regexp.MustCompile(`(?i)<script.*?>.*?</script>`)
var eventAttr = regexp.MustCompile(`(?i)on\w+=".*?"`)

//--------------------------------------------------------------------------------------|

func Sanitize(input string) string {
	safe := scriptTag.ReplaceAllString(input, "")
	safe = eventAttr.ReplaceAllString(safe, "")
	return html.EscapeString(safe)
}
