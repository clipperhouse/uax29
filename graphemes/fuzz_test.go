package graphemes_test

import (
	"bufio"
	"bytes"
	"io"
	"testing"
	"unicode/utf8"

	"github.com/clipperhouse/uax29/v2/graphemes"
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

var graphemesSeamSeeds = [][]byte{
	// Empty and ASCII hot-path boundaries
	{},
	[]byte("a"),
	[]byte("ab"),
	[]byte("\r\n"),
	[]byte("\r\r\n"),
	[]byte("a\r\nb"),
	[]byte("\r\n\u0301"),
	[]byte("e\u0301"),
	// Stateful GB6-GB13 chains
	[]byte("\u1100\u1161\u11a8"),          // Hangul L + V + T
	[]byte("\u0601\u0601a"),               // Prepend chain
	[]byte("🇺🇸🇺🇸🇺"),                       // odd/even Regional Indicators
	[]byte("\U0001F1FA\u0301\U0001F1F8"),  // RI + Extend + RI
	[]byte("👨‍👩‍👧‍👦"),                         // multi-ZWJ emoji chain (GB11)
	[]byte("👩🏽‍💻"),                         // ExtPic + Extend + ZWJ + ExtPic
	[]byte("क\u094dष\u094dत"),             // Indic conjunct chain (GB9c)
	[]byte("क\u093c\u094d\u200cष"),        // InCB Consonant + Extend + Linker + Extend + Consonant
	// Hybrid valid UAX #29 triggers + truncated/invalid UTF-8
	[]byte("abc\xc3"),
	[]byte("abc\xe2\x82"),
	[]byte("a\xf0bc"),
	[]byte("\xf0 b"),
	[]byte("\xf0\x9f\x98"),
	[]byte("\xf0\u0301"),
	[]byte("\u0601\xf0b"),
	[]byte("\r\xf0"),
	[]byte("\U0001F1FA\xf0\U0001F1F8"),
	[]byte("क\u094d\xe2\x80"),
	[]byte("\xf5\x80\x80\x80a"), // > U+10FFFF
	[]byte("\xed\xa0\x80a"),     // UTF-16 surrogate
	[]byte("\xc0\xafa"),         // overlong ASCII
}

func collectBytes(t *testing.T, data []byte, ansi7, ansi8 bool) [][]byte {
	t.Helper()

	iter := graphemes.FromBytes(data)
	iter.AnsiEscapeSequences = ansi7
	iter.AnsiEscapeSequences8Bit = ansi8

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

	// Verify mid-iteration Reset doesn't leak cached lookahead state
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

	// Verify mid-iteration SetText with different input doesn't leak cached state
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
		other = []byte("\r\n\u0301a")
	}
	iter.SetText(other)
	fresh := graphemes.FromBytes(other)
	fresh.AnsiEscapeSequences = ansi7
	fresh.AnsiEscapeSequences8Bit = ansi8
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

func checkStringParity(t *testing.T, data []byte, want [][]byte, ansi7, ansi8 bool) {
	t.Helper()

	s := string(data)
	iter := graphemes.FromString(s)
	iter.AnsiEscapeSequences = ansi7
	iter.AnsiEscapeSequences8Bit = ansi8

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

	sc := graphemes.FromReader(r)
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
	for _, s := range graphemesSeamSeeds {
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
		all := collectBytes(t, original, false, false)

		if validOriginal {
			for i, tok := range all {
				if !utf8.Valid(tok) {
					t.Fatalf("token[%d] split valid UTF-8 mid-rune: %x", i, tok)
				}
			}
		}

		checkStringParity(t, original, all, false, false)
		checkReaderParity(t, original, all, bytes.NewReader(original), 4096)
	})
}

// FuzzStreaming exercises SplitFunc with atEOF=false (prefix consistency and contract)
// and FromReader with small chunked reads and small scanner buffers.
func FuzzStreaming(f *testing.F) {
	if testing.Short() {
		f.Skip("skipping fuzz test in short mode")
	}

	for _, s := range graphemesSeamSeeds {
		f.Add(s, uint8(0), uint8(0), uint16(1))
		f.Add(s, uint8(2), uint8(3), uint16(len(s)/2))
	}
	for i := 0; i < len(unicodeTests); i += 10 {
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

		advPrefix, tokPrefix, err := graphemes.SplitFunc(prefix, false)
		if err != nil {
			t.Fatalf("SplitFunc(prefix, false) error: %v", err)
		}
		if advPrefix < 0 || advPrefix > len(prefix) {
			t.Fatalf("SplitFunc(prefix, false) advance=%d out of range [0,%d]", advPrefix, len(prefix))
		}
		if advPrefix == 0 && tokPrefix != nil {
			t.Fatalf("SplitFunc(prefix, false) returned advance=0 with non-nil token %x", tokPrefix)
		}

		advEOF, tokEOF, errEOF := graphemes.SplitFunc(data, true)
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
		want := collectBytes(t, data, false, false)
		chunk := int(chunkSize)%16 + 1
		initBuf := int(bufSize)%64 + 1
		checkReaderParity(t, data, want, &chunkedReader{data: data, chunk: chunk}, initBuf)
	})
}

// FuzzANSIOptions fuzzes iterator roundtripping, FromString parity, and UTF-8 parity
// with ANSI options enabled (off, 7-bit only, 8-bit only, and combined).
func FuzzANSIOptions(f *testing.F) {
	if testing.Short() {
		f.Skip("skipping fuzz test in short mode")
	}

	seeds := [][]byte{
		[]byte("\x1b[31mhello\x1b[0m"),            // 7-bit CSI
		[]byte("\x1b]0;Title\x07"),                // 7-bit OSC + BEL
		[]byte("\x1b]0;Title\x1b\\"),              // 7-bit OSC + ST
		[]byte("\x1b]0;Title\x18x"),               // 7-bit OSC canceled by CAN
		[]byte("\x1b]0;Title\x1ax"),               // 7-bit OSC canceled by SUB
		[]byte("\x1bPqpayload\x1b\\"),             // 7-bit DCS + 7-bit ST
		[]byte("\x1bD\x1b7\x1b !Fx"),              // two-byte Fe/Fp + nF
		[]byte("\x1b\u0301"),                      // ESC + combining mark
		[]byte("\x1b[31m\r\n👩🏽‍💻\x1b[0m"),         // ANSI + CRLF + emoji
		[]byte("\x9B31mhello"),                    // C1 CSI
		[]byte("\x9D0;Title\x9C"),                 // C1 OSC + C1 ST
		[]byte("\x9D0;Title\x18x"),                // C1 OSC canceled by CAN
		[]byte("\x90qpayload\x9C"),                // C1 DCS + C1 ST
		[]byte("\x98hello\x9C"),                   // C1 SOS + C1 ST
		[]byte("\x9Emsg\x9C"),                     // C1 PM + C1 ST
		[]byte("\x9Fdata\x9C"),                    // C1 APC + C1 ST
		[]byte("\x84\u0301"),                      // standalone C1 + combining mark
		[]byte("\x9d\u0301"),                      // unterminated C1 OSC + combining mark
		[]byte("\x1b]0;Title\x9C"),                // 7-bit initiator + C1 ST (strict negative)
		[]byte("\x9D0;Title\x1b\\"),               // C1 initiator + 7-bit ST (strict negative)
		[]byte("\x1b]0;本\x07"),                    // UTF-8 in OSC payload
		[]byte("\x90q本\x9C"),                     // UTF-8 in C1 DCS payload
		[]byte("\x1b[31m\x9B1;32mtext\x1b[0m"),    // mixed 7-bit + 8-bit CSI
		[]byte("\x1b"),                            // truncated ESC
		[]byte("\x9D0;unterminated"),              // unterminated C1 OSC
		[]byte("plain UTF-8: café 日本語 👩🏽‍💻"), // non-ANSI UTF-8
	}
	for _, s := range seeds {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, original []byte) {
		validOriginal := utf8.Valid(original)

		modes := []struct {
			name     string
			ansi7Bit bool
			ansi8Bit bool
		}{
			{name: "off", ansi7Bit: false, ansi8Bit: false},
			{name: "7bit", ansi7Bit: true, ansi8Bit: false},
			{name: "8bit", ansi7Bit: false, ansi8Bit: true},
			{name: "both", ansi7Bit: true, ansi8Bit: true},
		}

		results := make(map[string][][]byte, len(modes))
		for _, mode := range modes {
			all := collectBytes(t, original, mode.ansi7Bit, mode.ansi8Bit)
			checkStringParity(t, original, all, mode.ansi7Bit, mode.ansi8Bit)

			if validOriginal {
				for i, tok := range all {
					if !utf8.Valid(tok) {
						t.Fatalf("%s mode: token[%d] split valid UTF-8 mid-rune: %x", mode.name, i, tok)
					}
				}
			}
			results[mode.name] = all
		}

		// On valid UTF-8, C1 bytes (0x80..0x9F) cannot begin a rune, so 8-bit mode
		// must match off, and both must match 7bit. Without ESC, 7bit must match off.
		if validOriginal {
			assertTokensEqual(t, "8bit vs off", results["8bit"], results["off"])
			assertTokensEqual(t, "both vs 7bit", results["both"], results["7bit"])
			if !bytes.ContainsRune(original, 0x1b) {
				assertTokensEqual(t, "7bit vs off (no ESC)", results["7bit"], results["off"])
			}
		}
	})
}

func assertTokensEqual(t *testing.T, label string, got, want [][]byte) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: token count %d != %d", label, len(got), len(want))
	}
	for i := range got {
		if !bytes.Equal(got[i], want[i]) {
			t.Fatalf("%s: token[%d] %x != %x", label, i, got[i], want[i])
		}
	}
}
