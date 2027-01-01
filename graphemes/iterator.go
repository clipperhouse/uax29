package graphemes

import (
	"unicode/utf8"

	"github.com/clipperhouse/uax29/v2/graphemes/ansi"
)

// FromString returns an iterator for the grapheme clusters in the input string.
// Iterate while Next() is true, and access the grapheme via Value().
func FromString(s string) *Iterator[string] {
	return &Iterator[string]{
		data: s,
	}
}

// FromBytes returns an iterator for the grapheme clusters in the input bytes.
// Iterate while Next() is true, and access the grapheme via Value().
// The input slice must not be modified while iterating.
func FromBytes(b []byte) *Iterator[[]byte] {
	return &Iterator[[]byte]{
		data: b,
	}
}

// Iterator is a generic iterator for grapheme clusters in strings or byte slices,
// with an ASCII hot path optimization.
type Iterator[T ~string | ~[]byte] struct {
	data  T
	pos   int
	start int
	// Cached lookahead for the rune at data[nextPos:]. Fast paths that only
	// advance pos invalidate this automatically (nextPos != pos), but anything
	// that rewinds pos or replaces data must zero both nextPos and nextWidth
	// (because nextPos == 0 matches pos == 0).
	nextPos   int
	nextProp  property
	nextWidth int
	// AnsiEscapeSequences treats 7-bit ANSI escape sequences (ECMA-48) as
	// single grapheme clusters when true. The default is false.
	//
	// 8-bit controls are not enabled by this option. See [AnsiEscapeSequences8Bit].
	AnsiEscapeSequences bool
	// AnsiEscapeSequences8Bit treats 8-bit C1 ANSI escape sequences (ECMA-48) as single
	// grapheme clusters when true. The default is false.
	//
	// 8-bit control bytes are not UTF-8 encoded, i.e. not valid UTF-8. If you
	// choose this option, you are choosing to interpret non-UTF-8 data, caveat
	// emptor.
	AnsiEscapeSequences8Bit bool
}

const esc = 0x1B

// Next advances the iterator to the next grapheme cluster.
// Returns false when there are no more grapheme clusters.
func (iter *Iterator[T]) Next() bool {
	if pos := iter.pos; uint(pos) < uint(len(iter.data)) {
		if b := iter.data[pos]; b < utf8.RuneSelf && b != '\r' && b != esc {
			if next := pos + 1; next >= len(iter.data) || iter.data[next] < utf8.RuneSelf {
				iter.start = pos
				iter.pos = next
				return true
			}
		}
	} else {
		return false
	}

	data := iter.data
	pos := iter.pos
	iter.start = pos

	if iter.AnsiEscapeSequences && data[pos] == esc {
		if a := ansi.EscapeLength(data[pos:]); a > 0 {
			iter.pos = pos + a
			return true
		}
	}
	if iter.AnsiEscapeSequences8Bit && data[pos] >= 0x80 && data[pos] <= 0x9F {
		if a := ansi.EscapeLength8Bit(data[pos:]); a > 0 {
			iter.pos = pos + a
			return true
		}
	}

	// Fall back to UAX29 grapheme parsing, reusing the cached lookahead if it
	// matches the current byte position.
	var firstProp property
	var firstWidth int
	if iter.nextPos == pos {
		firstProp = iter.nextProp
		firstWidth = iter.nextWidth
	}
	remaining := data[pos:]
	advance, nextProp, nextWidth := split(remaining, true, firstProp, firstWidth)
	if advance <= 0 {
		panic("split returned a zero or negative advance")
	}
	iter.pos = pos + advance
	if iter.pos > len(data) {
		panic("split advanced beyond end of data")
	}
	iter.nextPos = iter.pos
	iter.nextProp = nextProp
	iter.nextWidth = nextWidth
	return true
}

// Value returns the current grapheme cluster.
func (iter *Iterator[T]) Value() T {
	return iter.data[iter.start:iter.pos]
}

// Start returns the byte position of the current grapheme in the original data.
func (iter *Iterator[T]) Start() int {
	return iter.start
}

// End returns the byte position after the current grapheme in the original data.
func (iter *Iterator[T]) End() int {
	return iter.pos
}

// Reset resets the iterator to the beginning of the data.
func (iter *Iterator[T]) Reset() {
	iter.start = 0
	iter.pos = 0
	iter.nextPos = 0
	iter.nextWidth = 0
}

// SetText sets the data for the iterator to operate on, and resets all state.
func (iter *Iterator[T]) SetText(data T) {
	iter.data = data
	iter.start = 0
	iter.pos = 0
	iter.nextPos = 0
	iter.nextWidth = 0
}

// First returns the first grapheme cluster without advancing the iterator.
func (iter *Iterator[T]) First() T {
	if len(iter.data) == 0 {
		return iter.data
	}

	// Use a copy to leverage Next()'s ASCII optimization
	cp := *iter
	cp.Reset()
	cp.Next()
	return cp.Value()
}
