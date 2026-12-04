package wikilink

import "testing"

func TestParse(t *testing.T) {
	content := "# Título\n" +
		"Veja [[Ideias]] e [[Projetos/Trama#Arquitetura|arquitetura]].\n" +
		"![[diagrama.png]] e [manual](docs/Manual%20v2.pdf)\n" +
		"Ignorar `[[codigo]]` e [site](https://exemplo.com) e [ancora](#topo)\n" +
		"```\n[[dentro do bloco]]\n```\n" +
		"Fim [[Ideias]]"

	got := Parse(content)
	want := []Link{
		{Target: "Ideias", Kind: Wiki, Line: 2},
		{Target: "Projetos/Trama", Heading: "Arquitetura", Alias: "arquitetura", Kind: Wiki, Line: 2},
		{Target: "diagrama.png", Embed: true, Kind: Wiki, Line: 3},
		{Target: "docs/Manual v2.pdf", Alias: "manual", Kind: Markdown, Line: 3},
		{Target: "Ideias", Kind: Wiki, Line: 8},
	}
	if len(got) != len(want) {
		t.Fatalf("esperava %d links, obteve %d: %+v", len(want), len(got), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("link %d: esperava %+v, obteve %+v", i, want[i], got[i])
		}
	}
}
