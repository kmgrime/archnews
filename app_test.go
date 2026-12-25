package main

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

func keyPress(text string) tea.KeyPressMsg {
	if text == "enter" {
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	}
	return tea.KeyPressMsg{Text: text, Code: []rune(text)[0]}
}

func TestVimNavigationOpenAndEscape(t *testing.T) {
	m := initialModel()
	m.loading = false
	m.width, m.height = 90, 28
	m.articles = []Article{
		{Title: "First story", URL: "https://archlinux.org/news/first/"},
		{Title: "Second story", URL: "https://archlinux.org/news/second/"},
	}
	m.resizeViewport()

	updated, _ := m.Update(keyPress("j"))
	m = updated.(model)
	if m.selected != 1 {
		t.Fatalf("j selected article %d, want 1", m.selected)
	}

	updated, cmd := m.Update(keyPress("enter"))
	m = updated.(model)
	if m.screen != articleScreen || cmd == nil {
		t.Fatal("enter should open the selected story and start loading it")
	}
	updated, _ = m.Update(keyPress("esc"))
	m = updated.(model)
	if m.screen != listScreen {
		t.Fatal("escape should return to the story list")
	}
}

func TestSlashSearchFiltersTitles(t *testing.T) {
	m := initialModel()
	m.loading = false
	m.width, m.height = 90, 28
	m.articles = []Article{
		{Title: "Pacman upgrade", URL: "https://archlinux.org/news/one/"},
		{Title: "Kernel update", URL: "https://archlinux.org/news/two/"},
	}

	updated, _ := m.Update(keyPress("/"))
	m = updated.(model)
	if !m.searchMode {
		t.Fatal("/ should enter search mode")
	}
	updated, _ = m.Update(tea.KeyPressMsg{Text: "pacman"})
	m = updated.(model)
	updated, _ = m.Update(keyPress("enter"))
	m = updated.(model)

	matches := m.filteredIndices()
	if m.searchMode || len(matches) != 1 || m.articles[matches[0]].Title != "Pacman upgrade" {
		t.Fatalf("unexpected search results: %#v", matches)
	}
}

func TestLoadAllRowStartsArchiveFetch(t *testing.T) {
	m := initialModel()
	m.loading = false
	m.width, m.height = 80, 20
	m.articles = []Article{
		{Title: "First", URL: "https://archlinux.org/news/first/"},
		{Title: "Second", URL: "https://archlinux.org/news/second/"},
	}
	m.selected = len(m.articles)

	updated, cmd := m.Update(keyPress("enter"))
	m = updated.(model)
	if !m.loadingAll || cmd == nil {
		t.Fatal("enter on Load all should start the archive fetch")
	}
}

func TestDoubleGoesToTopAndUpperGoesToBottom(t *testing.T) {
	m := initialModel()
	m.loading = false
	m.width, m.height = 80, 20
	m.articles = []Article{
		{Title: "First", URL: "https://archlinux.org/news/first/"},
		{Title: "Second", URL: "https://archlinux.org/news/second/"},
		{Title: "Third", URL: "https://archlinux.org/news/third/"},
	}
	m.allLoaded = true

	updated, _ := m.Update(keyPress("G"))
	m = updated.(model)
	if m.selected != 2 {
		t.Fatalf("G selected article %d, want last article", m.selected)
	}
	updated, _ = m.Update(keyPress("g"))
	m = updated.(model)
	updated, _ = m.Update(keyPress("g"))
	m = updated.(model)
	if m.selected != 0 {
		t.Fatalf("gg selected article %d, want first article", m.selected)
	}
}
