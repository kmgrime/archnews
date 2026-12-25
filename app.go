package main

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/glamour/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const archBanner = `     _             _     _   _
    / \   _ __ ___| |__ | \ | | _____      _____
   / _ \ | '__/ __| '_ \|  \| |/ _ \ \ /\ / / __|
  / ___ \| | | (__| | | | |\  |  __/\ V  V /\__ \
 /_/   \_\_|  \___|_| |_|_| \_|\___| \_/\_/ |___/
            A r c h  L i n u x  N e w s`

var (
	cyan      = lipgloss.Color("#1793D1")
	bright    = lipgloss.Color("#F2F5F7")
	muted     = lipgloss.Color("#8B9AA5")
	gold      = lipgloss.Color("#E0AF68")
	panel     = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("#25445A")).Padding(0, 1)
	logoStyle = lipgloss.NewStyle().Foreground(cyan).Bold(true)
	selected  = lipgloss.NewStyle().Foreground(lipgloss.Color("#EAF7FF")).Background(lipgloss.Color("#15364A")).Bold(true)
	plain     = lipgloss.NewStyle().Foreground(bright)
	subtle    = lipgloss.NewStyle().Foreground(muted)
	dateStyle = lipgloss.NewStyle().Foreground(gold)
	accent    = lipgloss.NewStyle().Foreground(cyan).Bold(true)
	errorText = lipgloss.NewStyle().Foreground(lipgloss.Color("#F7768E"))
)

type screen int

const (
	listScreen screen = iota
	articleScreen
)

type articlesLoadedMsg struct {
	articles []Article
	all      bool
	err      error
}

type articleLoadedMsg struct {
	url      string
	markdown string
	err      error
}

type model struct {
	articles       []Article
	selected       int
	offset         int
	width          int
	height         int
	screen         screen
	loading        bool
	loadingAll     bool
	allLoaded      bool
	articleLoading bool
	searchMode     bool
	searchInput    string
	searchQuery    string
	status         string
	pendingG       bool
	viewport       viewport.Model
	markdown       string
	cache          map[string]string
}

func initialModel() model {
	return model{
		loading:  true,
		status:   "Connecting to archlinux.org…",
		viewport: viewport.New(viewport.WithWidth(1), viewport.WithHeight(1)),
		cache:    make(map[string]string),
	}
}

func (m model) Init() tea.Cmd {
	return loadArticles
}

func loadArticles() tea.Msg {
	articles, err := fetchLatestArticles()
	return articlesLoadedMsg{articles: articles, err: err}
}

func loadAllArticles() tea.Msg {
	articles, err := fetchAllArticles()
	return articlesLoadedMsg{articles: articles, all: true, err: err}
}

func loadArticle(url string) tea.Cmd {
	return func() tea.Msg {
		markdown, err := fetchArticle(url)
		return articleLoadedMsg{url: url, markdown: markdown, err: err}
	}
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.resizeViewport()
		return m, nil
	case articlesLoadedMsg:
		m.loading = false
		m.loadingAll = false
		if len(msg.articles) > 0 {
			m.articles = msg.articles
		}
		if msg.err != nil {
			m.status = msg.err.Error()
			m.keepSelectionVisible()
			return m, nil
		}
		m.status = ""
		m.allLoaded = msg.all
		if msg.all {
			m.selected, m.offset = 0, 0
		}
		m.keepSelectionVisible()
		return m, nil
	case articleLoadedMsg:
		matches := m.filteredIndices()
		if m.screen != articleScreen || m.selected >= len(matches) || m.articles[matches[m.selected]].URL != msg.url {
			return m, nil
		}
		m.articleLoading = false
		if msg.err != nil {
			m.status = msg.err.Error()
			return m, nil
		}
		m.status = ""
		m.markdown = msg.markdown
		m.cache[msg.url] = msg.markdown
		m.renderArticle()
		return m, nil
	case tea.MouseWheelMsg:
		if m.screen == articleScreen {
			viewportModel, cmd := m.viewport.Update(msg)
			m.viewport = viewportModel
			return m, cmd
		}
		return m, nil
	case tea.KeyPressMsg:
		key := msg.String()
		if key == "ctrl+c" {
			return m, tea.Quit
		}
		if m.searchMode {
			return m.updateSearch(msg)
		}
		if key == "q" {
			return m, tea.Quit
		}
		if key == "esc" && m.screen == articleScreen {
			m.screen = listScreen
			m.status = ""
			m.pendingG = false
			return m, nil
		}
		if m.screen == listScreen && key == "/" {
			m.searchMode = true
			m.searchInput = m.searchQuery
			m.pendingG = false
			m.keepSelectionVisible()
			return m, nil
		}
		if m.pendingG {
			m.pendingG = false
			if key == "g" {
				if m.screen == listScreen {
					m.selected, m.offset = 0, 0
				} else {
					m.viewport.GotoTop()
				}
				return m, nil
			}
		}
		if key == "g" {
			m.pendingG = true
			return m, nil
		}
		if m.screen == listScreen {
			return m.updateList(key)
		}
		return m.updateArticle(key)
	}
	return m, nil
}

func (m model) updateSearch(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.searchMode = false
		m.searchInput = m.searchQuery
		m.pendingG = false
		m.keepSelectionVisible()
	case "enter":
		m.searchMode = false
		m.searchQuery = strings.TrimSpace(m.searchInput)
		m.selected, m.offset = 0, 0
		m.keepSelectionVisible()
	case "backspace":
		runes := []rune(m.searchInput)
		if len(runes) > 0 {
			m.searchInput = string(runes[:len(runes)-1])
		}
	case "ctrl+u":
		m.searchInput = ""
	default:
		m.searchInput += msg.Text
	}
	return m, nil
}

func (m model) updateList(key string) (tea.Model, tea.Cmd) {
	if key == "r" && (m.loading || m.loadingAll) {
		return m, nil
	}
	if key == "r" {
		m.loading = true
		m.allLoaded = false
		m.status = ""
		m.selected, m.offset = 0, 0
		return m, loadArticles
	}

	matches := m.filteredIndices()
	itemCount := len(matches)
	if m.showLoadAllRow() {
		itemCount++
	}
	if itemCount == 0 {
		return m, nil
	}
	switch key {
	case "up", "k":
		if m.selected > 0 {
			m.selected--
		}
	case "down", "j":
		if m.selected+1 < itemCount {
			m.selected++
		}
	case "ctrl+u":
		m.selected -= m.visibleRows() / 2
		if m.selected < 0 {
			m.selected = 0
		}
	case "ctrl+d":
		m.selected += m.visibleRows() / 2
		if m.selected >= itemCount {
			m.selected = itemCount - 1
		}
	case "G":
		m.selected = itemCount - 1
	case "enter":
		if m.showLoadAllRow() && m.selected == len(matches) {
			if !m.loadingAll {
				m.loadingAll = true
				m.status = ""
				return m, loadAllArticles
			}
			return m, nil
		}
		if m.selected >= len(matches) {
			return m, nil
		}
		article := m.articles[matches[m.selected]]
		m.screen = articleScreen
		m.status = ""
		m.markdown = ""
		m.articleLoading = true
		if cached, ok := m.cache[article.URL]; ok {
			m.articleLoading = false
			m.markdown = cached
			m.renderArticle()
			return m, nil
		}
		return m, loadArticle(article.URL)
	}
	m.keepSelectionVisible()
	return m, nil
}

func (m model) updateArticle(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "up", "k":
		m.viewport.ScrollUp(1)
	case "down", "j":
		m.viewport.ScrollDown(1)
	case "pgup":
		m.viewport.PageUp()
	case "pgdown":
		m.viewport.PageDown()
	case "ctrl+u":
		m.viewport.HalfPageUp()
	case "ctrl+d":
		m.viewport.HalfPageDown()
	case "G":
		m.viewport.GotoBottom()
	}
	return m, nil
}

func (m model) filteredIndices() []int {
	query := strings.ToLower(strings.TrimSpace(m.searchQuery))
	indices := make([]int, 0, len(m.articles))
	for index, article := range m.articles {
		if query == "" || strings.Contains(strings.ToLower(article.Title+" "+article.Author), query) {
			indices = append(indices, index)
		}
	}
	return indices
}

func (m model) showLoadAllRow() bool {
	return !m.allLoaded && len(m.articles) > 0 && strings.TrimSpace(m.searchQuery) == ""
}

func (m *model) keepSelectionVisible() {
	itemCount := len(m.filteredIndices())
	if m.showLoadAllRow() {
		itemCount++
	}
	if itemCount == 0 {
		m.selected, m.offset = 0, 0
		return
	}
	m.selected = min(m.selected, itemCount-1)
	visible := m.visibleRows()
	if m.selected < m.offset {
		m.offset = m.selected
	} else if m.selected >= m.offset+visible {
		m.offset = m.selected - visible + 1
	}
	maxOffset := max(0, itemCount-visible)
	if m.offset > maxOffset {
		m.offset = maxOffset
	}
}

func (m model) visibleRows() int {
	rows := max(1, m.height-17)
	if m.searchMode {
		rows = max(1, rows-1)
	}
	return rows
}

func (m *model) resizeViewport() {
	width := max(1, m.width-10)
	height := max(1, m.height-10)
	m.viewport.SetWidth(width)
	m.viewport.SetHeight(height)
	m.viewport.SoftWrap = true
	if m.markdown != "" {
		m.renderArticle()
	}
}

func (m *model) renderArticle() {
	wrapWidth := max(24, m.width-12)
	renderer, err := glamour.NewTermRenderer(
		glamour.WithStandardStyle("dark"),
		glamour.WithWordWrap(wrapWidth),
	)
	if err != nil {
		m.viewport.SetContent(m.markdown)
		return
	}
	rendered, err := renderer.Render(m.markdown)
	if err != nil {
		m.viewport.SetContent(m.markdown)
		return
	}
	m.viewport.SetContent(rendered)
}

func (m model) View() tea.View {
	if m.width == 0 || m.height == 0 {
		return appView("Starting Arch News…", "Arch Linux News")
	}
	if m.width < 52 || m.height < 15 {
		return appView(lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center,
			errorText.Render("Give Arch News a little more room\n(need at least 52×15)")), "Arch Linux News")
	}
	if m.screen == articleScreen {
		return appView(m.articleView(), "Arch Linux News")
	}
	return appView(m.listView(), "Arch Linux News")
}

func appView(content, title string) tea.View {
	view := tea.NewView(content)
	view.AltScreen = true
	view.MouseMode = tea.MouseModeCellMotion
	view.WindowTitle = fmt.Sprintf("%s (%s)", title, version)
	return view
}

func (m model) listView() string {
	contentWidth := min(92, m.width-8)
	bannerText := archBanner
	if m.width < 64 {
		bannerText = "ARCH LINUX NEWS"
	}
	banner := logoStyle.Render(bannerText)
	if m.loading {
		return lipgloss.JoinVertical(lipgloss.Left,
			banner,
			"",
			panel.Width(contentWidth).Render(accent.Render("◌  Fetching the latest stories…")),
			subtle.Render("\n  q  quit"),
		)
	}
	if len(m.articles) == 0 {
		message := errorText.Render("Couldn’t load the Arch Linux news.")
		if m.status != "" {
			message += "\n" + subtle.Render(ansi.Truncate(m.status, contentWidth-8, "…"))
		}
		message += "\n\n" + subtle.Render("Press r to retry · q to quit")
		return lipgloss.JoinVertical(lipgloss.Left, banner, "", panel.Width(contentWidth).Render(message))
	}

	matches := m.filteredIndices()
	showLoadAll := m.showLoadAllRow()
	itemCount := len(matches)
	if showLoadAll {
		itemCount++
	}
	end := min(itemCount, m.offset+m.visibleRows())
	rows := make([]string, 0, end-m.offset)
	innerWidth := contentWidth - 4
	for position := m.offset; position < end; position++ {
		isSelected := position == m.selected
		marker := "  "
		if isSelected {
			marker = "› "
		}

		var row string
		if position == len(matches) && showLoadAll {
			label := "＋  Load all articles"
			if m.loadingAll {
				label = "◌  Loading the full archive…"
			}
			row = marker + accent.Render(label)
		} else {
			article := m.articles[matches[position]]
			titleWidth := max(12, innerWidth-14)
			title := ansi.Truncate(article.Title, titleWidth, "…")
			date := article.Date
			if date == "" {
				date = "recent"
			}
			row = fmt.Sprintf("%s%-*s %s", marker, titleWidth, title, dateStyle.Render(date))
		}
		if isSelected {
			rows = append(rows, selected.Width(innerWidth).Render(row))
		} else {
			rows = append(rows, plain.Width(innerWidth).Render(row))
		}
	}

	listHeading := accent.Render("LATEST STORIES") + subtle.Render(fmt.Sprintf("  ·  %d loaded", len(m.articles)))
	if m.allLoaded {
		listHeading = accent.Render("FULL ARCHIVE") + subtle.Render(fmt.Sprintf("  ·  %d stories", len(m.articles)))
	}
	if m.searchQuery != "" {
		listHeading = accent.Render(fmt.Sprintf("%d MATCHES", len(matches))) + subtle.Render(fmt.Sprintf("  ·  %d loaded", len(m.articles)))
	}
	insideParts := []string{listHeading}
	if m.searchMode {
		insideParts = append(insideParts, accent.Render("/ ")+plain.Render(m.searchInput+"▏")+subtle.Render("  enter search · esc cancel"))
	}
	if len(matches) == 0 {
		insideParts = append(insideParts, subtle.Render("No stories match this search."))
	}
	insideParts = append(insideParts, rows...)

	meta := ""
	if m.selected >= 0 && m.selected < len(matches) {
		article := m.articles[matches[m.selected]]
		if article.Author != "" {
			meta = subtle.Render("Selected  ") + plain.Render(article.Author)
		}
	}
	inside := lipgloss.JoinVertical(lipgloss.Left, insideParts...)
	if meta != "" {
		inside += "\n" + subtle.Render(strings.Repeat("─", max(1, innerWidth))) + "\n" + meta
	}
	if m.status != "" {
		inside += "\n" + errorText.Render("Load incomplete: "+ansi.Truncate(m.status, innerWidth-17, "…"))
	}
	footerText := "  j/k move  ·  enter open/load all  ·  / search  ·  gg/G top/end  ·  r refresh  ·  q quit"
	if m.searchMode {
		footerText = "  type to search  ·  enter apply  ·  esc cancel  ·  ctrl+u clear"
	}
	footer := subtle.Render(footerText)
	return lipgloss.JoinVertical(lipgloss.Left,
		banner,
		"",
		panel.Width(contentWidth).Render(inside),
		footer,
	)
}

func (m model) articleView() string {
	matches := m.filteredIndices()
	article := m.articles[matches[m.selected]]
	contentWidth := min(100, m.width-8)
	title := lipgloss.NewStyle().Foreground(bright).Bold(true).Width(contentWidth).Render(article.Title)
	metaText := strings.TrimSpace(article.Date + "  ·  " + article.Author)
	if metaText == "" {
		metaText = "Arch Linux News"
	}
	meta := subtle.Render(metaText)
	reader := ""
	switch {
	case m.articleLoading:
		reader = accent.Render("◌  Loading story…")
	case m.status != "":
		reader = errorText.Render("Couldn’t open this story.\n\n") + subtle.Render(m.status)
	default:
		reader = m.viewport.View()
	}
	bodyHeight := max(3, m.height-10)
	body := panel.Width(contentWidth).Height(bodyHeight).Render(reader)
	footer := subtle.Render("  j/k scroll  ·  ctrl+d/u page  ·  gg/G top/end  ·  esc back  ·  q quit")
	return lipgloss.JoinVertical(lipgloss.Left,
		accent.Render("‹  ALL STORIES"),
		"",
		title,
		meta,
		body,
		footer,
	)
}
