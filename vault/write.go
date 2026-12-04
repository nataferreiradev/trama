package vault

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var unsafeName = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]`)

// NoteOptions configura a criação de uma nota.
type NoteOptions struct {
	Dir  string // subpasta relativa à raiz
	Tags []string
	Body string
}

// CreateNote cria uma nota com frontmatter e devolve o caminho absoluto.
// Falha se o arquivo já existir ou se Dir sair da raiz do vault.
func CreateNote(root, title string, opts NoteOptions) (string, error) {
	title = strings.TrimSpace(title)
	name := strings.TrimSpace(unsafeName.ReplaceAllString(title, "-"))
	if name == "" {
		return "", fmt.Errorf("título vazio")
	}
	dir, err := Inside(root, opts.Dir)
	if err != nil {
		return "", err
	}
	p := filepath.Join(dir, name+".md")
	if _, err := os.Stat(p); err == nil {
		return "", fmt.Errorf("já existe: %s", p)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}

	var b strings.Builder
	b.WriteString("---\n")
	fmt.Fprintf(&b, "title: %s\n", title)
	fmt.Fprintf(&b, "created: %s\n", time.Now().Format(time.RFC3339))
	var tags []string
	for _, t := range opts.Tags {
		if t = strings.TrimSpace(t); t != "" {
			tags = append(tags, t)
		}
	}
	if len(tags) > 0 {
		fmt.Fprintf(&b, "tags: [%s]\n", strings.Join(tags, ", "))
	}
	b.WriteString("---\n\n")
	fmt.Fprintf(&b, "# %s\n\n", title)
	if opts.Body != "" {
		b.WriteString(opts.Body)
		b.WriteString("\n")
	}
	return p, os.WriteFile(p, []byte(b.String()), 0o644)
}

// Append acrescenta text ao fim da nota, garantindo quebras de linha.
func Append(f *File, text string) error {
	if !f.IsNote {
		return fmt.Errorf("%s não é uma nota", f.Rel)
	}
	if strings.TrimSpace(text) == "" {
		return fmt.Errorf("nada para acrescentar")
	}
	var b strings.Builder
	if !strings.HasSuffix(f.Content, "\n") {
		b.WriteString("\n")
	}
	b.WriteString(text)
	if !strings.HasSuffix(text, "\n") {
		b.WriteString("\n")
	}
	out, err := os.OpenFile(f.Abs, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := out.WriteString(b.String()); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// Save substitui o conteúdo de uma nota.
func Save(f *File, content string) error {
	if !f.IsNote {
		return fmt.Errorf("%s não é uma nota", f.Rel)
	}
	return os.WriteFile(f.Abs, []byte(content), 0o644)
}

// Inside junta rel à raiz e garante que o resultado não sai dela.
func Inside(root, rel string) (string, error) {
	p := filepath.Join(root, filepath.FromSlash(rel))
	r, err := filepath.Rel(root, p)
	if err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("caminho fora do vault: %s", rel)
	}
	return p, nil
}
