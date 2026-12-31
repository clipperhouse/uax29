package ansi

import "testing"

func FuzzEscapeLength(f *testing.F) {
	for _, s := range []string{"\x1b[31m", "\x1b[ 1", "\x1b]title\x07", "\x1bPdata\x1b\\", "\x1b]x\x18", "\x1b !F"} {
		f.Add(s)
	}
	fuzzLength(f, EscapeLength[string], EscapeLength[[]byte])
}

func FuzzEscapeLength8Bit(f *testing.F) {
	for _, s := range []string{"\x9b31m", "\x9b 1", "\x9dtitle\x07", "\x90data\x9c", "\x9dx\x1a", "\x84"} {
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
		if n <= 0 {
			return
		}
		if got := fromString(s + "more"); got != n {
			t.Fatalf("trailing data changed length from %d to %d", n, got)
		}
		if n > 1 && fromString(s[:n-1]) != -1 {
			t.Fatal("truncated sequence should be incomplete")
		}
	})
}
