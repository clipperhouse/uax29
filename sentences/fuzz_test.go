package sentences_test

import (
	"bufio"
	"bytes"
	"io"
	"testing"
	"unicode/utf8"

	"github.com/clipperhouse/uax29/v2/sentences"
	"github.com/clipperhouse/uax29/v2/testdata"
)

type chunkedReader struct {
	data  []byte
	chunk int
}

func (r *chunkedReader) Read(p []byte) (int, error) {
	if len(r.data) == 0 {
		return 0, io.EOF
	}
	n := r.chunk
	if n > len(p) {
		n = len(p)
	}
	if n > len(r.data) {
		n = len(r.data)
	}
	copy(p, r.data[:n])
	r.data = r.data[n:]
	return n, nil
}

var sentencesSeamSeeds = [][]byte{
	// Empty and ASCII hot-path back-up seam
	{},
	[]byte("a"),
	[]byte("hello world"),
	[]byte("   "),
	[]byte("Hello. World."),
	[]byte("Hello .World"),
	[]byte("A. B."),
	[]byte("A.B"),
	[]byte("a.B"),
	[]byte("a\u0301.B"),
	[]byte("Hello\nWorld"),
	[]byte("Hello\r\nWorld"),
	[]byte("   \nNext"),
	// Stateful SB6-SB11 chains and SB8 lookahead
	[]byte("a.a"),
	[]byte("a.a.B"),
	[]byte("3.14"),
	[]byte("U.S.A. today."),
	[]byte("U.S.A. Today."),
	[]byte("A. ))   a"),
	[]byte("A. ))   B"),
	[]byte("A. ))   "),
	[]byte("A.\u0301)\u0301 \u0301a"),
	[]byte("A.) \nNext"),
	[]byte("A.) )Next"),
	[]byte("A., next"),
	[]byte("A.. Next"),
	[]byte("A! Next?"),
	[]byte("A.     "),
	[]byte("A.)))))"),
	// Hybrid valid UAX #29 triggers + truncated/invalid UTF-8
	[]byte("a\xf0\nc"),
	[]byte("\xf0\nc"),
	[]byte("A. \xf0B"),
	[]byte("A.\xf0B"),
	[]byte("A. \xf0a"),
	[]byte("A. \xf0\nc"),
	[]byte("\xf0\x9f\x98"),
	[]byte("A. \xe2\x80"),
	[]byte("A. \u200d\xf0"),
	[]byte("A.\u0301\xe2\x80a"),
	[]byte("A. )\xc3"),
	[]byte("\xf5\x80\x80\x80a"), // > U+10FFFF
	[]byte("\xed\xa0\x80a"),     // UTF-16 surrogate
	[]byte("\xc0\xafa"),         // overlong ASCII
}

func collectBytes(t *testing.T, data []byte) [][]byte {
	t.Helper()

	iter := sentences.FromBytes(data)

	first := iter.First()
	if iter.Start() != 0 || iter.End() != 0 {
		t.Fatalf("First() mutated iterator state: start=%d end=%d", iter.Start(), iter.End())
	}

	var all [][]byte
	prevEnd := 0
	for iter.Next() {
		if len(all) >= len(data) {
			t.Fatalf("infinite loop or empty token: produced >%d tokens for %d bytes", len(data), len(data))
		}
		tok := iter.Value()
		if len(tok) == 0 {
			t.Fatal("empty token emitted")
		}
		if iter.Start() != prevEnd {
			t.Fatalf("Start()=%d, want %d", iter.Start(), prevEnd)
		}
		if iter.End() != prevEnd+len(tok) || iter.End() > len(data) {
			t.Fatalf("End()=%d out of sync with start=%d len=%d total=%d", iter.End(), iter.Start(), len(tok), len(data))
		}
		if !bytes.Equal(tok, data[iter.Start():iter.End()]) {
			t.Fatalf("Value()=%x does not match data[%d:%d]=%x", tok, iter.Start(), iter.End(), data[iter.Start():iter.End()])
		}
		all = append(all, tok)
		prevEnd = iter.End()

		if len(all) == 1 {
			midFirst := iter.First()
			if !bytes.Equal(midFirst, all[0]) {
				t.Fatalf("mid-iteration First()=%x != %x", midFirst, all[0])
			}
			if iter.Start() != 0 || iter.End() != prevEnd {
				t.Fatalf("mid-iteration First() mutated state: start=%d end=%d, want 0..%d", iter.Start(), iter.End(), prevEnd)
			}
		}
	}

	if prevEnd != len(data) {
		t.Fatalf("bytes did not roundtrip: ended at %d, len=%d", prevEnd, len(data))
	}

	if len(all) == 0 {
		if len(first) != 0 {
			t.Fatalf("First()=%x on empty input", first)
		}
	} else if !bytes.Equal(first, all[0]) {
		t.Fatalf("First()=%x != first token %x", first, all[0])
	}

	// Verify mid-iteration Reset doesn't leak state
	iter.Reset()
	mid := len(all)/2 + 1
	for i := 0; i < mid && iter.Next(); i++ {
	}
	iter.Reset()
	i := 0
	for iter.Next() {
		if i >= len(all) {
			t.Fatalf("after Reset(), produced more tokens than initial pass (%d)", len(all))
		}
		if !bytes.Equal(iter.Value(), all[i]) {
			t.Fatalf("after Reset(), token[%d]=%x, want %x", i, iter.Value(), all[i])
		}
		i++
	}
	if i != len(all) {
		t.Fatalf("after Reset(), produced %d tokens, want %d", i, len(all))
	}

	// Verify mid-iteration SetText with different input doesn't leak state
	iter.Reset()
	for i := 0; i < mid && iter.Next(); i++ {
	}
	var other []byte
	if len(all) > 1 {
		other = make([]byte, 0, len(data))
		for j := len(all) - 1; j >= 0; j-- {
			other = append(other, all[j]...)
		}
	} else {
		other = []byte("A. B.")
	}
	iter.SetText(other)
	fresh := sentences.FromBytes(other)
	for j := 0; ; j++ {
		gotNext := iter.Next()
		wantNext := fresh.Next()
		if gotNext != wantNext {
			t.Fatalf("after SetText(), Next()=%v != fresh %v at token %d", gotNext, wantNext, j)
		}
		if !gotNext {
			break
		}
		if !bytes.Equal(iter.Value(), fresh.Value()) {
			t.Fatalf("after SetText(), token[%d]=%x, want %x", j, iter.Value(), fresh.Value())
		}
	}

	return all
}

func checkStringParity(t *testing.T, data []byte, want [][]byte) {
	t.Helper()

	iter := sentences.FromString(string(data))

	first := iter.First()
	if len(want) == 0 {
		if first != "" {
			t.Fatalf("FromString.First()=%q on empty input", first)
		}
	} else if first != string(want[0]) {
		t.Fatalf("FromString.First()=%q != %q", first, want[0])
	}

	i := 0
	prevEnd := 0
	for iter.Next() {
		if i >= len(want) {
			t.Fatalf("FromString produced more tokens than FromBytes (%d)", len(want))
		}
		tok := iter.Value()
		if tok != string(want[i]) {
			t.Fatalf("token[%d]: FromString=%x != FromBytes=%x", i, tok, want[i])
		}
		if iter.Start() != prevEnd || iter.End() != prevEnd+len(tok) {
			t.Fatalf("FromString offsets [%d:%d], want [%d:%d]", iter.Start(), iter.End(), prevEnd, prevEnd+len(tok))
		}
		prevEnd = iter.End()
		i++
	}
	if i != len(want) {
		t.Fatalf("FromString produced %d tokens, FromBytes produced %d", i, len(want))
	}
}

func checkReaderParity(t *testing.T, data []byte, want [][]byte, r io.Reader, initBuf int) {
	t.Helper()

	maxBuf := len(data) + 1
	if maxBuf < bufio.MaxScanTokenSize {
		maxBuf = bufio.MaxScanTokenSize
	}
	if initBuf > maxBuf {
		initBuf = maxBuf
	}

	sc := sentences.FromReader(r)
	sc.Buffer(make([]byte, initBuf), maxBuf)

	i := 0
	for sc.Scan() {
		if i >= len(want) {
			t.Fatalf("FromReader produced more tokens than FromBytes (%d)", len(want))
		}
		got := sc.Bytes()
		if !bytes.Equal(got, want[i]) {
			t.Fatalf("token[%d]: FromReader=%x != FromBytes=%x", i, got, want[i])
		}
		i++
	}
	if err := sc.Err(); err != nil {
		t.Fatalf("FromReader error: %v", err)
	}
	if i != len(want) {
		t.Fatalf("FromReader produced %d tokens, FromBytes produced %d", i, len(want))
	}
}

// FuzzIterator fuzzes FromBytes, FromString, and FromReader parity, offset invariants,
// per-token UTF-8 preservation, and roundtripping on valid and invalid UTF-8 inputs.
func FuzzIterator(f *testing.F) {
	if testing.Short() {
		f.Skip("skipping fuzz test in short mode")
	}

	for _, test := range unicodeTests {
		f.Add(test.input)
	}
	for _, s := range sentencesSeamSeeds {
		f.Add(s)
	}

	file, err := testdata.Sample()
	if err != nil {
		f.Fatal(err)
	}
	for _, line := range bytes.Split(file, []byte("\n")) {
		if len(line) > 0 {
			f.Add(line)
		}
	}

	badUTF8, err := testdata.InvalidUTF8()
	if err != nil {
		f.Fatal(err)
	}
	for _, line := range bytes.Split(badUTF8, []byte("\n")) {
		if len(line) > 0 {
			f.Add(line)
		}
	}

	f.Fuzz(func(t *testing.T, original []byte) {
		validOriginal := utf8.Valid(original)
		all := collectBytes(t, original)

		if validOriginal {
			for i, tok := range all {
				if !utf8.Valid(tok) {
					t.Fatalf("token[%d] split valid UTF-8 mid-rune: %x", i, tok)
				}
			}
		}

		checkStringParity(t, original, all)
		checkReaderParity(t, original, all, bytes.NewReader(original), 4096)
	})
}

// FuzzStreaming exercises SplitFunc with atEOF=false (prefix consistency and contract)
// and FromReader with small chunked reads and small scanner buffers.
func FuzzStreaming(f *testing.F) {
	if testing.Short() {
		f.Skip("skipping fuzz test in short mode")
	}

	for _, s := range sentencesSeamSeeds {
		f.Add(s, uint8(0), uint8(0), uint16(1))
		f.Add(s, uint8(2), uint8(3), uint16(len(s)/2))
	}
	for i := 0; i < len(unicodeTests); i += 5 {
		in := unicodeTests[i].input
		f.Add(in, uint8(0), uint8(1), uint16(len(in)/2))
	}

	f.Fuzz(func(t *testing.T, data []byte, chunkSize uint8, bufSize uint8, cut uint16) {
		// 1. Direct SplitFunc contract + prefix consistency (atEOF=false vs atEOF=true)
		c := 0
		if len(data) > 0 {
			c = int(cut) % (len(data) + 1)
		}
		prefix := data[:c]

		advPrefix, tokPrefix, err := sentences.SplitFunc(prefix, false)
		if err != nil {
			t.Fatalf("SplitFunc(prefix, false) error: %v", err)
		}
		if advPrefix < 0 || advPrefix > len(prefix) {
			t.Fatalf("SplitFunc(prefix, false) advance=%d out of range [0,%d]", advPrefix, len(prefix))
		}
		if advPrefix == 0 && tokPrefix != nil {
			t.Fatalf("SplitFunc(prefix, false) returned advance=0 with non-nil token %x", tokPrefix)
		}

		advEOF, tokEOF, errEOF := sentences.SplitFunc(data, true)
		if errEOF != nil {
			t.Fatalf("SplitFunc(data, true) error: %v", errEOF)
		}
		if len(data) == 0 {
			if advEOF != 0 || tokEOF != nil {
				t.Fatalf("SplitFunc(empty, true) returned advance=%d token=%x", advEOF, tokEOF)
			}
		} else {
			if advEOF <= 0 || advEOF > len(data) {
				t.Fatalf("SplitFunc(data, true) advance=%d out of range (0,%d]", advEOF, len(data))
			}
			if !bytes.Equal(tokEOF, data[:advEOF]) {
				t.Fatalf("SplitFunc(data, true) token=%x != data[:%d]=%x", tokEOF, advEOF, data[:advEOF])
			}
		}

		if advPrefix > 0 {
			if !bytes.Equal(tokPrefix, prefix[:advPrefix]) {
				t.Fatalf("SplitFunc(prefix, false) token=%x != prefix[:%d]=%x", tokPrefix, advPrefix, prefix[:advPrefix])
			}
			if advPrefix != advEOF || !bytes.Equal(tokPrefix, tokEOF) {
				t.Fatalf("prefix consistency violated: cut=%d gave advance=%d (%x), full gave advance=%d (%x)",
					c, advPrefix, tokPrefix, advEOF, tokEOF)
			}
		}

		// 2. Chunked FromReader with small initial scanner buffer vs FromBytes
		want := collectBytes(t, data)
		chunk := int(chunkSize)%16 + 1
		initBuf := int(bufSize)%64 + 1
		checkReaderParity(t, data, want, &chunkedReader{data: data, chunk: chunk}, initBuf)
	})
}
