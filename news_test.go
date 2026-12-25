package main

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

func TestParseArticles(t *testing.T) {
	input := []byte(`<!doctype html>
		<table id="article-list"><tbody>
		<tr><td>2026-12-24</td><td><a href="/news/one/">First &amp; latest</a></td><td>Arch News Team</td></tr>
		<tr><td>2026-12-23</td><td><a href="https://example.com/outside">Ignore external</a></td><td>Someone</td></tr>
		</tbody></table>`)

	articles, err := parseArticles(input)
	if err != nil {
		t.Fatal(err)
	}
	if len(articles) != 1 {
		t.Fatalf("got %d articles, want 1", len(articles))
	}
	got := articles[0]
	if got.Title != "First & latest" || got.Date != "2026-12-24" || got.Author != "Arch News Team" {
		t.Fatalf("unexpected article fields: %#v", got)
	}
	if got.URL != "https://archlinux.org/news/one/" {
		t.Fatalf("unexpected article URL: %q", got.URL)
	}
}

func TestParseNewsPageFindsNextPage(t *testing.T) {
	input := []byte(`<table id="article-list"><tbody>
		<tr><td>2026-12-24</td><td><a href="/news/one/">First</a></td><td>Author</td></tr>
	</tbody></table><a rel="next" href="?page=2">Next</a>`)
	articles, next, err := parseNewsPage(input, newsURL)
	if err != nil {
		t.Fatal(err)
	}
	if len(articles) != 1 || next != "https://archlinux.org/news/?page=2" {
		t.Fatalf("unexpected parsed page: articles=%d next=%q", len(articles), next)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

func TestFetchLatestArticlesLoadsTwoPages(t *testing.T) {
	oldClient := newsClient
	defer func() { newsClient = oldClient }()

	calls := 0
	newsClient = &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		calls++
		page := request.URL.Query().Get("page")
		if page == "" {
			page = "1"
		}
		start := 1
		if page == "2" {
			start = 51
		}
		next := ""
		if page == "1" {
			next = ` <a rel="next" href="?page=2">Next</a>`
		}
		body := makeArticlePage(start, 50, next)
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header), Request: request}, nil
	})}

	articles, err := fetchLatestArticles()
	if err != nil {
		t.Fatal(err)
	}
	if len(articles) != latestCount || calls != 2 {
		t.Fatalf("got %d articles over %d requests; want %d over 2", len(articles), calls, latestCount)
	}
}

func TestFetchAllArticlesFollowsArchivePages(t *testing.T) {
	oldClient := newsClient
	defer func() { newsClient = oldClient }()

	calls := 0
	newsClient = &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		calls++
		page := request.URL.Query().Get("page")
		if page == "" {
			page = "1"
		}
		pageNumber := 1
		fmt.Sscanf(page, "%d", &pageNumber)
		start := (pageNumber-1)*50 + 1
		count := 50
		next := fmt.Sprintf(` <a rel="next" href="?page=%d">Next</a>`, pageNumber+1)
		if pageNumber == 3 {
			count = 25
			next = ""
		}
		body := makeArticlePage(start, count, next)
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header), Request: request}, nil
	})}

	articles, err := fetchAllArticles()
	if err != nil {
		t.Fatal(err)
	}
	if len(articles) != 125 || calls != 3 {
		t.Fatalf("got %d articles over %d requests; want 125 over 3", len(articles), calls)
	}
}

func makeArticlePage(start, count int, next string) string {
	var page strings.Builder
	page.WriteString(`<table id="article-list"><tbody>`)
	for index := start; index < start+count; index++ {
		fmt.Fprintf(&page, `<tr><td>2026-12-24</td><td><a href="/news/story-%d/">Story %d</a></td><td>Author</td></tr>`, index, index)
	}
	page.WriteString(`</tbody></table>`)
	page.WriteString(next)
	return page.String()
}

func TestParseArticlesRejectsMissingTable(t *testing.T) {
	if _, err := parseArticles([]byte(`<html><body>nothing here</body></html>`)); err == nil {
		t.Fatal("expected an error for a missing article table")
	}
}

func TestNodeMarkdownKeepsFormattingAndLinks(t *testing.T) {
	base, _ := url.Parse("https://archlinux.org/news/example/")
	doc, err := html.Parse(strings.NewReader(`<div class="article-content">
		<p>Run <code>pacman -Syu</code> before <strong>rebooting</strong>.</p>
		<ul><li>First item</li><li><a href="/packages/">Package page</a></li></ul>
	</div>`))
	if err != nil {
		t.Fatal(err)
	}
	content := findElement(doc, func(n *html.Node) bool {
		return n.Type == html.ElementNode && n.Data == "div" && hasClass(n, "article-content")
	})
	got := strings.TrimSpace(nodeMarkdown(content, base, false))
	for _, expected := range []string{"`pacman -Syu`", "**rebooting**", "- First item", "[Package page](https://archlinux.org/packages/)"} {
		if !strings.Contains(got, expected) {
			t.Errorf("markdown %q does not contain %q", got, expected)
		}
	}
}
