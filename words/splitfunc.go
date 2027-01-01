package words

import (
	"bufio"
	"unicode/utf8"
)

// is determines if lookup intersects propert(ies)
func (lookup property) is(properties property) bool {
	return (lookup & properties) != 0
}

const (
	_AHLetter   = _ALetter | _HebrewLetter
	_MidNumLetQ = _MidNumLet | _SingleQuote
	_Ignore     = _Extend | _Format | _ZWJ
	_WB6to16    = _AHLetter | _Numeric | _MidLetter | _MidNum | _MidNumLetQ | _DoubleQuote | _Katakana | _ExtendNumLet | _RegionalIndicator
)

// truncated returns the width of an incomplete encoding at the end of data:
// the lead byte and any continuation bytes.
func truncated[T ~string | ~[]byte](data T) int {
	w := 1
	for w < len(data) && data[w]&0xC0 == 0x80 {
		w++
	}
	return w
}

// isASCIIAlphanumeric returns true if b is in [a-zA-Z0-9].
func isASCIIAlphanumeric(b byte) bool {
	return (b|0x20)-'a' <= 'z'-'a' || b-'0' <= '9'-'0'
}

// asciiWordEnd returns the end index of a leading ASCII alphanumeric word
// starting at pos when followed by an ASCII space or end of data.
// pos must be < len(data).
func asciiWordEnd[T ~string | ~[]byte](data T, pos int) (int, bool) {
	if isASCIIAlphanumeric(data[pos]) {
		end := pos + 1
		for end < len(data) && isASCIIAlphanumeric(data[end]) {
			end++
		}
		if end >= len(data) || data[end] == ' ' {
			return end, true
		}
	}
	return 0, false
}

// asciiSpaceEnd returns the end index of a leading run of ASCII spaces
// starting at pos when followed by a non-space ASCII byte or end of data.
// pos must be < len(data).
func asciiSpaceEnd[T ~string | ~[]byte](data T, pos int) (int, bool) {
	if data[pos] == ' ' {
		end := pos + 1
		for end < len(data) && data[end] == ' ' {
			end++
		}
		if end >= len(data) || data[end] < utf8.RuneSelf {
			return end, true
		}
	}
	return 0, false
}

// SplitFunc is a bufio.SplitFunc implementation of word segmentation, for use with bufio.Scanner.
//
// See https://unicode.org/reports/tr29/#Word_Boundaries.
var SplitFunc bufio.SplitFunc = splitFunc

func splitFunc(data []byte, atEOF bool) (advance int, token []byte, err error) {
	if len(data) == 0 {
		return 0, nil, nil
	}
	if end, ok := asciiSpaceEnd(data, 0); ok {
		// If spaces reach the end before EOF, more spaces or combining marks may follow.
		if end == len(data) && !atEOF {
			return 0, nil, nil
		}
		return end, data[:end], nil
	}
	if end, ok := asciiWordEnd(data, 0); ok {
		// If alphanumerics reach the end before EOF, the word may continue in the next chunk.
		if end == len(data) && !atEOF {
			return 0, nil, nil
		}
		return end, data[:end], nil
	}
	advance, _, _ = split(data, atEOF, 0, 0)
	if advance == 0 {
		return 0, nil, nil
	}
	return advance, data[:advance], nil
}

// split finds the next word boundary in data.
// If firstWidth > 0, (firstProp, firstWidth) is the cached lookup of the first
// rune in data. When a break occurs before end of data, nextProp and nextWidth
// hold the lookup of the rune starting at data[advance:].
func split[T ~string | ~[]byte](data T, atEOF bool, firstProp property, firstWidth int) (advance int, nextProp property, nextWidth int) {
	if len(data) == 0 {
		return 0, 0, 0
	}

	// These vars are stateful across loop iterations
	var pos int
	var lastExIgnore property     // "last excluding ignored categories"
	var lastLastExIgnore property // "the last one before that"
	var regionalIndicatorCount int

	// Rules are usually of the form Cat1 × Cat2; "current" refers to the first property
	// to the right of the ×, from which we look back or forward

	current, w := firstProp, firstWidth
	if w == 0 {
		current, w = lookup(data[pos:])
		if w == 0 {
			if !atEOF {
				// Rune extends past current data, request more
				return 0, 0, 0
			}
			// Incomplete rune, treat as invalid UTF-8
			w = truncated(data[pos:])
		}
	}

	// https://unicode.org/reports/tr29/#WB1
	// Start of text always advances
	pos += w

	for {
		eot := pos == len(data) // "end of text"

		if eot {
			if !atEOF {
				// Token extends past current data, request more
				return 0, 0, 0
			}

			// https://unicode.org/reports/tr29/#WB2
			return pos, 0, 0
		}

		// Remember previous properties to avoid lookups/lookbacks
		last := current
		if !last.is(_Ignore) {
			lastLastExIgnore = lastExIgnore
			lastExIgnore = last
		}

		current, w = lookup(data[pos:])
		if w == 0 {
			if !atEOF {
				// Rune extends past current data, request more
				return 0, 0, 0
			}
			// Incomplete rune, treat as invalid UTF-8
			w = truncated(data[pos:])
		}

		// https://unicode.org/reports/tr29/#WB5
		// https://unicode.org/reports/tr29/#WB8
		// https://unicode.org/reports/tr29/#WB9
		// https://unicode.org/reports/tr29/#WB10
		if current.is(_Numeric|_AHLetter) && lastExIgnore.is(_Numeric|_AHLetter) {
			pos += w
			continue
		}

		// https://unicode.org/reports/tr29/#WB3d
		if (current & last).is(_WSegSpace) {
			pos += w
			continue
		}

		// https://unicode.org/reports/tr29/#WB3
		if current.is(_LF) && last.is(_CR) {
			pos += w
			continue
		}

		// https://unicode.org/reports/tr29/#WB3a
		// https://unicode.org/reports/tr29/#WB3b
		if (last | current).is(_Newline | _CR | _LF) {
			break
		}

		// https://unicode.org/reports/tr29/#WB3c
		if current.is(_ExtendedPictographic) && last.is(_ZWJ) {
			pos += w
			continue
		}

		// https://unicode.org/reports/tr29/#WB4
		if current.is(_Extend | _Format | _ZWJ) {
			pos += w
			continue
		}

		// Optimization: strictly a short-circuit; none of WB6–WB16 can match
		// unless both current and lastExIgnore have a participating property
		// (e.g., breaks immediately on spaces, punctuation, and ideographs).
		if !current.is(_WB6to16) || !lastExIgnore.is(_WB6to16) {
			break
		}

		// WB4 applies to subsequent rules; there is an implied "ignoring Extend & Format & ZWJ"
		// https://unicode.org/reports/tr29/#Grapheme_Cluster_and_Format_Rules
		// The previous/subsequent funcs are shorthand for "seek a property but skip over Extend|Format|ZWJ on the way"

		// https://unicode.org/reports/tr29/#WB6
		if current.is(_MidLetter|_MidNumLetQ) && lastExIgnore.is(_AHLetter) {
			advance, more := subsequent(_AHLetter, data[pos+w:], atEOF)

			if more {
				// Token extends past current data, request more
				return 0, 0, 0
			}

			found := advance != notfound
			if found {
				pos += w + advance
				continue
			}
		}

		// https://unicode.org/reports/tr29/#WB7
		if current.is(_AHLetter) && lastExIgnore.is(_MidLetter|_MidNumLetQ) && lastLastExIgnore.is(_AHLetter) {
			pos += w
			continue
		}

		// https://unicode.org/reports/tr29/#WB7a
		if current.is(_SingleQuote) && lastExIgnore.is(_HebrewLetter) {
			pos += w
			continue
		}

		// https://unicode.org/reports/tr29/#WB7b
		if current.is(_DoubleQuote) && lastExIgnore.is(_HebrewLetter) {
			advance, more := subsequent(_HebrewLetter, data[pos+w:], atEOF)

			if more {
				// Token extends past current data, request more
				return 0, 0, 0
			}

			found := advance != notfound
			if found {
				pos += w + advance
				continue
			}
		}

		// https://unicode.org/reports/tr29/#WB7c
		if current.is(_HebrewLetter) && lastExIgnore.is(_DoubleQuote) && lastLastExIgnore.is(_HebrewLetter) {
			pos += w
			continue
		}

		// https://unicode.org/reports/tr29/#WB11
		if current.is(_Numeric) && lastExIgnore.is(_MidNum|_MidNumLetQ) && lastLastExIgnore.is(_Numeric) {
			pos += w
			continue
		}

		// https://unicode.org/reports/tr29/#WB12
		if current.is(_MidNum|_MidNumLetQ) && lastExIgnore.is(_Numeric) {
			advance, more := subsequent(_Numeric, data[pos+w:], atEOF)

			if more {
				// Token extends past current data, request more
				return 0, 0, 0
			}

			if advance != notfound {
				pos += w + advance
				continue
			}
		}

		// https://unicode.org/reports/tr29/#WB13
		if current.is(_Katakana) && lastExIgnore.is(_Katakana) {
			pos += w
			continue
		}

		// https://unicode.org/reports/tr29/#WB13a
		if current.is(_ExtendNumLet) && lastExIgnore.is(_AHLetter|_Numeric|_Katakana|_ExtendNumLet) {
			pos += w
			continue
		}

		// https://unicode.org/reports/tr29/#WB13b
		if current.is(_AHLetter|_Numeric|_Katakana) && lastExIgnore.is(_ExtendNumLet) {
			pos += w
			continue
		}

		// https://unicode.org/reports/tr29/#WB15 and
		// https://unicode.org/reports/tr29/#WB16
		if current.is(_RegionalIndicator) && lastExIgnore.is(_RegionalIndicator) {
			regionalIndicatorCount++

			odd := regionalIndicatorCount%2 == 1
			if odd {
				pos += w
				continue
			}
		}

		// https://unicode.org/reports/tr29/#WB999
		// If we fall through all the above rules, it's a word break
		break
	}

	return pos, current, w
}
