package words

// Iterator is a generic iterator for words in strings or byte slices,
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
}

// FromString returns an iterator for the words in the input string.
// Iterate while Next() is true, and access the word via Value().
func FromString(s string) *Iterator[string] {
	return &Iterator[string]{
		data: s,
	}
}

// FromBytes returns an iterator for the words in the input bytes.
// Iterate while Next() is true, and access the word via Value().
// The input slice must not be modified while iterating.
func FromBytes(b []byte) *Iterator[[]byte] {
	return &Iterator[[]byte]{
		data: b,
	}
}

// Next advances the iterator to the next word.
// Returns false when there are no more words.
func (iter *Iterator[T]) Next() bool {
	data := iter.data
	pos := iter.pos
	if pos >= len(data) {
		return false
	}
	iter.start = pos

	if end, ok := asciiSpaceEnd(data, pos); ok {
		iter.pos = end
		return true
	}
	if end, ok := asciiWordEnd(data, pos); ok {
		iter.pos = end
		return true
	}

	// Fall back to full word parsing, reusing the cached lookahead if it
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

// Value returns the current word.
func (iter *Iterator[T]) Value() T {
	return iter.data[iter.start:iter.pos]
}

// Start returns the byte position of the current word in the original data.
func (iter *Iterator[T]) Start() int {
	return iter.start
}

// End returns the byte position after the current word in the original data.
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

// First returns the first word without advancing the iterator.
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
