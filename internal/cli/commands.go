package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/nataferreiradev/trama/internal/graph"
	"github.com/nataferreiradev/trama/internal/search"
	"github.com/nataferreiradev/trama/internal/vault"
)

func cmdInit(e *Env, args []string) error {
	dir := "."
	if len(args) > 0 {
		dir = args[0]
	}
	if err := vault.Init(dir); err != nil {
		return err
	}
	abs, _ := filepath.Abs(dir)
	e.printf("vault criado em %s\n", abs)
	return nil
}

var unsafeName = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]`)

func cmdNew(e *Env, args []string) error {
	fs := newFlagSet(e, "new", usageFor("new"))
	tags := fs.String("tags", "", "tags separadas por vírgula")
	dir := fs.String("dir", "", "subpasta onde criar a nota")
	body := fs.String("body", "", "conteúdo inicial")
	edit := fs.Bool("edit", false, "abrir no $EDITOR após criar")
	pos, err := parseFlags(fs, args)
	if err != nil {
		return err
	}
	if err := needArgs(pos, 1, "new"); err != nil {
		return err
	}
	v, _, err := e.load()
	if err != nil {
		return err
	}
	title := strings.Join(pos, " ")
	name := strings.TrimSpace(unsafeName.ReplaceAllString(title, "-"))
	p := filepath.Join(v.Root, filepath.FromSlash(*dir), name+".md")
	if _, err := os.Stat(p); err == nil {
		return fmt.Errorf("já existe: %s", p)
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}

	var b strings.Builder
	b.WriteString("---\n")
	fmt.Fprintf(&b, "title: %s\n", title)
	fmt.Fprintf(&b, "created: %s\n", time.Now().Format(time.RFC3339))
	if *tags != "" {
		parts := strings.Split(*tags, ",")
		for i := range parts {
			parts[i] = strings.TrimSpace(parts[i])
		}
		fmt.Fprintf(&b, "tags: [%s]\n", strings.Join(parts, ", "))
	}
	b.WriteString("---\n\n")
	fmt.Fprintf(&b, "# %s\n\n", title)
	if *body != "" {
		b.WriteString(*body)
		b.WriteString("\n")
	}
	if err := os.WriteFile(p, []byte(b.String()), 0o644); err != nil {
		return err
	}
	rel, _ := filepath.Rel(v.Root, p)
	e.printf("%s\n", filepath.ToSlash(rel))
	if *edit {
		return openEditor(p)
	}
	return nil
}

func cmdAttach(e *Env, args []string) error {
	fs := newFlagSet(e, "attach", usageFor("attach"))
	to := fs.String("to", "", "nota onde adicionar o link")
	embed := fs.Bool("embed", false, "usar ![[...]] (embed) em vez de [[...]]")
	dir := fs.String("dir", "attachments", "pasta de destino dentro do vault")
	pos, err := parseFlags(fs, args)
	if err != nil {
		return err
	}
	if err := needArgs(pos, 1, "attach"); err != nil {
		return err
	}
	v, _, err := e.load()
	if err != nil {
		return err
	}
	var note *vault.File
	if *to != "" {
		if note, err = v.MustResolve(*to); err != nil {
			return err
		}
		if !note.IsNote {
			return fmt.Errorf("%s não é uma nota", note.Rel)
		}
	}
	destDir := filepath.Join(v.Root, filepath.FromSlash(*dir))
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return err
	}

	var links []string
	for _, src := range pos {
		dst := uniquePath(filepath.Join(destDir, filepath.Base(src)))
		if err := copyFile(src, dst); err != nil {
			return err
		}
		rel, _ := filepath.Rel(v.Root, dst)
		rel = filepath.ToSlash(rel)
		target := path.Base(rel)
		if v.Resolve(target, nil) != nil { // nome já usado por outro arquivo: link pelo caminho
			target = rel
		}
		prefix := ""
		if *embed {
			prefix = "!"
		}
		links = append(links, fmt.Sprintf("%s[[%s]]", prefix, target))
		e.printf("%s\n", rel)
	}

	if note != nil {
		var b strings.Builder
		if !strings.HasSuffix(note.Content, "\n") {
			b.WriteString("\n")
		}
		for _, l := range links {
			fmt.Fprintf(&b, "- %s\n", l)
		}
		f, err := os.OpenFile(note.Abs, os.O_APPEND|os.O_WRONLY, 0o644)
		if err != nil {
			return err
		}
		defer f.Close()
		if _, err := f.WriteString(b.String()); err != nil {
			return err
		}
		e.printf("linkado em %s\n", note.Rel)
	}
	return nil
}

func uniquePath(p string) string {
	if _, err := os.Stat(p); errors.Is(err, os.ErrNotExist) {
		return p
	}
	ext := filepath.Ext(p)
	base := strings.TrimSuffix(p, ext)
	for i := 1; ; i++ {
		c := fmt.Sprintf("%s-%d%s", base, i, ext)
		if _, err := os.Stat(c); errors.Is(err, os.ErrNotExist) {
			return c
		}
	}
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func cmdLs(e *Env, args []string) error {
	fs := newFlagSet(e, "ls", usageFor("ls"))
	notes := fs.Bool("notes", false, "apenas notas")
	atts := fs.Bool("attachments", false, "apenas anexos")
	tag := fs.String("tag", "", "filtrar por tag")
	if _, err := parseFlags(fs, args); err != nil {
		return err
	}
	v, _, err := e.load()
	if err != nil {
		return err
	}
	for _, f := range v.Files {
		if (*notes && !f.IsNote) || (*atts && f.IsNote) {
			continue
		}
		if *tag != "" && !containsTag(f.Tags, *tag) {
			continue
		}
		if f.IsNote && f.Title != f.Name() {
			e.printf("%s  (%s)\n", f.Rel, f.Title)
		} else {
			e.printf("%s\n", f.Rel)
		}
	}
	return nil
}

func containsTag(tags []string, tag string) bool {
	tag = strings.ToLower(strings.TrimPrefix(tag, "#"))
	for _, t := range tags {
		if t == tag || strings.HasPrefix(t, tag+"/") {
			return true
		}
	}
	return false
}

func resolveArg(e *Env, args []string, name string) (*vault.File, *graph.Graph, error) {
	if err := needArgs(args, 1, name); err != nil {
		return nil, nil, err
	}
	v, g, err := e.load()
	if err != nil {
		return nil, nil, err
	}
	f, err := v.MustResolve(strings.Join(args, " "))
	return f, g, err
}

func cmdShow(e *Env, args []string) error {
	f, _, err := resolveArg(e, args, "show")
	if err != nil {
		return err
	}
	text, ok := vault.Text(f)
	if !ok {
		return fmt.Errorf("%s é binário; use `trama open %s`", f.Rel, f.Name())
	}
	e.printf("%s", text)
	if !strings.HasSuffix(text, "\n") {
		e.printf("\n")
	}
	return nil
}

func cmdInfo(e *Env, args []string) error {
	f, g, err := resolveArg(e, args, "info")
	if err != nil {
		return err
	}
	kind := "anexo"
	if f.IsNote {
		kind = "nota"
	}
	e.printf("título:    %s\n", f.Title)
	e.printf("caminho:   %s\n", f.Rel)
	e.printf("tipo:      %s\n", kind)
	if st, err := os.Stat(f.Abs); err == nil {
		e.printf("tamanho:   %d bytes\n", st.Size())
		e.printf("alterado:  %s\n", st.ModTime().Format("2006-01-02 15:04"))
	}
	if len(f.Tags) > 0 {
		e.printf("tags:      #%s\n", strings.Join(f.Tags, " #"))
	}
	broken := 0
	for _, b := range g.Broken {
		if b.From == f {
			broken++
		}
	}
	e.printf("saída:     %d links (%d quebrados)\n", len(g.Out[f]), broken)
	e.printf("entrada:   %d backlinks\n", len(g.In[f]))
	return nil
}

func cmdOpen(e *Env, args []string) error {
	f, _, err := resolveArg(e, args, "open")
	if err != nil {
		return err
	}
	return openDefault(f.Abs)
}

func cmdEdit(e *Env, args []string) error {
	f, _, err := resolveArg(e, args, "edit")
	if err != nil {
		return err
	}
	return openEditor(f.Abs)
}

func openDefault(p string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", p)
	case "darwin":
		cmd = exec.Command("open", p)
	default:
		cmd = exec.Command("xdg-open", p)
	}
	return cmd.Start()
}

func openEditor(p string) error {
	ed := os.Getenv("VISUAL")
	if ed == "" {
		ed = os.Getenv("EDITOR")
	}
	if ed == "" {
		return openDefault(p)
	}
	parts := strings.Fields(ed)
	cmd := exec.Command(parts[0], append(parts[1:], p)...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

func cmdLinks(e *Env, args []string) error {
	f, g, err := resolveArg(e, args, "links")
	if err != nil {
		return err
	}
	for _, edge := range g.Out[f] {
		e.printf("→ %-40s linha %d%s\n", edge.To.Rel, edge.Link.Line, describeLink(edge.Link.Embed, edge.Link.Heading))
	}
	for _, b := range g.Broken {
		if b.From == f {
			e.printf("✗ %-40s linha %d (não encontrado)\n", b.Link.Target, b.Link.Line)
		}
	}
	return nil
}

func describeLink(embed bool, heading string) string {
	var parts []string
	if embed {
		parts = append(parts, "embed")
	}
	if heading != "" {
		parts = append(parts, "#"+heading)
	}
	if len(parts) == 0 {
		return ""
	}
	return " [" + strings.Join(parts, ", ") + "]"
}

func cmdBacklinks(e *Env, args []string) error {
	f, g, err := resolveArg(e, args, "backlinks")
	if err != nil {
		return err
	}
	for _, edge := range g.In[f] {
		e.printf("← %s:%d  %s\n", edge.From.Rel, edge.Link.Line, lineAt(edge.From.Content, edge.Link.Line))
	}
	return nil
}

func lineAt(content string, n int) string {
	lines := strings.Split(content, "\n")
	if n < 1 || n > len(lines) {
		return ""
	}
	return strings.TrimSpace(lines[n-1])
}

func cmdSearch(e *Env, args []string) error {
	fs := newFlagSet(e, "search", usageFor("search"))
	from := fs.String("from", "", "restringe a busca à vizinhança desta nota no grafo")
	depth := fs.Int("depth", 2, "saltos a partir de --from (-1 = ilimitado)")
	dirFlag := fs.String("dir", "both", "direção dos links: out, in ou both")
	tag := fs.String("tag", "", "filtrar por tag")
	atts := fs.Bool("attachments", true, "incluir anexos (conteúdo de texto e nome)")
	limit := fs.Int("limit", 20, "máximo de resultados")
	hits := fs.Int("hits", 3, "linhas de contexto por resultado")
	pos, err := parseFlags(fs, args)
	if err != nil {
		return err
	}
	if len(pos) == 0 && *tag == "" && *from == "" {
		return needArgs(pos, 1, "search")
	}
	dir, ok := graph.ParseDirection(*dirFlag)
	if !ok {
		return fmt.Errorf("--dir inválido: %s", *dirFlag)
	}
	v, g, err := e.load()
	if err != nil {
		return err
	}
	opts := search.Options{Terms: pos, Tag: *tag, Attachments: *atts, MaxHits: *hits}
	if *from != "" {
		start, err := v.MustResolve(*from)
		if err != nil {
			return err
		}
		opts.Scope = g.Neighborhood(start, *depth, dir)
	}
	results := search.Run(v, opts)
	if len(results) == 0 {
		e.printf("nenhum resultado\n")
		return nil
	}
	if *limit > 0 && len(results) > *limit {
		results = results[:*limit]
	}
	for _, r := range results {
		head := r.File.Rel
		if r.File.IsNote && r.File.Title != r.File.Name() {
			head += "  \"" + r.File.Title + "\""
		}
		if r.Distance >= 0 {
			head += fmt.Sprintf("  [distância %d]", r.Distance)
		}
		e.printf("%s\n", head)
		for _, h := range r.Hits {
			e.printf("  %4d: %s\n", h.Line, truncate(h.Text, 120))
		}
	}
	return nil
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

func cmdContext(e *Env, args []string) error {
	fs := newFlagSet(e, "context", usageFor("context"))
	depth := fs.Int("depth", 1, "saltos a partir da nota (-1 = ilimitado)")
	dirFlag := fs.String("dir", "out", "direção dos links: out, in ou both")
	pos, err := parseFlags(fs, args)
	if err != nil {
		return err
	}
	dir, ok := graph.ParseDirection(*dirFlag)
	if !ok {
		return fmt.Errorf("--dir inválido: %s", *dirFlag)
	}
	start, g, err := resolveArg(e, pos, "context")
	if err != nil {
		return err
	}
	dist := g.Neighborhood(start, *depth, dir)
	for i, f := range graph.Ordered(dist) {
		if i > 0 {
			e.printf("\n")
		}
		text, ok := vault.Text(f)
		if !ok {
			e.printf("===== %s (distância %d, binário: %s) =====\n", f.Rel, dist[f], f.Abs)
			continue
		}
		e.printf("===== %s (distância %d) =====\n%s", f.Rel, dist[f], text)
		if !strings.HasSuffix(text, "\n") {
			e.printf("\n")
		}
	}
	return nil
}

func cmdPath(e *Env, args []string) error {
	fs := newFlagSet(e, "path", usageFor("path"))
	dirFlag := fs.String("dir", "both", "direção dos links: out, in ou both")
	pos, err := parseFlags(fs, args)
	if err != nil {
		return err
	}
	if err := needArgs(pos, 2, "path"); err != nil {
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
	a, err := v.MustResolve(pos[0])
	if err != nil {
		return err
	}
	b, err := v.MustResolve(pos[1])
	if err != nil {
		return err
	}
	p := g.ShortestPath(a, b, dir)
	if p == nil {
		e.printf("sem caminho entre %s e %s\n", a.Rel, b.Rel)
		return nil
	}
	for i, f := range p {
		if i > 0 {
			e.printf(" %s ", arrow(g, p[i-1], f))
		}
		e.printf("%s", f.Name())
	}
	e.printf("\n")
	return nil
}

// arrow indica o sentido do link entre dois arquivos vizinhos.
func arrow(g *graph.Graph, a, b *vault.File) string {
	for _, edge := range g.Out[a] {
		if edge.To == b {
			return "→"
		}
	}
	return "←"
}

func cmdOrphans(e *Env, args []string) error {
	_, g, err := e.load()
	if err != nil {
		return err
	}
	for _, f := range g.Orphans() {
		e.printf("%s\n", f.Rel)
	}
	return nil
}

func cmdBroken(e *Env, args []string) error {
	_, g, err := e.load()
	if err != nil {
		return err
	}
	for _, b := range g.Broken {
		e.printf("%s:%d  [[%s]]\n", b.From.Rel, b.Link.Line, b.Link.Target)
	}
	if len(g.Broken) > 0 {
		return fmt.Errorf("%d link(s) quebrado(s)", len(g.Broken))
	}
	return nil
}

func cmdTags(e *Env, args []string) error {
	v, _, err := e.load()
	if err != nil {
		return err
	}
	counts := map[string]int{}
	for _, f := range v.Files {
		for _, t := range f.Tags {
			counts[t]++
		}
	}
	for _, t := range sortedKeys(counts) {
		e.printf("%4d  #%s\n", counts[t], t)
	}
	return nil
}

func cmdStats(e *Env, args []string) error {
	v, g, err := e.load()
	if err != nil {
		return err
	}
	edges := 0
	for _, es := range g.Out {
		edges += len(es)
	}
	notes := len(v.Notes())
	e.printf("vault:      %s\n", v.Root)
	e.printf("notas:      %d\n", notes)
	e.printf("anexos:     %d\n", len(v.Files)-notes)
	e.printf("links:      %d\n", edges)
	e.printf("quebrados:  %d\n", len(g.Broken))
	e.printf("órfãos:     %d\n", len(g.Orphans()))
	return nil
}
