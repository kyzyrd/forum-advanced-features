package ui

import "regexp"

//--------------------------------------------------------------------------------------|

var scriptTag = regexp.MustCompile(`(?i)<script.*?>.*?</script>`)

//--------------------------------------------------------------------------------------|

func Sanitize(input string) string {
	return scriptTag.ReplaceAllString(input, "")
}
