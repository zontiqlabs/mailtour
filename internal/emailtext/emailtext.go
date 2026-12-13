// Package emailtext turns a raw email into short Markdown for the LLM that reads booking emails.
//
// Booking emails are mostly HTML: tracking links, icons and layout tables make them tens of
// kilobytes, while the booking itself is a few hundred characters. Only what a person reading the
// email would see is kept: link URLs, images and hidden text are dropped, and table rows become
// lines. Comments, <head>, <style> and <script> are removed by html-to-markdown itself.
package emailtext

import (
	"bytes"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/JohannesKaufmann/html-to-markdown/v2/converter"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/base"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/commonmark"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/strikethrough"
	"github.com/jhillyerd/enmime/v2"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// MaxLen is the most characters Markdown returns; longer text is cut and ends with Truncated.
const MaxLen = 20000

// Truncated ends text that was cut at MaxLen.
const Truncated = "\n\n[truncated]"

// ErrNoText is returned for an email with neither an HTML nor a plain-text body.
var ErrNoText = errors.New("email has no text or HTML body")

// Markdown returns the body of a raw email as Markdown. The HTML body is used when there is one:
// platforms put the same booking in both, and their plain-text versions are often longer.
func Markdown(raw []byte) (string, error) {
	env, err := enmime.ReadEnvelope(bytes.NewReader(raw))
	if err != nil {
		return "", fmt.Errorf("parse email: %w", err)
	}
	var text string
	switch {
	case strings.TrimSpace(env.HTML) != "":
		text, err = fromHTML(env.HTML)
		if err != nil {
			return "", err
		}
	case strings.TrimSpace(env.Text) != "":
		text = env.Text
	default:
		return "", ErrNoText
	}
	return truncate(tidy(text)), nil
}

func fromHTML(s string) (string, error) {
	doc, err := html.Parse(strings.NewReader(s))
	if err != nil {
		return "", fmt.Errorf("parse html: %w", err)
	}
	clean(doc)
	conv := converter.NewConverter(
		converter.WithPlugins(
			base.NewBasePlugin(),
			commonmark.NewCommonmarkPlugin(),
			// Crossed-out text is an old value in change emails: it must not read like the new one.
			strikethrough.NewStrikethroughPlugin(),
		),
		// The reader is an LLM, not a Markdown renderer: escaping would change values such as
		// "TG1~10:30" or "john_doe@example.com".
		converter.WithEscapeMode(converter.EscapeModeDisabled),
	)
	md, err := conv.ConvertNode(doc)
	if err != nil {
		return "", fmt.Errorf("convert html: %w", err)
	}
	return string(md), nil
}

// clean removes from n what a reader would not see and unwraps links, keeping their text.
func clean(n *html.Node) {
	for c := n.FirstChild; c != nil; {
		next := c.NextSibling
		switch {
		case c.Type == html.ElementNode && invisible(c):
			n.RemoveChild(c)
		case c.Type == html.ElementNode && c.DataAtom == atom.A:
			clean(c)
			unwrapLink(c)
		default:
			if c.Type == html.ElementNode {
				flattenTable(c)
				markStruck(c)
			}
			clean(c)
		}
		c = next
	}
}

// hiddenStyle matches inline styles that hide an element. Airbnb, for one, repeats button labels in a
// transparent (opacity: 0) copy for screen readers.
var hiddenStyle = regexp.MustCompile(`(?i)display\s*:\s*none|visibility\s*:\s*hidden|mso-hide\s*:\s*all|opacity\s*:\s*0*(\.0*)?\s*(;|$)`)

func invisible(n *html.Node) bool {
	switch n.DataAtom {
	case atom.Img, atom.Picture, atom.Svg:
		return true
	}
	_, hidden := attr(n, "hidden")
	style, _ := attr(n, "style")
	return hidden || hiddenStyle.MatchString(style)
}

// unwrapLink replaces a link by its content. The URL is dropped: the booking is in the text, and
// link URLs (mostly click tracking) can be longer than the whole booking. Email addresses and
// phone numbers are kept when the text around the link does not show them already.
func unwrapLink(a *html.Node) {
	href, _ := attr(a, "href")
	text := strings.TrimSpace(textOf(a))
	around := strings.ToLower(textOf(a.Parent)) // includes the link's own text
	if value := contact(href); value != "" && !strings.Contains(around, strings.ToLower(value)) {
		if text != "" {
			value = " (" + value + ")"
		}
		a.AppendChild(&html.Node{Type: html.TextNode, Data: value})
	}
	parent := a.Parent
	for c := a.FirstChild; c != nil; {
		next := c.NextSibling
		a.RemoveChild(c)
		parent.InsertBefore(c, a)
		c = next
	}
	parent.RemoveChild(a)
}

// contact returns the address of a mailto: link or the number of a tel: link, or "".
func contact(href string) string {
	scheme, value, ok := strings.Cut(strings.TrimSpace(href), ":")
	if !ok || !strings.EqualFold(scheme, "mailto") && !strings.EqualFold(scheme, "tel") {
		return ""
	}
	value, _, _ = strings.Cut(value, "?")
	if unescaped, err := url.PathUnescape(value); err == nil {
		value = unescaped
	}
	return strings.TrimSpace(value)
}

// flattenTable turns table rows into lines with cells separated by spaces. Emails use tables for
// layout; as Markdown tables they would cost more and say less.
func flattenTable(n *html.Node) {
	switch n.DataAtom {
	case atom.Table, atom.Thead, atom.Tbody, atom.Tfoot, atom.Tr:
		n.DataAtom, n.Data = atom.Div, "div"
	case atom.Td, atom.Th:
		n.DataAtom, n.Data = atom.Span, "span"
		n.Parent.InsertBefore(&html.Node{Type: html.TextNode, Data: " "}, n)
	}
}

var lineThrough = regexp.MustCompile(`(?i)text-decoration(-line)?\s*:[^;]*line-through`)

// markStruck wraps the content of an element crossed out with CSS in <del>, which becomes ~~text~~.
// GetYourGuide, for one, shows a changed value as the new one followed by the old one crossed out.
func markStruck(n *html.Node) {
	style, _ := attr(n, "style")
	if !lineThrough.MatchString(style) {
		return
	}
	del := &html.Node{Type: html.ElementNode, DataAtom: atom.Del, Data: "del"}
	for c := n.FirstChild; c != nil; {
		next := c.NextSibling
		n.RemoveChild(c)
		del.AppendChild(c)
		c = next
	}
	n.AppendChild(del)
}

func attr(n *html.Node, key string) (string, bool) {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val, true
		}
	}
	return "", false
}

func textOf(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return b.String()
}

var (
	urlPattern = regexp.MustCompile(`https?://[^\s<>()\[\]"']+`)
	spaces     = regexp.MustCompile(`[ \t]+`)
	blankLines = regexp.MustCompile(`\n{3,}`)
	characters = strings.NewReplacer(
		// Padding that emails put after their preview text.
		"\u034f", "", "\u00ad", "", "\u200b", "", "\u200c", "", "\u200d", "", "\u2060", "", "\ufeff", "",
		// No-break spaces, such as the narrow one some platforms put before AM and PM.
		"\u00a0", " ", "\u202f", " ", "\u2007", " ",
	)
)

// tidy shortens the URLs left in the text, such as in plain-text bodies or link text, to their
// host, removes invisible characters, turns no-break spaces into spaces and collapses whitespace.
func tidy(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = urlPattern.ReplaceAllStringFunc(s, shortURL)
	s = characters.Replace(s)
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimSpace(spaces.ReplaceAllString(line, " "))
	}
	s = blankLines.ReplaceAllString(strings.Join(lines, "\n"), "\n\n")
	return strings.TrimSpace(s)
}

// shortURL returns "host/…" for a URL, or just "host" if it has no path or query.
func shortURL(s string) string {
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return "[link]"
	}
	host := strings.TrimPrefix(u.Host, "www.")
	if strings.Trim(u.Path, "/") == "" && u.RawQuery == "" && u.Fragment == "" {
		return host
	}
	return host + "/…"
}

func truncate(s string) string {
	r := []rune(s)
	if len(r) <= MaxLen {
		return s
	}
	return strings.TrimSpace(string(r[:MaxLen-len([]rune(Truncated))])) + Truncated
}
