package supervisor

import "regexp"

var ansiSequence = regexp.MustCompile(`\x1b(?:\[[0-?]*[ -/]*[@-~]|\][^\x07\x1b]*(?:\x07|\x1b\\)|.)`)

// la consola los guarda, porque el panel los pinta, pero estorban para reconocer
// lo que dice
func stripANSI(text string) string {
	return ansiSequence.ReplaceAllString(text, "")
}

func PlainText(text string) string {
	return stripANSI(text)
}
