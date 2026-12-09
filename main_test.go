package main

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestSearchInputStartsCatalogSearch(t *testing.T) {
	current := model{}
	for _, character := range "debian" {
		updated, cmd := current.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{character}})
		if cmd != nil {
			t.Fatal("typing a query should not start a search")
		}
		current = updated.(model)
	}

	updated, cmd := current.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("pressing Enter should start a catalog search")
	}
	current = updated.(model)
	if !current.searching || current.query != "debian" {
		t.Fatalf("unexpected model after submitting query: %+v", current)
	}
}
