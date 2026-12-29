package cmd

import (
	"bytes"
	"testing"

	"github.com/savedra1/clipse/config"
)

func TestIndexedHistory(t *testing.T) {
	var out bytes.Buffer
	printIndexed(&out, []config.ClipboardItem{
		{Value: "two\nlines", FilePath: "null"},
		{Value: "picture", FilePath: "/private/image.png", Pinned: true},
		{Value: "tab\ttext", FilePath: "null", Pinned: true},
	})
	want := "1\ttext\t\"two\\nlines\"\n2\timage*\t\"picture\"\n3\ttext*\t\"tab\\ttext\"\n"
	if got := out.String(); got != want {
		t.Fatalf("indexed history = %q, want %q", got, want)
	}
}

func TestMoveArguments(t *testing.T) {
	for _, args := range [][]string{nil, {"1"}, {"1", "2", "3"}, {"one", "1"}, {"1", "two"}} {
		if err := handleMove(args); err == nil {
			t.Fatalf("expected error for %q", args)
		}
	}
}
