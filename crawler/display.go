package crawler

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

func DisplayURL(rawURL string) string {
	var display strings.Builder
	for offset := 0; offset < len(rawURL); {
		var encoded [utf8.UTFMax]byte
		count := 0
		for count < len(encoded) {
			position := offset + count*3
			if position+2 >= len(rawURL) || rawURL[position] != '%' {
				break
			}
			value, err := strconv.ParseUint(rawURL[position+1:position+3], 16, 8)
			if err != nil {
				break
			}
			encoded[count] = byte(value)
			count++
		}
		if count > 0 {
			character, size := utf8.DecodeRune(encoded[:count])
			if size > 1 && character != utf8.RuneError && unicode.IsGraphic(character) && !unicode.IsSpace(character) {
				display.WriteRune(character)
				offset += size * 3
				continue
			}
		}
		display.WriteByte(rawURL[offset])
		offset++
	}
	return display.String()
}
