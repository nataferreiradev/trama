package graph

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/nataferreiradev/trama/internal/vault"
)

func writeVault(t *testing.T, files map[string]string) *vault.Vault {
	t.Helper()
	root := t.TempDir()
	if err := vault.Init(root); err != nil {
		t.Fatal(err)
	}
	for name, content := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	v, err := vault.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestGraph(t *testing.T) {
	v := writeVault(t, map[string]string{
		"A.md":                   "[[B]] e ![[diagrama.png]]",
		"B.md":                   "[[pasta/C|cê]] e [[Fantasma]]",
		"pasta/C.md":             "[pdf](../attachments/manual.pdf)",
		"Solta.md":               "sem links",
		"diagrama.png":           "png",
		"attachments/manual.pdf": "pdf",
	})
	g := Build(v)
	a, _ := v.MustResolve("A")
	c, _ := v.MustResolve("C")
	pdf, _ := v.MustResolve("manual.pdf")
	solta, _ := v.MustResolve("Solta")

	if len(g.Broken) != 1 || g.Broken[0].Link.Target != "Fantasma" {
		t.Fatalf("esperava 1 link quebrado para Fantasma, obteve %+v", g.Broken)
	}
	if len(g.In[pdf]) != 1 || g.In[pdf][0].From != c {
		t.Fatalf("manual.pdf deveria ter backlink de C: %+v", g.In[pdf])
	}

	dist := g.Neighborhood(a, 2, Out)
	if dist[c] != 2 {
		t.Errorf("distância A→C: esperava 2, obteve %d", dist[c])
	}
	if _, ok := dist[pdf]; ok {
		t.Errorf("manual.pdf está a 3 saltos e não deveria aparecer com depth=2")
	}

	path := g.ShortestPath(a, pdf, Out)
	if len(path) != 4 {
		t.Fatalf("caminho A→manual.pdf: esperava 4 nós, obteve %d", len(path))
	}

	orphans := g.Orphans()
	if len(orphans) != 1 || orphans[0] != solta {
		t.Errorf("esperava apenas Solta como órfã, obteve %v", orphans)
	}
}
