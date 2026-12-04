package cli

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/nataferreiradev/trama/internal/graph"
	"github.com/nataferreiradev/trama/internal/vault"
)

func cmdGraph(e *Env, args []string) error {
	fs := newFlagSet(e, "graph", usageFor("graph"))
	depth := fs.Int("depth", 2, "saltos a partir da nota (-1 = ilimitado)")
	dirFlag := fs.String("dir", "out", "direção dos links: out, in ou both")
	format := fs.String("format", "tree", "tree, dot, mermaid ou json")
	pos, err := parseFlags(fs, args)
	if err != nil {
		return err
	}
	dir, ok := graph.ParseDirection(*dirFlag)
	if !ok {
		return fmt.Errorf("--dir inválido: %s", *dirFlag)
	}
	v, g, err := e.load()
	if err != nil {
		return err
	}

	var start *vault.File
	nodes := v.Files
	if len(pos) > 0 {
		if start, err = v.MustResolve(strings.Join(pos, " ")); err != nil {
			return err
		}
		nodes = graph.Ordered(g.Neighborhood(start, *depth, dir))
	}
	edges := subgraphEdges(g, nodes)

	switch *format {
	case "tree":
		if start != nil {
			renderTree(e, g, start, *depth, dir)
		} else {
			renderAdjacency(e, g, v)
		}
	case "dot":
		renderDot(e, nodes, edges)
	case "mermaid":
		renderMermaid(e, nodes, edges)
	case "json":
		return renderJSON(e, nodes, edges)
	default:
		return fmt.Errorf("--format inválido: %s", *format)
	}
	return nil
}

// subgraphEdges devolve uma aresta por par (origem, destino) entre os nós dados.
func subgraphEdges(g *graph.Graph, nodes []*vault.File) []graph.Edge {
	in := map[*vault.File]bool{}
	for _, n := range nodes {
		in[n] = true
	}
	type pair struct{ a, b *vault.File }
	seen := map[pair]bool{}
	var out []graph.Edge
	for _, n := range nodes {
		for _, e := range g.Out[n] {
			p := pair{e.From, e.To}
			if in[e.To] && !seen[p] {
				seen[p] = true
				out = append(out, e)
			}
		}
	}
	return out
}

func renderTree(e *Env, g *graph.Graph, start *vault.File, depth int, dir graph.Direction) {
	e.printf("%s\n", label(start))
	visited := map[*vault.File]bool{start: true}
	var walk func(f *vault.File, prefix string, level int)
	walk = func(f *vault.File, prefix string, level int) {
		if depth >= 0 && level >= depth {
			return
		}
		ns := g.Neighbors(f, dir)
		for i, n := range ns {
			branch, next := "├── ", "│   "
			if i == len(ns)-1 {
				branch, next = "└── ", "    "
			}
			mark := ""
			if dir == graph.Both {
				mark = arrow(g, f, n) + " "
			}
			if visited[n] {
				e.printf("%s%s%s%s ↺\n", prefix, branch, mark, label(n))
				continue
			}
			visited[n] = true
			e.printf("%s%s%s%s\n", prefix, branch, mark, label(n))
			walk(n, prefix+next, level+1)
		}
	}
	walk(start, "", 0)
}

func renderAdjacency(e *Env, g *graph.Graph, v *vault.Vault) {
	for _, f := range v.Notes() {
		ns := g.Neighbors(f, graph.Out)
		if len(ns) == 0 {
			continue
		}
		e.printf("%s\n", label(f))
		for i, n := range ns {
			branch := "├── "
			if i == len(ns)-1 {
				branch = "└── "
			}
			e.printf("%s%s\n", branch, label(n))
		}
	}
}

func label(f *vault.File) string {
	if f.IsNote {
		return f.Name()
	}
	return "📎 " + f.Rel
}

func renderDot(e *Env, nodes []*vault.File, edges []graph.Edge) {
	e.printf("digraph trama {\n  rankdir=LR;\n  node [fontname=\"Helvetica\"];\n")
	for _, n := range nodes {
		shape := "box"
		if !n.IsNote {
			shape = "note"
		}
		e.printf("  %q [label=%q, shape=%s];\n", n.Rel, n.Title, shape)
	}
	for _, ed := range edges {
		style := ""
		if ed.Link.Embed {
			style = " [style=dashed]"
		}
		e.printf("  %q -> %q%s;\n", ed.From.Rel, ed.To.Rel, style)
	}
	e.printf("}\n")
}

func renderMermaid(e *Env, nodes []*vault.File, edges []graph.Edge) {
	ids := map[*vault.File]string{}
	e.printf("graph LR\n")
	for i, n := range nodes {
		ids[n] = fmt.Sprintf("n%d", i)
		text := strings.ReplaceAll(n.Title, `"`, "'")
		if n.IsNote {
			e.printf("  %s[\"%s\"]\n", ids[n], text)
		} else {
			e.printf("  %s[(\"%s\")]\n", ids[n], text)
		}
	}
	for _, ed := range edges {
		arrowStr := "-->"
		if ed.Link.Embed {
			arrowStr = "-.->"
		}
		e.printf("  %s %s %s\n", ids[ed.From], arrowStr, ids[ed.To])
	}
}

func renderJSON(e *Env, nodes []*vault.File, edges []graph.Edge) error {
	type node struct {
		ID    string   `json:"id"`
		Title string   `json:"title"`
		Type  string   `json:"type"`
		Tags  []string `json:"tags,omitempty"`
	}
	type edge struct {
		From    string `json:"from"`
		To      string `json:"to"`
		Line    int    `json:"line"`
		Embed   bool   `json:"embed,omitempty"`
		Heading string `json:"heading,omitempty"`
	}
	out := struct {
		Nodes []node `json:"nodes"`
		Edges []edge `json:"edges"`
	}{Nodes: []node{}, Edges: []edge{}}
	for _, n := range nodes {
		t := "attachment"
		if n.IsNote {
			t = "note"
		}
		out.Nodes = append(out.Nodes, node{ID: n.Rel, Title: n.Title, Type: t, Tags: n.Tags})
	}
	for _, ed := range edges {
		out.Edges = append(out.Edges, edge{From: ed.From.Rel, To: ed.To.Rel, Line: ed.Link.Line, Embed: ed.Link.Embed, Heading: ed.Link.Heading})
	}
	enc := json.NewEncoder(e.Out)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}
