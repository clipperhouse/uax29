package graphemes

import (
	"bufio"
	"unicode/utf8"
)

// is determines if lookup intersects propert(ies)
func (lookup property) is(properties property) bool {
	return (lookup & properties) != 0
}

const (
	_Ignore  = _Extend
	_GB6to13 = _L | _V | _LV | _LVT | _T | _ZWJ | _RegionalIndicator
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

// asciiLength returns 1 if data[pos:] starts with an unambiguous single-byte ASCII
// grapheme cluster (any ASCII byte except CR, followed by ASCII or EOF).
// If data[pos:] is a single non-CR ASCII byte and !atEOF, it returns -1 to
// signal that more data is needed before deciding. Otherwise it returns 0.
// pos must be < len(data).
func asciiLength[T ~string | ~[]byte](data T, pos int, atEOF bool) int {
	if b := data[pos]; b < utf8.RuneSelf && b != cr {
		if pos+1 < len(data) {
			if data[pos+1] < utf8.RuneSelf {
				return 1
			}
		} else if atEOF {
			return 1
		} else {
			return -1
		}
	}
	return 0
}

// SplitFunc is a bufio.SplitFunc implementation of Unicode grapheme cluster segmentation, for use with bufio.Scanner.
//
// See https://unicode.org/reports/tr29/#Grapheme_Cluster_Boundaries.
var SplitFunc bufio.SplitFunc = splitFuncWithASCII

func splitFuncWithASCII(data []byte, atEOF bool) (advance int, token []byte, err error) {
	if len(data) == 0 {
		return 0, nil, nil
	}
	if a := asciiLength(data, 0, atEOF); a > 0 {
		return a, data[:a], nil
	} else if a < 0 {
		return 0, nil, nil
	}
	return splitFunc(data, atEOF)
}

func splitFunc[T ~string | ~[]byte](data T, atEOF bool) (advance int, token T, err error) {
	var empty T
	if len(data) == 0 {
		return 0, empty, nil
	}

	// These vars are stateful across loop iterations
	var pos int
	var lastExIgnore property = 0     // "last excluding ignored categories"
	var lastLastExIgnore property = 0 // "last one before that"
	var regionalIndicatorCount int

	// GB9c state: seen InCB=Linker followed by zero or more InCB=Extend
	// Pattern: \p{InCB=Linker} \p{InCB=Extend}* × \p{InCB=Consonant}
	var incbLinker bool

	// Rules are usually of the form Cat1 × Cat2; "current" refers to the first property
	// to the right of the ×, from which we look back or forward

	current, w := lookup(data[pos:])
	if w == 0 {
		if !atEOF {
			// Rune extends past current data, request more
			return 0, empty, nil
		}
		// Incomplete rune, treat as invalid UTF-8
		w = truncated(data[pos:])
	}

	// https://unicode.org/reports/tr29/#GB1
	// Start of text always advances
	pos += w

	for {
		eot := pos == len(data) // "end of text"

		if eot {
			if !atEOF {
				// Token extends past current data, request more
				return 0, empty, nil
			}

			// https://unicode.org/reports/tr29/#GB2
			break
		}

		/*
			We've switched the evaluation order of GB1↓ and GB2↑. It's ok:
			because we've checked for len(data) at the top of this function,
			sot and eot are mutually exclusive, order doesn't matter.
		*/

		// Rules are usually of the form Cat1 × Cat2; "current" refers to the first property
		// to the right of the ×, from which we look back or forward

		// Remember previous properties to avoid lookups/lookbacks
		last := current
		if !last.is(_Ignore) {
			lastLastExIgnore = lastExIgnore
			lastExIgnore = last
		}

		// Update GB9c state based on what we just advanced past
		incbLinker = last.is(_InCBLinker) || (incbLinker && last.is(_InCBExtend))

		current, w = lookup(data[pos:])
		if w == 0 {
			if !atEOF {
				// Rune extends past current data, request more
				return 0, empty, nil
			}
			// Incomplete rune, treat as invalid UTF-8
			w = truncated(data[pos:])
		}

		// Optimization: no rule can possibly apply
		if current|last == 0 { // i.e. both are zero
			break
		}

		// https://unicode.org/reports/tr29/#GB3
		if current.is(_LF) && last.is(_CR) {
			pos += w
			continue
		}

		// https://unicode.org/reports/tr29/#GB4
		// https://unicode.org/reports/tr29/#GB5
		if (current | last).is(_Control | _CR | _LF) {
			break
		}

		// https://unicode.org/reports/tr29/#GB9
		// https://unicode.org/reports/tr29/#GB9a
		if current.is(_Extend | _ZWJ | _SpacingMark) {
			pos += w
			continue
		}

		// https://unicode.org/reports/tr29/#GB9b
		if last.is(_Prepend) {
			pos += w
			continue
		}

		// Optimization: strictly a short-circuit; none of GB6–GB8, GB9c, or
		// GB11–GB13 can match otherwise. (GB9–GB9b above are also non-breaking
		// rules, so checking them first does not change break decisions.)
		if current == 0 || (!incbLinker && !last.is(_GB6to13)) {
			break
		}

		// https://unicode.org/reports/tr29/#GB6
		if current.is(_L|_V|_LV|_LVT) && last.is(_L) {
			pos += w
			continue
		}

		// https://unicode.org/reports/tr29/#GB7
		if current.is(_V|_T) && last.is(_LV|_V) {
			pos += w
			continue
		}

		// https://unicode.org/reports/tr29/#GB8
		if current.is(_T) && last.is(_LVT|_T) {
			pos += w
			continue
		}

		// https://unicode.org/reports/tr29/#GB9c
		// Do not break within certain combinations with Indic_Conjunct_Break (InCB)=Linker.
		if incbLinker && current.is(_InCBConsonant) {
			pos += w
			continue
		}

		// https://unicode.org/reports/tr29/#GB11
		if current.is(_ExtendedPictographic) && last.is(_ZWJ) && lastLastExIgnore.is(_ExtendedPictographic) {
			pos += w
			continue
		}

		// https://unicode.org/reports/tr29/#GB12
		// https://unicode.org/reports/tr29/#GB13
		if (current & last).is(_RegionalIndicator) {
			regionalIndicatorCount++

			odd := regionalIndicatorCount%2 == 1
			if odd {
				pos += w
				continue
			}
		}

		// If we fall through all the above rules, it's a grapheme cluster break
		break
	}

	// Return token
	return pos, data[:pos], nil
}
