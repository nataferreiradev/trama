// Package search faz busca textual no vault, opcionalmente restrita à
// vizinhança de uma nota no grafo e ranqueada pela distância.
package search

import (
	"sort"
	"strings"

	"github.com/nataferreiradev/trama/internal/vault"
)

// Options configura uma busca.
type Options struct {
	Terms       []string
	Scope       map[*vault.File]int // nil busca no vault todo; senão, distância no grafo
	Tag         string
	Attachments bool // incluir anexos (conteúdo de texto ou só o nome)
	MaxHits     int  // linhas de contexto por arquivo
}

// Hit é uma linha que casa com algum termo.
type Hit struct {
	Line int
	Text string
}

// Result é um arquivo que casa com todos os termos.
type Result struct {
	File     *vault.File
	Distance int // -1 quando a busca não tem escopo no grafo
	Score    float64
	Hits     []Hit
}

// Run executa a busca. Termos vazios casam com tudo no escopo.
func Run(v *vault.Vault, opts Options) []Result {
	terms := make([]string, 0, len(opts.Terms))
	for _, t := range opts.Terms {
		if t = Fold(strings.TrimSpace(t)); t != "" {
			terms = append(terms, t)
		}
	}
	if opts.MaxHits == 0 {
		opts.MaxHits = 3
	}
	tag := strings.ToLower(strings.TrimPrefix(opts.Tag, "#"))

	var results []Result
	for _, f := range v.Files {
		dist := -1
		if opts.Scope != nil {
			d, ok := opts.Scope[f]
			if !ok {
				continue
			}
			dist = d
		}
		if !f.IsNote && !opts.Attachments {
			continue
		}
		if tag != "" && !hasTag(f, tag) {
			continue
		}
		text, _ := vault.Text(f)
		r, ok := match(f, text, terms, opts.MaxHits)
		if !ok {
			continue
		}
		r.Distance = dist
		if dist > 0 {
			r.Score /= float64(1 + dist)
		}
		results = append(results, r)
	}
	sort.SliceStable(results, func(i, j int) bool {
		if results[i].Score != results[j].Score {
			return results[i].Score > results[j].Score
		}
		return results[i].File.Rel < results[j].File.Rel
	})
	return results
}

func match(f *vault.File, text string, terms []string, maxHits int) (Result, bool) {
	r := Result{File: f}
	if len(terms) == 0 {
		r.Score = 1
		return r, true
	}
	name := Fold(f.Rel + " " + f.Title)
	body := Fold(text)
	for _, t := range terms {
		inName := strings.Count(name, t)
		inBody := strings.Count(body, t)
		if inName+inBody == 0 {
			return r, false
		}
		r.Score += float64(inBody) + 5*float64(inName)
	}
	for i, line := range strings.Split(text, "\n") {
		if len(r.Hits) >= maxHits {
			break
		}
		fl := Fold(line)
		for _, t := range terms {
			if strings.Contains(fl, t) {
				r.Hits = append(r.Hits, Hit{Line: i + 1, Text: strings.TrimSpace(line)})
				break
			}
		}
	}
	return r, true
}

func hasTag(f *vault.File, tag string) bool {
	for _, t := range f.Tags {
		if t == tag || strings.HasPrefix(t, tag+"/") {
			return true
		}
	}
	return false
}

var accents = strings.NewReplacer(
	"á", "a", "à", "a", "â", "a", "ã", "a", "ä", "a",
	"é", "e", "è", "e", "ê", "e", "ë", "e",
	"í", "i", "ì", "i", "î", "i", "ï", "i",
	"ó", "o", "ò", "o", "ô", "o", "õ", "o", "ö", "o",
	"ú", "u", "ù", "u", "û", "u", "ü", "u",
	"ç", "c", "ñ", "n",
)

// Fold normaliza para comparação: minúsculas e sem acentos.
func Fold(s string) string {
	return accents.Replace(strings.ToLower(s))
}
