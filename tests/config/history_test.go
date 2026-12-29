package config_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/savedra1/clipse/config"
	"github.com/savedra1/clipse/utils"
)

func setHistory(t *testing.T, items []config.ClipboardItem) string {
	t.Helper()
	old := config.ClipseConfig
	t.Cleanup(func() { config.ClipseConfig = old })
	path := filepath.Join(t.TempDir(), "history.json")
	config.ClipseConfig.HistoryFilePath = path
	config.ClipseConfig.DeleteAfter = 0
	data, err := json.Marshal(config.ClipboardHistory{ClipboardHistory: items})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestGetHistoryExpiresAdjacentEntries(t *testing.T) {
	expired := config.ClipboardItem{Value: "old", FilePath: "null", Recorded: "2000-01-01 00:00:00"}
	pin := expired
	pin.Pinned = true
	current := config.ClipboardItem{Value: "new", FilePath: "null", Recorded: utils.GetTime()}
	setHistory(t, []config.ClipboardItem{expired, expired, pin, current})
	config.ClipseConfig.DeleteAfter = 3600

	want := []config.ClipboardItem{pin, current}
	for range 2 {
		if got := config.GetHistory(); !slices.Equal(got, want) {
			t.Fatalf("active history = %#v, want %#v", got, want)
		}
	}
}

func TestMoveClipboardItem(t *testing.T) {
	first := config.ClipboardItem{Value: "same", Recorded: "2001-01-01 00:00:00", FilePath: "null"}
	image := config.ClipboardItem{Value: "image", Recorded: utils.GetTime(), FilePath: "image.png", Pinned: true}
	last := config.ClipboardItem{Value: "same", Recorded: utils.GetTime(), FilePath: "null"}
	setHistory(t, []config.ClipboardItem{first, image, last})

	for _, tc := range []struct {
		from, to int
		want     []config.ClipboardItem
	}{
		{1, 3, []config.ClipboardItem{image, last, first}},
		{2, 2, []config.ClipboardItem{image, last, first}},
		{3, 1, []config.ClipboardItem{first, image, last}},
		{2, 1, []config.ClipboardItem{image, first, last}},
	} {
		if err := config.MoveClipboardItem(tc.from, tc.to); err != nil {
			t.Fatal(err)
		}
		if got := config.GetHistory(); !slices.Equal(got, tc.want) {
			t.Fatalf("move %d to %d = %#v, want %#v", tc.from, tc.to, got, tc.want)
		}
	}
}

func TestMoveClipboardItemUsesActivePositions(t *testing.T) {
	expired := config.ClipboardItem{Value: "old", FilePath: "null", Recorded: "2000-01-01 00:00:00"}
	active := config.ClipboardItem{Value: "new", FilePath: "null", Recorded: utils.GetTime()}
	pin := expired
	pin.Pinned = true
	setHistory(t, []config.ClipboardItem{expired, active, expired, pin})
	config.ClipseConfig.DeleteAfter = 3600

	if err := config.MoveClipboardItem(2, 1); err != nil {
		t.Fatal(err)
	}
	if got := config.GetHistory(); !slices.Equal(got, []config.ClipboardItem{pin, active}) {
		t.Fatalf("unexpected order after expiry: %#v", got)
	}
}

func TestInvalidMoveLeavesHistoryUntouched(t *testing.T) {
	for _, items := range [][]config.ClipboardItem{{}, {{Value: "test", FilePath: "null"}}} {
		path := setHistory(t, items)
		before, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, pair := range [][2]int{{-1, 1}, {1, 0}, {1, 2}, {2, 1}, {2, 2}} {
			if err := config.MoveClipboardItem(pair[0], pair[1]); err == nil {
				t.Fatalf("expected error for %v", pair)
			}
		}
		after, err := os.ReadFile(path)
		if err != nil || string(after) != string(before) {
			t.Fatalf("failed move changed history: %s, %v", after, err)
		}
	}
}
