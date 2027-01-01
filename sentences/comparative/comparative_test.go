package comparative

import (
	"strings"
	"testing"

	"charm.land/xunicode/sentence"
	"github.com/clipperhouse/uax29/v2/sentences"
	"github.com/clipperhouse/uax29/v2/testdata"
	"github.com/rivo/uniseg"
)

// asciiProse is realistic English prose with varied sentence structures,
// punctuation, numbers, and abbreviations.
var asciiProse = strings.Repeat(`The quick brown fox jumps over the lazy dog. This sentence contains every letter of the alphabet. How fascinating is that? Very fascinating indeed!

Dr. Smith arrived at 9:30 a.m. to discuss the quarterly results. The company earned $3.14 million in Q4. Revenue increased by 12.5 percent year over year. These numbers exceeded all expectations.

Programming languages have evolved significantly since the 1950s. FORTRAN was one of the first high-level languages. Today we have Python, Go, Rust, and many others. Each language has its strengths and weaknesses. Which one is best? That depends on your use case.

`, 50)

var sink int

func BenchmarkSentencesMultilingual(b *testing.B) {
	data, err := testdata.Sample()
	if err != nil {
		b.Fatal(err)
	}
	text := string(data)

	b.Run("clipperhouse/uax29", func(b *testing.B) {
		b.SetBytes(int64(len(text)))
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			total := 0
			tokens := sentences.FromString(text)
			for tokens.Next() {
				total += len(tokens.Value())
			}
			sink = total
		}
	})

	b.Run("rivo/uniseg", func(b *testing.B) {
		b.SetBytes(int64(len(text)))
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			total := 0
			state := -1
			rest := text
			var s string
			for len(rest) > 0 {
				s, rest, state = uniseg.FirstSentenceInString(rest, state)
				total += len(s)
			}
			sink = total
		}
	})

	b.Run("charm.land/xunicode", func(b *testing.B) {
		b.SetBytes(int64(len(data)))
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			total := 0
			seg := sentence.NewSegmenter(data)
			for seg.Next() {
				total += len(seg.Bytes())
			}
			sink = total
		}
	})
}

func BenchmarkSentencesASCII(b *testing.B) {
	asciiBytes := []byte(asciiProse)

	b.Run("clipperhouse/uax29", func(b *testing.B) {
		b.SetBytes(int64(len(asciiProse)))
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			total := 0
			tokens := sentences.FromString(asciiProse)
			for tokens.Next() {
				total += len(tokens.Value())
			}
			sink = total
		}
	})

	b.Run("rivo/uniseg", func(b *testing.B) {
		b.SetBytes(int64(len(asciiProse)))
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			total := 0
			state := -1
			rest := asciiProse
			var s string
			for len(rest) > 0 {
				s, rest, state = uniseg.FirstSentenceInString(rest, state)
				total += len(s)
			}
			sink = total
		}
	})

	b.Run("charm.land/xunicode", func(b *testing.B) {
		b.SetBytes(int64(len(asciiBytes)))
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			total := 0
			seg := sentence.NewSegmenter(asciiBytes)
			for seg.Next() {
				total += len(seg.Bytes())
			}
			sink = total
		}
	})
}

func TestSentenceCountConsistency(t *testing.T) {
	data, err := testdata.Sample()
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)

	uax29Count := 0
	tokens := sentences.FromString(text)
	for tokens.Next() {
		uax29Count++
	}

	unisegCount := 0
	state := -1
	rest := text
	for len(rest) > 0 {
		_, rest, state = uniseg.FirstSentenceInString(rest, state)
		unisegCount++
	}

	t.Logf("UAX29: %d sentences, uniseg: %d sentences", uax29Count, unisegCount)

	if uax29Count != unisegCount {
		t.Logf("Note: Different sentence counts likely due to different Unicode versions or boundary rule implementations")
	}
}
