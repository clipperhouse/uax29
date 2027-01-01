package ansi

import "testing"

func FuzzEscapeLength(f *testing.F) {
	seeds := []string{
		"",
		"\x1b",                // bare ESC (incomplete)
		"\x1b[",               // empty CSI (incomplete)
		"\x1b[31m",            // CSI SGR
		"\x1b[0 q",            // CSI with intermediate
		"\x1b[ 1",             // malformed CSI (param after intermediate)
		"\x1b[\x7f",           // malformed CSI (out-of-range byte)
		"\x1b]title\x07",      // OSC + BEL
		"\x1b]title\x1b\\",    // OSC + 7-bit ST
		"\x1b]\x07",           // empty OSC + BEL
		"\x1b]x\x18",          // OSC canceled by CAN
		"\x1b]x\x1a",          // OSC canceled by SUB
		"\x1b]title\x1b",      // OSC with split ST (incomplete)
		"\x1b]title\x9c",      // OSC with 8-bit ST (incomplete in 7-bit mode)
		"\x1bPdata\x1b\\",     // DCS + ST
		"\x1bP\x18",           // DCS canceled immediately by CAN
		"\x1bXhello\x1b\\",    // SOS + ST
		"\x1b^msg\x1b\\",      // PM + ST
		"\x1b_data\x1b\\",     // APC + ST
		"\x1b_data\x1a",       // APC canceled by SUB
		"\x1bD",               // two-byte Fe
		"\x1b7",               // two-byte Fp
		"\x1b~",               // two-byte Fs upper boundary (0x7E)
		"\x1b\x7f",            // ESC + DEL (malformed)
		"\x1b\x1f",            // ESC + 0x1F (malformed)
		"\x1b !F",             // nF with intermediates
		"\x1b !",              // incomplete nF
		"\x1b \x7f",           // malformed nF final
		"\x1b 0",              // nF final lower boundary (0x30)
		"plain",               // non-ESC
	}
	for _, s := range seeds {
		f.Add(s)
	}
	fuzzLength(f, EscapeLength[string], EscapeLength[[]byte])
}

func FuzzEscapeLength8Bit(f *testing.F) {
	seeds := []string{
		"",
		"\x7f",            // below C1 range
		"\x80",            // C1 lower boundary (standalone)
		"\x84",            // standalone C1 Fe
		"\x9b",            // empty C1 CSI (incomplete)
		"\x9b31m",         // C1 CSI SGR
		"\x9b0 q",         // C1 CSI with intermediate
		"\x9b 1",          // malformed C1 CSI
		"\x9d",            // empty C1 OSC (incomplete)
		"\x9dtitle\x07",   // C1 OSC + BEL
		"\x9dtitle\x9c",   // C1 OSC + C1 ST
		"\x9dtitle\x1b\\", // C1 OSC + 7-bit ST (incomplete in 8-bit mode)
		"\x9dx\x18",       // C1 OSC canceled by CAN
		"\x9dx\x1a",       // C1 OSC canceled by SUB
		"\x9d\x18",        // C1 OSC canceled immediately by CAN
		"\x90data\x9c",    // C1 DCS + C1 ST
		"\x90",            // incomplete C1 DCS
		"\x98hello\x9c",   // C1 SOS + C1 ST
		"\x9emsg\x9c",     // C1 PM + C1 ST
		"\x9fdata\x9c",    // C1 APC + C1 ST
		"\x9fdata\x18",    // C1 APC canceled by CAN
		"\xa0",            // above C1 range
		"\x1b[31m",        // 7-bit sequence (not 8-bit)
	}
	for _, s := range seeds {
		f.Add(s)
	}
	fuzzLength(f, EscapeLength8Bit[string], EscapeLength8Bit[[]byte])
}

func fuzzLength(f *testing.F, fromString func(string) int, fromBytes func([]byte) int) {
	f.Fuzz(func(t *testing.T, s string) {
		n := fromString(s)
		if n < -1 || n > len(s) {
			t.Fatalf("length %d out of range for %d bytes", n, len(s))
		}
		if got := fromBytes([]byte(s)); got != n {
			t.Fatalf("[]byte returned %d, string returned %d", got, n)
		}

		if n == 0 {
			if len(s) > 0 {
				if got := fromString(s + "more"); got != 0 {
					t.Fatalf("malformed sequence became %d when trailed by data", got)
				}
			}
			return
		}

		if n == -1 {
			checkIncompletePrefixes(t, fromString, s, len(s))
			return
		}

		if got := fromString(s + "more"); got != n {
			t.Fatalf("trailing data changed length from %d to %d", n, got)
		}
		checkIncompletePrefixes(t, fromString, s, n)
		if n == len(s) || (s[n] != can && s[n] != sub) {
			if got := fromString(s[:n]); got != n {
				t.Fatalf("exact slice s[:%d] returned %d, want %d", n, got, n)
			}
		} else {
			if got := fromString(s[:n+1]); got != n {
				t.Fatalf("canceled slice s[:%d] returned %d, want %d", n+1, got, n)
			}
		}
	})
}

func checkIncompletePrefixes(t *testing.T, fromString func(string) int, s string, limit int) {
	t.Helper()
	if limit <= 1 {
		return
	}

	const exhaustiveLimit = 64
	if limit <= exhaustiveLimit {
		for k := 1; k < limit; k++ {
			if got := fromString(s[:k]); got != -1 {
				t.Fatalf("prefix s[:%d] returned %d, want -1", k, got)
			}
		}
		return
	}

	// For long payloads, sample prefixes deterministically while always checking
	// the start, evenly spaced interior points, and the final truncation boundary.
	check := func(k int) {
		if got := fromString(s[:k]); got != -1 {
			t.Fatalf("prefix s[:%d] returned %d, want -1", k, got)
		}
	}
	for k := 1; k <= 8; k++ {
		check(k)
	}
	step := limit / 16
	for k := step; k < limit-1; k += step {
		check(k)
	}
	check(limit - 1)
}
