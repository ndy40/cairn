package model

import (
	"path/filepath"
	"testing"

	"github.com/ndy40/cairn/internal/store"
)

func TestSweepSummary(t *testing.T) {
	tests := []struct {
		archived, deleted int
		want              string
	}{
		{2, 0, "2 bookmark(s) archived"},
		{0, 3, "3 archived bookmark(s) deleted"},
		{1, 1, "1 bookmark(s) archived, 1 archived bookmark(s) deleted"},
	}
	for _, tt := range tests {
		if got := sweepSummary(tt.archived, tt.deleted); got != tt.want {
			t.Errorf("sweepSummary(%d, %d) = %q, want %q", tt.archived, tt.deleted, got, tt.want)
		}
	}
}

func TestArchiveSweptMsgUpdatesFooter(t *testing.T) {
	s, err := store.Open(filepath.Join(t.TempDir(), "bookmarks.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	app := New(s, store.ArchivePolicy{ArchiveAfterDays: 180, DeleteAfterDays: 365})

	// Nothing changed: no footer, no reload.
	m, cmd := app.Update(archiveSweptMsg{})
	if got := m.(App).footerMsg; got != "" || cmd != nil {
		t.Errorf("empty sweep: footer %q, cmd %v; want none", got, cmd)
	}

	// Something archived: footer shows it and the list reloads.
	m, cmd = app.Update(archiveSweptMsg{archived: 2, deleted: 1})
	if got := m.(App).footerMsg; got != sweepSummary(2, 1) {
		t.Errorf("footer = %q", got)
	}
	if cmd == nil {
		t.Error("expected a reload command after a sweep that changed bookmarks")
	}
}

func TestInitSkipsSweepWhenOff(t *testing.T) {
	s, err := store.Open(filepath.Join(t.TempDir(), "bookmarks.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })

	// With auto-archiving off, Init is just the bookmark load.
	msg := New(s, store.ArchivePolicy{}).Init()()
	if _, ok := msg.(bookmarksLoadedMsg); !ok {
		t.Errorf("Init() with archiving off produced %T, want bookmarksLoadedMsg", msg)
	}
}
