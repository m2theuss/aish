package terminal

import "strings"

const (
	bracketedPasteStart = "\x1b[200~"
	bracketedPasteEnd   = "\x1b[201~"
)

// PasteBytes returns the bytes to send for a paste. When the receiving program enabled bracketed paste
// (DECSET 2004) the text is wrapped in the start and end markers, with escape characters and other control
// characters removed so the text cannot end the paste early or inject sequences; tabs and line breaks are
// kept. Without bracketed paste the text is sent unchanged.
func PasteBytes(text string, bracketed bool) []byte {
	if !bracketed {
		return []byte(text)
	}
	clean := strings.Map(func(r rune) rune {
		switch {
		case r == '\t' || r == '\n' || r == '\r':
			return r
		case r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0):
			return -1
		}
		return r
	}, text)
	return []byte(bracketedPasteStart + clean + bracketedPasteEnd)
}
