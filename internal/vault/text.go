package vault

import (
	"os"
	"path/filepath"
	"strings"
)

// maxTextSize limita a leitura de anexos de texto.
const maxTextSize = 2 << 20

var textExts = map[string]bool{
	".txt": true, ".csv": true, ".tsv": true, ".json": true, ".yaml": true, ".yml": true,
	".toml": true, ".ini": true, ".xml": true, ".html": true, ".htm": true, ".log": true,
	".sql": true, ".go": true, ".py": true, ".js": true, ".ts": true, ".java": true,
	".c": true, ".h": true, ".cpp": true, ".rs": true, ".sh": true, ".ps1": true,
	".css": true, ".rb": true, ".php": true, ".kt": true, ".dart": true, ".org": true, ".rst": true,
}

// IsText diz se o arquivo pode ter seu conteúdo lido como texto.
func IsText(f *File) bool {
	return f.IsNote || textExts[strings.ToLower(filepath.Ext(f.Rel))]
}

// Text devolve o conteúdo textual do arquivo, quando houver.
func Text(f *File) (string, bool) {
	if f.IsNote {
		return f.Content, true
	}
	if !IsText(f) {
		return "", false
	}
	st, err := os.Stat(f.Abs)
	if err != nil || st.Size() > maxTextSize {
		return "", false
	}
	data, err := os.ReadFile(f.Abs)
	if err != nil {
		return "", false
	}
	return string(data), true
}
