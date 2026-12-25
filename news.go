package main

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/net/html"
)

const (
	newsURL        = "https://archlinux.org/news/"
	maxResponse    = 3 << 20
	latestCount    = 100
	maxArticles    = 2000
	requestTimeout = 12 * time.Second
)

type Article struct {
	Title  string
	URL    string
	Date   string
	Author string
}

var newsClient = &http.Client{Timeout: requestTimeout}

func fetchLatestArticles() ([]Article, error) {
	return fetchArticlesUntil(latestCount)
}

func fetchAllArticles() ([]Article, error) {
	return fetchArticlesUntil(0)
}

// A zero limit fetches the available archive, bounded by maxArticles.
func fetchArticlesUntil(limit int) ([]Article, error) {
	articles := make([]Article, 0, maxArticles)
	seen := make(map[string]struct{})
	pageURL := newsURL
	visited := make(map[string]struct{})

	for pageURL != "" && len(articles) < maxArticles && (limit <= 0 || len(articles) < limit) {
		if _, ok := visited[pageURL]; ok {
			break
		}
		visited[pageURL] = struct{}{}

		body, err := getPage(pageURL)
		if err != nil {
			return articles, err
		}
		pageArticles, nextURL, err := parseNewsPage(body, pageURL)
		if err != nil {
			return articles, err
		}
		for _, article := range pageArticles {
			if _, ok := seen[article.URL]; ok {
				continue
			}
			seen[article.URL] = struct{}{}
			articles = append(articles, article)
			if len(articles) >= maxArticles || (limit > 0 && len(articles) >= limit) {
				break
			}
		}
		pageURL = nextURL
	}
	if len(articles) == 0 {
		return nil, fmt.Errorf("no articles found on the news page")
	}
	return articles, nil
}

func parseArticles(body []byte) ([]Article, error) {
	articles, _, err := parseNewsPage(body, newsURL)
	return articles, err
}

func parseNewsPage(body []byte, pageURL string) ([]Article, string, error) {
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return nil, "", fmt.Errorf("parse news page: %w", err)
	}
	baseURL, err := url.Parse(pageURL)
	if err != nil {
		return nil, "", fmt.Errorf("parse news page URL: %w", err)
	}

	table := findElement(doc, func(n *html.Node) bool {
		return n.Type == html.ElementNode && n.Data == "table" && attr(n, "id") == "article-list"
	})
	if table == nil {
		return nil, "", fmt.Errorf("could not find the news article list")
	}

	articles := make([]Article, 0, 50)
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if len(articles) >= maxArticles {
			return
		}
		if n.Type == html.ElementNode && n.Data == "tr" {
			cells := directChildren(n, "td")
			if len(cells) >= 2 {
				anchor := findElement(cells[1], func(child *html.Node) bool {
					return child.Type == html.ElementNode && child.Data == "a"
				})
				if anchor != nil {
					title := cleanText(textContent(anchor))
					href, err := url.Parse(attr(anchor, "href"))
					if err == nil && title != "" {
						if absolute := baseURL.ResolveReference(href); absolute.Host == "archlinux.org" && absolute.Scheme == "https" {
							article := Article{Title: title, URL: absolute.String(), Date: cleanText(textContent(cells[0]))}
							if len(cells) >= 3 {
								article.Author = cleanText(textContent(cells[2]))
							}
							articles = append(articles, article)
						}
					}
				}
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(table)
	if len(articles) == 0 {
		return nil, "", fmt.Errorf("no articles found on the news page")
	}

	nextURL := ""
	next := findElement(doc, func(n *html.Node) bool {
		return n.Type == html.ElementNode && n.Data == "a" && hasRel(n, "next")
	})
	if next != nil {
		if href, err := url.Parse(attr(next, "href")); err == nil {
			candidate := baseURL.ResolveReference(href)
			if candidate.Scheme == "https" && candidate.Host == "archlinux.org" {
				nextURL = candidate.String()
			}
		}
	}
	return articles, nextURL, nil
}

func fetchArticle(articleURL string) (string, error) {
	parsed, err := url.Parse(articleURL)
	if err != nil || parsed.Scheme != "https" || parsed.Host != "archlinux.org" {
		return "", fmt.Errorf("refusing unexpected article URL")
	}

	body, err := getPage(articleURL)
	if err != nil {
		return "", err
	}
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("parse article: %w", err)
	}
	content := findElement(doc, func(n *html.Node) bool {
		return n.Type == html.ElementNode && n.Data == "div" && hasClass(n, "article-content")
	})
	if content == nil {
		return "", fmt.Errorf("could not find the article text")
	}
	markdown := strings.TrimSpace(nodeMarkdown(content, parsed, false))
	if markdown == "" {
		return "", fmt.Errorf("the article has no readable text")
	}
	return markdown, nil
}

func getPage(pageURL string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, pageURL, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("User-Agent", "archnews/1.0 (+https://archlinux.org/news/)")
	resp, err := newsClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("connect to Arch Linux: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("Arch Linux returned %s", resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse+1))
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}
	if len(body) > maxResponse {
		return nil, fmt.Errorf("response is larger than %d MiB", maxResponse>>20)
	}
	return body, nil
}

func findElement(root *html.Node, match func(*html.Node) bool) *html.Node {
	if match(root) {
		return root
	}
	for child := root.FirstChild; child != nil; child = child.NextSibling {
		if found := findElement(child, match); found != nil {
			return found
		}
	}
	return nil
}

func directChildren(root *html.Node, tag string) []*html.Node {
	var result []*html.Node
	for child := root.FirstChild; child != nil; child = child.NextSibling {
		if child.Type == html.ElementNode && child.Data == tag {
			result = append(result, child)
		}
	}
	return result
}

func attr(n *html.Node, key string) string {
	for _, attribute := range n.Attr {
		if attribute.Key == key {
			return attribute.Val
		}
	}
	return ""
}

func hasClass(n *html.Node, class string) bool {
	for _, value := range strings.Fields(attr(n, "class")) {
		if value == class {
			return true
		}
	}
	return false
}

func hasRel(n *html.Node, rel string) bool {
	for _, value := range strings.Fields(attr(n, "rel")) {
		if strings.EqualFold(value, rel) {
			return true
		}
	}
	return false
}

func textContent(root *html.Node) string {
	var text strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			text.WriteString(n.Data)
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(root)
	return text.String()
}

func cleanText(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

func nodeMarkdown(n *html.Node, base *url.URL, inPre bool) string {
	if n.Type == html.TextNode {
		text := n.Data
		if !inPre {
			text = strings.Join(strings.Fields(text), " ")
			if text != "" {
				text += " "
			}
		}
		return text
	}
	if n.Type != html.ElementNode {
		return childrenMarkdown(n, base, inPre)
	}

	tag := strings.ToLower(n.Data)
	if tag == "script" || tag == "style" {
		return ""
	}
	if tag == "br" {
		return "\n"
	}
	if tag == "hr" {
		return "\n\n---\n\n"
	}

	if tag == "pre" {
		inside := strings.TrimSpace(childrenMarkdown(n, base, true))
		return "\n\n```\n" + inside + "\n```\n\n"
	}
	if tag == "ul" || tag == "ol" {
		var items []string
		number := 1
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			if child.Type != html.ElementNode || child.Data != "li" {
				continue
			}
			prefix := "- "
			if tag == "ol" {
				prefix = fmt.Sprintf("%d. ", number)
				number++
			}
			items = append(items, prefix+strings.TrimSpace(childrenMarkdown(child, base, false)))
		}
		return "\n\n" + strings.Join(items, "\n") + "\n\n"
	}

	inside := childrenMarkdown(n, base, inPre)
	switch tag {
	case "p", "div", "section":
		return "\n\n" + strings.TrimSpace(inside) + "\n\n"
	case "h1", "h2", "h3", "h4":
		return "\n\n### " + strings.TrimSpace(inside) + "\n\n"
	case "a":
		if href := attr(n, "href"); href != "" {
			link, err := url.Parse(href)
			if err == nil {
				return "[" + strings.TrimSpace(inside) + "](" + base.ResolveReference(link).String() + ")"
			}
		}
		return inside
	case "code":
		if inPre {
			return inside
		}
		return "`" + strings.TrimSpace(inside) + "`"
	case "strong", "b":
		return "**" + strings.TrimSpace(inside) + "**"
	case "em", "i":
		return "*" + strings.TrimSpace(inside) + "*"
	case "blockquote":
		lines := strings.Split(strings.TrimSpace(inside), "\n")
		for i := range lines {
			lines[i] = "> " + lines[i]
		}
		return "\n\n" + strings.Join(lines, "\n") + "\n\n"
	case "li":
		return strings.TrimSpace(inside)
	default:
		return inside
	}
}

func childrenMarkdown(n *html.Node, base *url.URL, inPre bool) string {
	var output strings.Builder
	for child := n.FirstChild; child != nil; child = child.NextSibling {
		output.WriteString(nodeMarkdown(child, base, inPre))
	}
	return output.String()
}
