module github.com/clipperhouse/uax29/graphemes/comparative

go 1.26.0

require (
	charm.land/xunicode v0.0.0-20260310120343-e34c6fc66641
	github.com/charmbracelet/x/ansi v0.12.4
	github.com/clipperhouse/uax29/v2 v2.7.0
	github.com/rivo/uniseg v0.4.7
)

require (
	github.com/clipperhouse/displaywidth v0.11.0 // indirect
	github.com/lucasb-eyer/go-colorful v1.5.0 // indirect
	github.com/mattn/go-runewidth v0.0.34 // indirect
	golang.org/x/text v0.34.0 // indirect
)

replace github.com/clipperhouse/uax29/v2 => ../../
