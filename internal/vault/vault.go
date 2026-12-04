// Package vault representa um diretório de notas Markdown e anexos de
// qualquer formato, resolvendo os links entre eles.
package vault

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/nataferreiradev/trama/internal/wikilink"
)

// MarkerDir é o diretório que identifica a raiz de um vault.
const MarkerDir = ".trama"

// File é uma nota (.md) ou um anexo (qualquer outro formato).
type File struct {
	Rel     string // caminho relativo à raiz, com '/'
	Abs     string
	IsNote  bool
	Title   string
	Tags    []string
	Content string // apenas notas
	Links   []wikilink.Link
}

// Name é o nome curto usado em links: sem extensão para notas.
func (f *File) Name() string {
	base := path.Base(f.Rel)
	if f.IsNote {
		return strings.TrimSuffix(base, path.Ext(base))
	}
	return base
}

// Vault é o conjunto de arquivos indexados.
type Vault struct {
	Root  string
	Files []*File
	byRel map[string]*File
	byKey map[string][]*File
}

// Init cria a estrutura de um vault novo em dir.
func Init(dir string) error {
	if err := os.MkdirAll(filepath.Join(dir, MarkerDir), 0o755); err != nil {
		return err
	}
	return os.MkdirAll(filepath.Join(dir, "attachments"), 0o755)
}

// Find procura a raiz do vault: primeiro explicit, depois $TRAMA_VAULT,
// depois subindo a partir do diretório atual.
func Find(explicit string) (string, error) {
	if explicit == "" {
		explicit = os.Getenv("TRAMA_VAULT")
	}
	if explicit != "" {
		abs, err := filepath.Abs(explicit)
		if err != nil {
			return "", err
		}
		if _, err := os.Stat(filepath.Join(abs, MarkerDir)); err != nil {
			return "", fmt.Errorf("%s não é um vault trama (rode `trama init`)", abs)
		}
		return abs, nil
	}
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if st, err := os.Stat(filepath.Join(dir, MarkerDir)); err == nil && st.IsDir() {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("nenhum vault encontrado (rode `trama init` ou use --vault / TRAMA_VAULT)")
		}
		dir = parent
	}
}

// IsNotePath diz se o caminho é uma nota Markdown.
func IsNotePath(p string) bool {
	ext := strings.ToLower(filepath.Ext(p))
	return ext == ".md" || ext == ".markdown"
}

// Load lê e indexa todos os arquivos do vault.
func Load(root string) (*Vault, error) {
	v := &Vault{Root: root, byRel: map[string]*File{}, byKey: map[string][]*File{}}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		if d.IsDir() {
			if p != root && strings.HasPrefix(name, ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasPrefix(name, ".") {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		f := &File{Rel: filepath.ToSlash(rel), Abs: p, IsNote: IsNotePath(p)}
		if f.IsNote {
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			f.Content = string(data)
			f.Links = wikilink.Parse(f.Content)
			f.Title, f.Tags = parseMeta(f.Content, f.Name())
		} else {
			f.Title = f.Name()
		}
		v.add(f)
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(v.Files, func(i, j int) bool { return v.Files[i].Rel < v.Files[j].Rel })
	return v, nil
}

func (v *Vault) add(f *File) {
	v.Files = append(v.Files, f)
	v.byRel[strings.ToLower(f.Rel)] = f
	keys := []string{strings.ToLower(f.Rel), strings.ToLower(path.Base(f.Rel))}
	if f.IsNote {
		noExt := strings.TrimSuffix(f.Rel, path.Ext(f.Rel))
		keys = append(keys, strings.ToLower(noExt), strings.ToLower(path.Base(noExt)))
		if t := strings.ToLower(f.Title); t != "" {
			keys = append(keys, "title:"+t)
		}
	}
	seen := map[string]bool{}
	for _, k := range keys {
		if !seen[k] {
			seen[k] = true
			v.byKey[k] = append(v.byKey[k], f)
		}
	}
}

// Resolve encontra o arquivo apontado por target. from pode ser nil.
func (v *Vault) Resolve(target string, from *File) *File {
	t := strings.TrimSpace(filepath.ToSlash(target))
	t = strings.TrimPrefix(t, "./")
	if t == "" {
		return nil
	}
	// Caminho relativo ao arquivo de origem (links Markdown, ../pasta/x.pdf).
	if from != nil {
		rel := path.Clean(path.Join(path.Dir(from.Rel), t))
		if f := v.byRel[strings.ToLower(rel)]; f != nil {
			return f
		}
		if f := v.byRel[strings.ToLower(rel)+".md"]; f != nil {
			return f
		}
	}
	key := strings.ToLower(strings.TrimPrefix(path.Clean(t), "/"))
	cands := v.byKey[key]
	if len(cands) == 0 {
		cands = v.byKey["title:"+key]
	}
	if len(cands) == 0 {
		return nil
	}
	return pickClosest(cands, from)
}

// pickClosest desempata homônimos: mesmo diretório da origem, depois o caminho mais curto.
func pickClosest(cands []*File, from *File) *File {
	best := cands[0]
	score := func(f *File) (int, int) {
		same := 1
		if from != nil && path.Dir(f.Rel) == path.Dir(from.Rel) {
			same = 0
		}
		return same, strings.Count(f.Rel, "/")
	}
	bs, bd := score(best)
	for _, c := range cands[1:] {
		s, d := score(c)
		if s < bs || (s == bs && (d < bd || (d == bd && c.Rel < best.Rel))) {
			best, bs, bd = c, s, d
		}
	}
	return best
}

// MustResolve resolve um nome digitado pelo usuário ou retorna erro.
func (v *Vault) MustResolve(name string) (*File, error) {
	if f := v.Resolve(name, nil); f != nil {
		return f, nil
	}
	return nil, fmt.Errorf("nada encontrado para %q", name)
}

// Notes retorna apenas as notas.
func (v *Vault) Notes() []*File {
	var out []*File
	for _, f := range v.Files {
		if f.IsNote {
			out = append(out, f)
		}
	}
	return out
}

var (
	titleRe     = regexp.MustCompile(`(?m)^#[ \t]+(.+?)[ \t]*\r?$`)
	inlineTagRe = regexp.MustCompile(`(?:^|\s)#([\p{L}\p{N}_][\p{L}\p{N}_/-]*)`)
)

// parseMeta extrai título e tags do frontmatter YAML simples e do corpo.
func parseMeta(content, fallback string) (string, []string) {
	title := ""
	tagSet := map[string]bool{}
	body := content
	if fm, rest, ok := splitFrontmatter(content); ok {
		body = rest
		inTags := false
		for _, line := range strings.Split(fm, "\n") {
			trimmed := strings.TrimSpace(line)
			if inTags && strings.HasPrefix(trimmed, "- ") {
				addTag(tagSet, strings.TrimPrefix(trimmed, "- "))
				continue
			}
			inTags = false
			key, val, found := strings.Cut(trimmed, ":")
			if !found {
				continue
			}
			val = strings.TrimSpace(val)
			switch strings.ToLower(strings.TrimSpace(key)) {
			case "title":
				title = strings.Trim(val, `"'`)
			case "tags", "tag":
				if val == "" {
					inTags = true
					continue
				}
				val = strings.Trim(val, "[]")
				for _, t := range strings.Split(val, ",") {
					addTag(tagSet, t)
				}
			}
		}
	}
	if title == "" {
		if m := titleRe.FindStringSubmatch(body); m != nil {
			title = m[1]
		} else {
			title = fallback
		}
	}
	inFence := false
	for _, line := range strings.Split(body, "\n") {
		if t := strings.TrimSpace(line); strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence || strings.HasPrefix(strings.TrimSpace(line), "# ") {
			continue
		}
		for _, m := range inlineTagRe.FindAllStringSubmatch(line, -1) {
			addTag(tagSet, m[1])
		}
	}
	tags := make([]string, 0, len(tagSet))
	for t := range tagSet {
		tags = append(tags, t)
	}
	sort.Strings(tags)
	return title, tags
}

func addTag(set map[string]bool, t string) {
	t = strings.TrimPrefix(strings.Trim(strings.TrimSpace(t), `"'`), "#")
	if t != "" {
		set[strings.ToLower(t)] = true
	}
}

func splitFrontmatter(content string) (fm, rest string, ok bool) {
	c := strings.ReplaceAll(content, "\r\n", "\n")
	if !strings.HasPrefix(c, "---\n") {
		return "", content, false
	}
	end := strings.Index(c[4:], "\n---")
	if end < 0 {
		return "", content, false
	}
	fm = c[4 : 4+end]
	rest = c[4+end+4:]
	return fm, strings.TrimPrefix(rest, "\n"), true
}
