// Package wikilink extrai links de documentos Markdown: wiki links
// ([[Nota]], [[Nota#Seção|apelido]], ![[imagem.png]]) e links Markdown
// para arquivos locais ([texto](docs/manual.pdf)).
package wikilink

import (
	"net/url"
	"regexp"
	"strings"
)

// Kind identifica a sintaxe usada pelo link.
type Kind int

const (
	Wiki Kind = iota
	Markdown
)

// Link é uma referência encontrada em um documento.
type Link struct {
	Target  string // destino sem seção/apelido, ex: "Projetos/Ideia" ou "foto.png"
	Heading string // parte após '#', ex: "Seção" ou "^bloco"
	Alias   string // texto exibido
	Embed   bool   // prefixado com '!'
	Kind    Kind
	Line    int // linha (1-based) onde o link aparece
}

var (
	wikiRe     = regexp.MustCompile(`(!?)\[\[([^\[\]\n]+?)\]\]`)
	mdLinkRe   = regexp.MustCompile(`(!?)\[([^\]\n]*)\]\(\s*<?([^)\s>]+)>?(?:\s+"[^"]*")?\s*\)`)
	inlineCode = regexp.MustCompile("`[^`\n]*`")
	schemeRe   = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]*:`)
)

// Parse retorna todos os links do conteúdo, ignorando blocos e trechos de código.
func Parse(content string) []Link {
	var links []Link
	inFence := false
	fence := ""
	for i, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(line)
		if f := fenceMarker(trimmed); f != "" {
			if !inFence {
				inFence, fence = true, f
				continue
			}
			if strings.HasPrefix(trimmed, fence) {
				inFence = false
				continue
			}
		}
		if inFence {
			continue
		}
		line = inlineCode.ReplaceAllStringFunc(line, func(s string) string {
			return strings.Repeat(" ", len(s))
		})
		for _, m := range wikiRe.FindAllStringSubmatch(line, -1) {
			l := parseWikiInner(m[2])
			if l.Target == "" {
				continue
			}
			l.Embed = m[1] == "!"
			l.Line = i + 1
			links = append(links, l)
		}
		for _, m := range mdLinkRe.FindAllStringSubmatch(line, -1) {
			l, ok := parseMarkdownTarget(m[3])
			if !ok {
				continue
			}
			l.Alias = m[2]
			l.Embed = m[1] == "!"
			l.Line = i + 1
			links = append(links, l)
		}
	}
	return links
}

func fenceMarker(s string) string {
	switch {
	case strings.HasPrefix(s, "```"):
		return "```"
	case strings.HasPrefix(s, "~~~"):
		return "~~~"
	}
	return ""
}

func parseWikiInner(inner string) Link {
	var l Link
	l.Kind = Wiki
	target := inner
	if i := strings.Index(target, "|"); i >= 0 {
		l.Alias = strings.TrimSpace(target[i+1:])
		target = target[:i]
	}
	if i := strings.Index(target, "#"); i >= 0 {
		l.Heading = strings.TrimSpace(target[i+1:])
		target = target[:i]
	}
	l.Target = strings.TrimSpace(target)
	return l
}

func parseMarkdownTarget(raw string) (Link, bool) {
	if raw == "" || strings.HasPrefix(raw, "#") || schemeRe.MatchString(raw) {
		return Link{}, false
	}
	target := raw
	var heading string
	if i := strings.Index(target, "#"); i >= 0 {
		heading = target[i+1:]
		target = target[:i]
	}
	if dec, err := url.PathUnescape(target); err == nil {
		target = dec
	}
	if target == "" {
		return Link{}, false
	}
	return Link{Target: target, Heading: heading, Kind: Markdown}, true
}
