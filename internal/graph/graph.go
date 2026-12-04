// Package graph constrói o grafo de referências do vault e oferece
// travessias (vizinhança, caminho mais curto, órfãos).
package graph

import (
	"sort"

	"github.com/nataferreiradev/trama/internal/vault"
	"github.com/nataferreiradev/trama/internal/wikilink"
)

// Direction controla quais arestas uma travessia segue.
type Direction int

const (
	Out  Direction = iota // links que saem da nota
	In                    // backlinks
	Both                  // ambos
)

// ParseDirection converte "out", "in" ou "both".
func ParseDirection(s string) (Direction, bool) {
	switch s {
	case "out":
		return Out, true
	case "in":
		return In, true
	case "both", "":
		return Both, true
	}
	return Both, false
}

// Edge é uma referência resolvida entre dois arquivos.
type Edge struct {
	From, To *vault.File
	Link     wikilink.Link
}

// Broken é um link cujo destino não existe no vault.
type Broken struct {
	From *vault.File
	Link wikilink.Link
}

// Graph guarda arestas de saída e de entrada por arquivo.
type Graph struct {
	Vault  *vault.Vault
	Out    map[*vault.File][]Edge
	In     map[*vault.File][]Edge
	Broken []Broken
}

// Build resolve todos os links do vault.
func Build(v *vault.Vault) *Graph {
	g := &Graph{Vault: v, Out: map[*vault.File][]Edge{}, In: map[*vault.File][]Edge{}}
	for _, f := range v.Files {
		for _, l := range f.Links {
			to := v.Resolve(l.Target, f)
			if to == nil {
				g.Broken = append(g.Broken, Broken{From: f, Link: l})
				continue
			}
			e := Edge{From: f, To: to, Link: l}
			g.Out[f] = append(g.Out[f], e)
			g.In[to] = append(g.In[to], e)
		}
	}
	return g
}

// Neighbors retorna os vizinhos distintos de f, em ordem estável.
func (g *Graph) Neighbors(f *vault.File, dir Direction) []*vault.File {
	seen := map[*vault.File]bool{}
	var out []*vault.File
	add := func(n *vault.File) {
		if n != f && !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	if dir == Out || dir == Both {
		for _, e := range g.Out[f] {
			add(e.To)
		}
	}
	if dir == In || dir == Both {
		for _, e := range g.In[f] {
			add(e.From)
		}
	}
	return out
}

// Neighborhood faz uma BFS a partir de start e retorna a distância de cada
// arquivo alcançado até depth saltos (start tem distância 0). depth < 0 é ilimitado.
func (g *Graph) Neighborhood(start *vault.File, depth int, dir Direction) map[*vault.File]int {
	dist := map[*vault.File]int{start: 0}
	queue := []*vault.File{start}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if depth >= 0 && dist[cur] >= depth {
			continue
		}
		for _, n := range g.Neighbors(cur, dir) {
			if _, ok := dist[n]; !ok {
				dist[n] = dist[cur] + 1
				queue = append(queue, n)
			}
		}
	}
	return dist
}

// Ordered devolve os arquivos de uma vizinhança ordenados por distância e caminho.
func Ordered(dist map[*vault.File]int) []*vault.File {
	out := make([]*vault.File, 0, len(dist))
	for f := range dist {
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool {
		if dist[out[i]] != dist[out[j]] {
			return dist[out[i]] < dist[out[j]]
		}
		return out[i].Rel < out[j].Rel
	})
	return out
}

// ShortestPath encontra o menor caminho entre a e b, ou nil.
func (g *Graph) ShortestPath(a, b *vault.File, dir Direction) []*vault.File {
	prev := map[*vault.File]*vault.File{a: nil}
	queue := []*vault.File{a}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if cur == b {
			var p []*vault.File
			for n := b; n != nil; n = prev[n] {
				p = append([]*vault.File{n}, p...)
			}
			return p
		}
		for _, n := range g.Neighbors(cur, dir) {
			if _, ok := prev[n]; !ok {
				prev[n] = cur
				queue = append(queue, n)
			}
		}
	}
	return nil
}

// Orphans retorna notas sem links de entrada nem de saída.
func (g *Graph) Orphans() []*vault.File {
	var out []*vault.File
	for _, f := range g.Vault.Files {
		if len(g.Out[f]) == 0 && len(g.In[f]) == 0 {
			out = append(out, f)
		}
	}
	return out
}
