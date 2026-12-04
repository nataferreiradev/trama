// Package cli implementa os subcomandos do trama.
package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"github.com/nataferreiradev/trama/internal/graph"
	"github.com/nataferreiradev/trama/internal/vault"
)

// Version é sobrescrita via -ldflags no build.
var Version = "dev"

type command struct {
	name    string
	args    string
	summary string
	run     func(e *Env, args []string) error
}

// Env carrega o estado compartilhado entre comandos.
type Env struct {
	VaultFlag string
	Out       io.Writer
	Err       io.Writer

	v *vault.Vault
	g *graph.Graph
}

func (e *Env) load() (*vault.Vault, *graph.Graph, error) {
	if e.v != nil {
		return e.v, e.g, nil
	}
	root, err := vault.Find(e.VaultFlag)
	if err != nil {
		return nil, nil, err
	}
	v, err := vault.Load(root)
	if err != nil {
		return nil, nil, err
	}
	e.v, e.g = v, graph.Build(v)
	return e.v, e.g, nil
}

func (e *Env) printf(format string, a ...any) { fmt.Fprintf(e.Out, format, a...) }

var commands []command

func init() {
	commands = []command{
		{"init", "[dir]", "cria um vault no diretório (padrão: atual)", cmdInit},
		{"new", "<título> [--tags a,b] [--dir pasta] [--body texto] [--edit]", "cria uma nota", cmdNew},
		{"attach", "<arquivo...> [--to nota] [--embed] [--dir attachments]", "copia arquivos para o vault e opcionalmente linka numa nota", cmdAttach},
		{"ls", "[--notes|--attachments] [--tag t]", "lista arquivos do vault", cmdLs},
		{"show", "<nome>", "imprime o conteúdo de uma nota ou anexo de texto", cmdShow},
		{"info", "<nome>", "metadados, tags e contagem de links", cmdInfo},
		{"open", "<nome>", "abre o arquivo no aplicativo padrão do sistema", cmdOpen},
		{"edit", "<nome>", "abre a nota no $EDITOR", cmdEdit},
		{"links", "<nome>", "links de saída (inclui quebrados)", cmdLinks},
		{"backlinks", "<nome>", "quem referencia o arquivo, com contexto", cmdBacklinks},
		{"search", "<termos...> [--from nota --depth N --dir out|in|both] [--tag t] [--limit N]", "busca textual, opcionalmente pela vizinhança no grafo", cmdSearch},
		{"context", "<nota> [--depth N] [--dir out|in|both]", "concatena o conteúdo de tudo que a nota referencia", cmdContext},
		{"graph", "[nota] [--depth N] [--dir ...] [--format tree|dot|mermaid|json]", "exibe o grafo do vault ou de uma vizinhança", cmdGraph},
		{"path", "<origem> <destino> [--dir out|in|both]", "menor caminho entre dois arquivos", cmdPath},
		{"orphans", "", "arquivos sem nenhum link", cmdOrphans},
		{"broken", "", "links que apontam para arquivos inexistentes", cmdBroken},
		{"tags", "", "lista tags e quantas notas usam cada uma", cmdTags},
		{"stats", "", "resumo do vault", cmdStats},
		{"append", "<nota> [--text texto]", "acrescenta texto ao fim da nota (sem --text, lê da entrada padrão)", cmdAppend},
		{"mcp", "", "inicia o servidor MCP via stdio (para Claude e outros clientes)", cmdMCP},
	}
}

// Run executa a CLI e devolve o código de saída.
func Run(args []string, stdout, stderr io.Writer) int {
	e := &Env{Out: stdout, Err: stderr}
	args = extractVaultFlag(args, &e.VaultFlag)

	if len(args) >= 2 && args[0] == "help" {
		args = []string{args[1], "--help"}
	}
	if len(args) == 0 || isHelp(args[0]) || args[0] == "help" {
		usage(stdout)
		return 0
	}
	if args[0] == "version" || args[0] == "--version" {
		fmt.Fprintln(stdout, "trama", Version)
		return 0
	}
	for _, c := range commands {
		if c.name == args[0] {
			if wantsHelp(args[1:]) {
				commandUsage(e, c)
				return 0
			}
			if err := c.run(e, args[1:]); err != nil {
				if errors.Is(err, flag.ErrHelp) {
					return 0
				}
				fmt.Fprintln(stderr, "erro:", err)
				return 1
			}
			return 0
		}
	}
	fmt.Fprintf(stderr, "comando desconhecido: %s\n\n", args[0])
	usage(stderr)
	return 2
}

func isHelp(a string) bool { return a == "-h" || a == "--help" || a == "-help" }

func wantsHelp(args []string) bool {
	for _, a := range args {
		if a == "--" {
			return false
		}
		if isHelp(a) {
			return true
		}
	}
	return false
}

// commandUsage mostra a ajuda de um comando sem executá-lo. Comandos com
// opções (as que aparecem como "--x" em args) também listam os padrões.
func commandUsage(e *Env, c command) {
	fmt.Fprintf(e.Out, "%s\n\nUso: trama %s %s\n", c.summary, c.name, c.args)
	if strings.Contains(c.args, "--") {
		e.Err = e.Out
		fmt.Fprintln(e.Out, "\nOpções:")
		c.run(e, []string{"--help"})
	}
}

func usage(w io.Writer) {
	fmt.Fprintln(w, "trama — notas Markdown tecidas por wiki links")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Uso: trama [--vault dir] <comando> [argumentos]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Comandos:")
	for _, c := range commands {
		fmt.Fprintf(w, "  %-10s %s\n", c.name, c.summary)
		if c.args != "" {
			fmt.Fprintf(w, "  %-10s   trama %s %s\n", "", c.name, c.args)
		}
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Ajuda de um comando: trama <comando> --help  ou  trama help <comando>")
	fmt.Fprintln(w, "O vault é encontrado por --vault, $TRAMA_VAULT ou subindo diretórios até achar .trama/.")
}

func extractVaultFlag(args []string, dst *string) []string {
	out := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--vault" || a == "-vault":
			if i+1 < len(args) {
				*dst = args[i+1]
				i++
			}
		case strings.HasPrefix(a, "--vault=") || strings.HasPrefix(a, "-vault="):
			*dst = a[strings.Index(a, "=")+1:]
		default:
			out = append(out, a)
		}
	}
	return out
}

// parseFlags permite flags antes, depois ou entre os argumentos posicionais.
func parseFlags(fs *flag.FlagSet, args []string) ([]string, error) {
	var flags, pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			pos = append(pos, args[i+1:]...)
			break
		}
		if len(a) < 2 || a[0] != '-' {
			pos = append(pos, a)
			continue
		}
		flags = append(flags, a)
		name := strings.TrimLeft(a, "-")
		if strings.Contains(name, "=") {
			continue
		}
		f := fs.Lookup(name)
		if f == nil {
			continue // fs.Parse reporta o erro
		}
		if bf, ok := f.Value.(interface{ IsBoolFlag() bool }); ok && bf.IsBoolFlag() {
			continue
		}
		if i+1 < len(args) {
			flags = append(flags, args[i+1])
			i++
		}
	}
	return pos, fs.Parse(flags)
}

func newFlagSet(e *Env, name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(e.Err)
	fs.Usage = fs.PrintDefaults
	return fs
}

func usageFor(name string) string {
	for _, c := range commands {
		if c.name == name {
			return c.args
		}
	}
	return ""
}

func needArgs(pos []string, n int, name string) error {
	if len(pos) < n {
		return fmt.Errorf("argumentos insuficientes\nUso: trama %s %s", name, usageFor(name))
	}
	return nil
}

func sortedKeys(m map[string]int) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if m[keys[i]] != m[keys[j]] {
			return m[keys[i]] > m[keys[j]]
		}
		return keys[i] < keys[j]
	})
	return keys
}

// Main é o ponto de entrada usado por cmd/trama.
func Main() {
	os.Exit(Run(os.Args[1:], os.Stdout, os.Stderr))
}
