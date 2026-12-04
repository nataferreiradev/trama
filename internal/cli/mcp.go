package cli

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/nataferreiradev/trama/internal/mcp"
)

func cmdAppend(e *Env, args []string) error {
	fs := newFlagSet(e, "append")
	text := fs.String("text", "", "texto a acrescentar (padrão: entrada padrão)")
	pos, err := parseFlags(fs, args)
	if err != nil {
		return err
	}
	f, _, err := resolveArg(e, pos, "append")
	if err != nil {
		return err
	}
	if !f.IsNote {
		return fmt.Errorf("%s não é uma nota", f.Rel)
	}
	add := *text
	if add == "" {
		data, err := io.ReadAll(os.Stdin)
		if err != nil {
			return err
		}
		add = string(data)
	}
	if strings.TrimSpace(add) == "" {
		return fmt.Errorf("nada para acrescentar")
	}
	var b strings.Builder
	if !strings.HasSuffix(f.Content, "\n") {
		b.WriteString("\n")
	}
	b.WriteString(add)
	if !strings.HasSuffix(add, "\n") {
		b.WriteString("\n")
	}
	out, err := os.OpenFile(f.Abs, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer out.Close()
	if _, err := out.WriteString(b.String()); err != nil {
		return err
	}
	e.printf("acrescentado em %s\n", f.Rel)
	return nil
}

func cmdMCP(e *Env, args []string) error {
	// Falha cedo se não houver vault, em vez de errar em cada chamada.
	if _, _, err := e.load(); err != nil {
		return err
	}
	srv := &mcp.Server{Name: "trama", Version: Version, Tools: mcpTools(e.VaultFlag)}
	return srv.Serve(os.Stdin, os.Stdout)
}

// mcpTools expõe os comandos da CLI como ferramentas. Cada chamada recarrega
// o vault, então edições feitas fora do servidor aparecem imediatamente.
func mcpTools(vaultFlag string) []mcp.Tool {
	run := func(cmd string, args ...string) (string, error) {
		var buf bytes.Buffer
		e := &Env{VaultFlag: vaultFlag, Out: &buf, Err: &buf}
		for _, c := range commands {
			if c.name == cmd {
				err := c.run(e, args)
				return strings.TrimRight(buf.String(), "\n"), err
			}
		}
		return "", fmt.Errorf("comando desconhecido: %s", cmd)
	}
	name := prop("string", "Nome da nota (sem .md), caminho relativo ou nome de anexo com extensão")
	depth := prop("integer", "Quantos saltos de link seguir (-1 = ilimitado)")
	dir := enumProp("Sentido dos links: out (o que a nota cita), in (quem cita a nota) ou both", "out", "in", "both")

	return []mcp.Tool{
		{
			Name:        "search",
			Description: "Busca textual nas notas e anexos de texto (todos os termos, sem diferenciar maiúsculas/acentos). Com 'from', restringe à vizinhança dessa nota no grafo de links e ranqueia pela proximidade.",
			Schema: schema(map[string]any{
				"query": prop("string", "Termos separados por espaço"),
				"from":  prop("string", "Nota de partida para restringir a busca ao grafo"),
				"depth": depth, "dir": dir,
				"tag":   prop("string", "Filtrar por tag"),
				"limit": prop("integer", "Máximo de resultados (padrão 20)"),
			}),
			ReadOnly: true,
			Handler: func(a map[string]any) (string, error) {
				args := append([]string{"--"}, strings.Fields(str(a, "query"))...)
				args = appendOpt(args, a, "from", "depth", "dir", "tag", "limit")
				if len(args) == 1 {
					return "", fmt.Errorf("informe query, from ou tag")
				}
				return run("search", args...)
			},
		},
		{
			Name:        "read",
			Description: "Lê o conteúdo completo de uma nota ou anexo de texto.",
			Schema:      schema(map[string]any{"name": name}, "name"),
			ReadOnly:    true,
			Handler:     func(a map[string]any) (string, error) { return run("show", str(a, "name")) },
		},
		{
			Name:        "context",
			Description: "Lê uma nota junto com o conteúdo de tudo que ela referencia (ou que a referencia), em ordem de distância no grafo. Ideal para entender um tópico inteiro.",
			Schema:      schema(map[string]any{"name": name, "depth": depth, "dir": dir}, "name"),
			ReadOnly:    true,
			Handler: func(a map[string]any) (string, error) {
				return run("context", appendOpt([]string{str(a, "name")}, a, "depth", "dir")...)
			},
		},
		{
			Name:        "info",
			Description: "Metadados de um arquivo: título, caminho, tags e contagem de links de entrada e saída.",
			Schema:      schema(map[string]any{"name": name}, "name"),
			ReadOnly:    true,
			Handler:     func(a map[string]any) (string, error) { return run("info", str(a, "name")) },
		},
		{
			Name:        "links",
			Description: "Links de saída de uma nota, com linha e destino resolvido (inclui links quebrados).",
			Schema:      schema(map[string]any{"name": name}, "name"),
			ReadOnly:    true,
			Handler:     func(a map[string]any) (string, error) { return run("links", str(a, "name")) },
		},
		{
			Name:        "backlinks",
			Description: "Quem referencia um arquivo, com a linha de contexto de cada referência.",
			Schema:      schema(map[string]any{"name": name}, "name"),
			ReadOnly:    true,
			Handler:     func(a map[string]any) (string, error) { return run("backlinks", str(a, "name")) },
		},
		{
			Name:        "graph",
			Description: "Grafo de links do vault inteiro ou da vizinhança de uma nota, em árvore, mermaid, dot ou json.",
			Schema: schema(map[string]any{
				"name":  prop("string", "Nota central (opcional; sem ela mostra o vault inteiro)"),
				"depth": depth, "dir": dir,
				"format": enumProp("Formato de saída (padrão tree)", "tree", "mermaid", "dot", "json"),
			}),
			ReadOnly: true,
			Handler: func(a map[string]any) (string, error) {
				var args []string
				if n := str(a, "name"); n != "" {
					args = append(args, n)
				}
				return run("graph", appendOpt(args, a, "depth", "dir", "format")...)
			},
		},
		{
			Name:        "path",
			Description: "Menor caminho de links entre dois arquivos.",
			Schema: schema(map[string]any{
				"from": prop("string", "Origem"), "to": prop("string", "Destino"), "dir": dir,
			}, "from", "to"),
			ReadOnly: true,
			Handler: func(a map[string]any) (string, error) {
				return run("path", appendOpt([]string{str(a, "from"), str(a, "to")}, a, "dir")...)
			},
		},
		{
			Name:        "list",
			Description: "Lista arquivos do vault.",
			Schema: schema(map[string]any{
				"kind": enumProp("O que listar (padrão all)", "all", "notes", "attachments"),
				"tag":  prop("string", "Filtrar por tag"),
			}),
			ReadOnly: true,
			Handler: func(a map[string]any) (string, error) {
				var args []string
				switch str(a, "kind") {
				case "notes":
					args = append(args, "--notes")
				case "attachments":
					args = append(args, "--attachments")
				}
				return run("ls", appendOpt(args, a, "tag")...)
			},
		},
		{
			Name:        "overview",
			Description: "Resumo do vault: estatísticas, tags, links quebrados e arquivos órfãos.",
			Schema:      schema(map[string]any{}),
			ReadOnly:    true,
			Handler: func(a map[string]any) (string, error) {
				var b strings.Builder
				for _, s := range []struct{ title, cmd string }{
					{"## Estatísticas", "stats"}, {"## Tags", "tags"},
					{"## Links quebrados", "broken"}, {"## Órfãos", "orphans"},
				} {
					out, _ := run(s.cmd)
					if out == "" {
						out = "(nenhum)"
					}
					fmt.Fprintf(&b, "%s\n%s\n\n", s.title, out)
				}
				return strings.TrimSpace(b.String()), nil
			},
		},
		{
			Name:        "create_note",
			Description: "Cria uma nota nova. Use [[wiki links]] no corpo para ligá-la a outras notas ou anexos.",
			Schema: schema(map[string]any{
				"title": prop("string", "Título (vira o nome do arquivo)"),
				"body":  prop("string", "Conteúdo Markdown"),
				"tags":  prop("string", "Tags separadas por vírgula"),
				"dir":   prop("string", "Subpasta dentro do vault"),
			}, "title"),
			Handler: func(a map[string]any) (string, error) {
				return run("new", appendOpt([]string{"--", str(a, "title")}, a, "body", "tags", "dir")...)
			},
		},
		{
			Name:        "append_note",
			Description: "Acrescenta texto Markdown ao fim de uma nota existente.",
			Schema:      schema(map[string]any{"name": name, "text": prop("string", "Texto a acrescentar")}, "name", "text"),
			Handler: func(a map[string]any) (string, error) {
				return run("append", "--text", str(a, "text"), "--", str(a, "name"))
			},
		},
	}
}

// appendOpt coloca "--chave valor" de cada argumento presente antes de args,
// para que um "--" em args (fim das opções) não as engula.
func appendOpt(args []string, a map[string]any, keys ...string) []string {
	var opts []string
	for _, k := range keys {
		if v := str(a, k); v != "" {
			opts = append(opts, "--"+k, v)
		}
	}
	return append(opts, args...)
}

func str(a map[string]any, k string) string {
	switch v := a[k].(type) {
	case string:
		return v
	case float64:
		return fmt.Sprintf("%d", int(v))
	case bool:
		return fmt.Sprintf("%t", v)
	}
	return ""
}

func prop(typ, desc string) map[string]any {
	return map[string]any{"type": typ, "description": desc}
}

func enumProp(desc string, values ...string) map[string]any {
	return map[string]any{"type": "string", "description": desc, "enum": values}
}

func schema(props map[string]any, required ...string) map[string]any {
	s := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}
