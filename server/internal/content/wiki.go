package content

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/progression"
)

// Generated wiki tables (docs/architecture/content-pipeline.md, "Generated outputs", and ADR 0012).
// The wiki stays ordinary committed Markdown; dataval rewrites the generated part between two
// marker comments, and the fast check fails if it's stale, like the protocol codecs. GitHub and the
// site generator both hide the comments.

// WikiXPPage is the wiki page holding the XP table, relative to wiki/.
const WikiXPPage = "levels-and-xp.md"

const (
	xpTableStart = "<!-- xp-table: generated from data/progression.json by dataval -emit-wiki. Don't edit by hand. -->"
	xpTableEnd   = "<!-- /xp-table -->"
)

// XPTableMarkdown is the XP table for the wiki: the total XP to reach each level, in two side-by-side
// halves so it's half as long.
func XPTableMarkdown(t *progression.Table) string {
	var b strings.Builder
	b.WriteString("| Level | XP | Level | XP |\n|---|---|---|---|\n")
	half := (t.MaxLevel + 1) / 2
	for l := 1; l <= half; l++ {
		fmt.Fprintf(&b, "| %d | %s |", l, thousands(t.XPForLevel(l)))
		if r := l + half; r <= t.MaxLevel {
			fmt.Fprintf(&b, " %d | %s |", r, thousands(t.XPForLevel(r)))
		} else {
			b.WriteString("  |  |")
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// thousands writes n with comma separators: 6387165 -> 6,387,165.
func thousands(n int64) string {
	s := strconv.FormatInt(n, 10)
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	return b.String()
}

// WikiFiles returns every generated wiki file's new contents, by path relative to wiki/, worked out
// from the current files in wikiDir.
func (c *Content) WikiFiles(wikiDir string) (map[string][]byte, error) {
	path := filepath.Join(wikiDir, WikiXPPage)
	old, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	updated, err := replaceBetween(old, xpTableStart, xpTableEnd, XPTableMarkdown(c.XP))
	if err != nil {
		return nil, fmt.Errorf("wiki/%s: %w", WikiXPPage, err)
	}
	return map[string][]byte{WikiXPPage: updated}, nil
}

// StaleWiki lists the generated wiki files that don't match data/ (relative to wiki/).
func (c *Content) StaleWiki(wikiDir string) ([]string, error) {
	files, err := c.WikiFiles(wikiDir)
	if err != nil {
		return nil, err
	}
	var stale []string
	for name, want := range files {
		have, err := os.ReadFile(filepath.Join(wikiDir, name))
		if err != nil {
			return nil, err
		}
		if !bytes.Equal(have, want) {
			stale = append(stale, name)
		}
	}
	return stale, nil
}

// EmitWiki rewrites the generated parts of the wiki pages in wikiDir. It returns the files it
// changed.
func (c *Content) EmitWiki(wikiDir string) ([]string, error) {
	stale, err := c.StaleWiki(wikiDir)
	if err != nil || len(stale) == 0 {
		return nil, err
	}
	files, err := c.WikiFiles(wikiDir)
	if err != nil {
		return nil, err
	}
	for _, name := range stale {
		if err := os.WriteFile(filepath.Join(wikiDir, name), files[name], 0o644); err != nil {
			return nil, err
		}
	}
	return stale, nil
}

// replaceBetween replaces what's between the start and end marker lines with body.
func replaceBetween(doc []byte, start, end, body string) ([]byte, error) {
	s := bytes.Index(doc, []byte(start+"\n"))
	if s < 0 {
		return nil, fmt.Errorf("no %q line", start)
	}
	from := s + len(start) + 1
	e := bytes.Index(doc[from:], []byte(end))
	if e < 0 {
		return nil, fmt.Errorf("no %q after %q", end, start)
	}
	out := append([]byte(nil), doc[:from]...)
	out = append(out, body...)
	return append(out, doc[from+e:]...), nil
}
