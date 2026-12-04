package server

import (
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path"
	"strings"
)

func init() {
	// A imagem distroless não tem /etc/mime.types: sem isto o manifesto do app (PWA)
	// sairia como application/octet-stream.
	_ = mime.AddExtensionType(".webmanifest", "application/manifest+json")
}

// staticSite serve a pasta do site (guias, JSON, imagens) no mesmo endereço do
// jogo. Regras de segurança:
//   - os.Root: nenhum caminho (nem symlink) escapa da pasta;
//   - sem listagem de diretório: pasta sem index.html responde 404;
//   - arquivos e pastas ocultos (".algo") nunca são servidos.
//
// Cache-Control: no-cache — o navegador (e a Cloudflare) sempre revalida com
// Last-Modified, então uma mudança no site aparece na hora, sem baixar de novo
// o que não mudou.
type staticSite struct {
	fsys fs.FS
	h    http.Handler
}

func newStaticSite(dir string) (*staticSite, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	fsys := root.FS()
	return &staticSite{fsys: fsys, h: http.FileServerFS(fsys)}, nil
}

func (s *staticSite) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p := path.Clean("/" + r.URL.Path)
	for _, part := range strings.Split(p, "/") {
		if strings.HasPrefix(part, ".") {
			http.NotFound(w, r)
			return
		}
	}
	name := strings.TrimPrefix(p, "/")
	if name == "" {
		name = "."
	}
	info, err := fs.Stat(s.fsys, name)
	if err != nil {
		// Inexistente ou fora da pasta (symlink que escapa): 404 nos dois casos,
		// sem revelar a diferença.
		http.NotFound(w, r)
		return
	}
	if info.IsDir() {
		if _, err := fs.Stat(s.fsys, path.Join(name, "index.html")); err != nil {
			http.NotFound(w, r) // sem listagem de diretório
			return
		}
	}
	w.Header().Set("Cache-Control", "no-cache")
	s.h.ServeHTTP(w, r)
}
