// Package markdown renders Obsidian-flavoured Markdown to sanitized HTML (D10).
package markdown

import (
	"bytes"
	"regexp"
	"strings"

	"github.com/microcosm-cc/bluemonday"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"go.abhg.dev/goldmark/wikilink"

	"tast/internal/consts"
)

const (
	frontmatterOpen  = "---\n"
	frontmatterClose = "\n---\n"
)

type Renderer struct {
	md     goldmark.Markdown
	policy *bluemonday.Policy
}

// ponytail: callouts (> [!note]) render as plain blockquotes; add a callout extension when the look matters.
func New() *Renderer {
	policy := bluemonday.UGCPolicy()
	policy.AllowAttrs("type").Matching(regexp.MustCompile(`^checkbox$`)).OnElements("input")
	policy.AllowAttrs("checked", "disabled").OnElements("input")

	return &Renderer{
		md: goldmark.New(goldmark.WithExtensions(
			extension.GFM, // tables, strikethrough, autolinks, task checkboxes
			&wikilink.Extender{Resolver: searchResolver{}},
		)),
		policy: policy,
	}
}

// Render turns note Markdown into HTML that is safe to show to other members.
func (r *Renderer) Render(src string) (string, error) {
	var buf bytes.Buffer
	if err := r.md.Convert([]byte(stripFrontmatter(src)), &buf); err != nil {
		return "", err
	}
	return r.policy.Sanitize(buf.String()), nil
}

// searchResolver points [[wikilinks]] at a search for their target, since titles aren't unique.
type searchResolver struct{}

func (searchResolver) ResolveWikilink(n *wikilink.Node) ([]byte, error) {
	return append([]byte(consts.WikilinkHrefPrefix), n.Target...), nil
}

func stripFrontmatter(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	if !strings.HasPrefix(s, frontmatterOpen) {
		return s
	}
	rest := s[len(frontmatterOpen):]
	if end := strings.Index(rest, frontmatterClose); end >= 0 {
		return rest[end+len(frontmatterClose):]
	}
	return s
}
