package rex

import "testing"

func TestExpandCursorForward(t *testing.T) {
	const link = "link: \x1b]8;;file:///tmp/x\x1b\\QUICKSTART.md\x1b]8;;\x1b\\ end"
	const style = "\x1b[0m\x1b[38;5;75m"
	input := "Give\x1b[1Cme\x1b[Ca\x1b[0C\x1b[2Cgap\n" + style + "❯\x1b[1C1.\x1b[1CNew\x1b[1Cfeature\x1b[0m\n\x1b[5CBuild something new\n" + link + "\ntab\x1b[5Chere\x1b[2D"
	want := "Give me a   gap\n" + style + "❯ 1. New feature\x1b[0m\n     Build something new\n" + link + "\ntab     here\x1b[2D"
	if got := expandCursorForward(input); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
