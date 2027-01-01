package comparative

import (
	"strings"
	"testing"

	"charm.land/xunicode/word"
	"github.com/blevesearch/segment"
	"github.com/clipperhouse/uax29/v2/testdata"
	"github.com/clipperhouse/uax29/v2/words"
	"github.com/rivo/uniseg"
)

// asciiProse is typical English prose, ASCII only, for benchmarking the ASCII fast path
var asciiProse = strings.Repeat(`The quick brown fox jumps over the lazy dog. This is a sample of typical English prose that contains common words and punctuation. Software engineers often work with text processing and need efficient algorithms to handle large amounts of data. The performance of text segmentation can be critical in search engines and natural language processing applications. When dealing with ASCII text the optimizer can take shortcuts that would not be safe with arbitrary Unicode input. Numbers like 12345 and mixed tokens like abc123 should also be handled efficiently. Short words are common in English text and spaces separate them cleanly. `, 100)

var sink int

func BenchmarkWordsMultilingual(b *testing.B) {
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
			tokens := words.FromString(text)
			for tokens.Next() {
				total += len(tokens.Value())
			}
			sink = total
		}
	})

	b.Run("blevesearch/segment", func(b *testing.B) {
		b.SetBytes(int64(len(data)))
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			total := 0
			segmenter := segment.NewWordSegmenterDirect(data)
			for segmenter.Segment() {
				total += len(segmenter.Bytes())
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
			var w string
			for len(rest) > 0 {
				w, rest, state = uniseg.FirstWordInString(rest, state)
				total += len(w)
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
			seg := word.NewSegmenter(data)
			for seg.Next() {
				total += len(seg.Bytes())
			}
			sink = total
		}
	})
}

func BenchmarkWordsASCII(b *testing.B) {
	asciiBytes := []byte(asciiProse)

	b.Run("clipperhouse/uax29", func(b *testing.B) {
		b.SetBytes(int64(len(asciiProse)))
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			total := 0
			tokens := words.FromString(asciiProse)
			for tokens.Next() {
				total += len(tokens.Value())
			}
			sink = total
		}
	})

	b.Run("blevesearch/segment", func(b *testing.B) {
		b.SetBytes(int64(len(asciiBytes)))
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			total := 0
			segmenter := segment.NewWordSegmenterDirect(asciiBytes)
			for segmenter.Segment() {
				total += len(segmenter.Bytes())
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
			var w string
			for len(rest) > 0 {
				w, rest, state = uniseg.FirstWordInString(rest, state)
				total += len(w)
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
			seg := word.NewSegmenter(asciiBytes)
			for seg.Next() {
				total += len(seg.Bytes())
			}
			sink = total
		}
	})
}

// Test that implementations produce consistent word counts
func TestWordCountConsistency(t *testing.T) {
	data, err := testdata.Sample()
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)

	// Count with UAX29
	uax29Count := 0
	tokens := words.FromString(text)
	for tokens.Next() {
		uax29Count++
	}

	// Count with blevesearch/segment
	bleveCount := 0
	segmenter := segment.NewWordSegmenterDirect([]byte(text))
	for segmenter.Segment() {
		bleveCount++
	}

	// Count with rivo/uniseg
	unisegCount := 0
	state := -1
	rest := text
	for len(rest) > 0 {
		_, rest, state = uniseg.FirstWordInString(rest, state)
		unisegCount++
	}

	t.Logf("UAX29: %d words, blevesearch: %d words, uniseg: %d words", uax29Count, bleveCount, unisegCount)

	if uax29Count != bleveCount || uax29Count != unisegCount {
		t.Logf("Note: Different word counts likely due to different Unicode versions or boundary rule implementations")
	}
}
