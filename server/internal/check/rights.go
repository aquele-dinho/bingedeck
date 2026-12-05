package check

import (
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// RightsOptions configura a verificação de direitos.
type RightsOptions struct {
	// ImageHosts são os endereços de onde imagens podem vir (além de caminhos relativos e data: SVG).
	ImageHosts []string
	// MaxQuoteWords é o tamanho a partir do qual um trecho entre aspas vira aviso de citação longa.
	MaxQuoteWords int
}

func DefaultRightsOptions() RightsOptions {
	return RightsOptions{ImageHosts: []string{"aquele-dinho.github.io", "bingedeck.tiodati.dev"}, MaxQuoteWords: 15}
}

var (
	rasterExt   = map[string]bool{".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".webp": true, ".avif": true, ".bmp": true, ".tif": true, ".tiff": true, ".heic": true, ".mp4": true, ".webm": true, ".mov": true}
	badNameRe   = regexp.MustCompile(`(?i)(logo|poster|p[oô]ster|still|cartaz|screenshot|screencap|frame_)`)
	rasterURIRe = regexp.MustCompile(`(?i)data:image/(png|jpe?g|gif|webp|avif|bmp)[^,]*,[A-Za-z0-9+/=%]{40,}`)
	imgSrcRe    = regexp.MustCompile(`(?i)<(?:img|source|image|use|link|meta|video|audio|iframe|embed)\b[^>]*?(?:src|href|xlink:href|content|poster)\s*=\s*["'](https?:)?//([^/"'?#\s]+)`)
	cssURLRe    = regexp.MustCompile(`(?i)url\(\s*["']?(?:https?:)?//([^/)"'?#\s]+)`)
	quoteRes    = []*regexp.Regexp{regexp.MustCompile(`“([^”]+)”`), regexp.MustCompile(`"([^"]+)"`), regexp.MustCompile(`«([^»]+)»`)}
	fontHosts   = map[string]bool{"fonts.googleapis.com": true, "fonts.gstatic.com": true}
	imageKeyRe  = regexp.MustCompile(`(?i)^(art|img|image|poster|logo|still|thumbnail|cover|photo)$`)
	imageURLRe  = regexp.MustCompile(`(?i)\.(png|jpe?g|gif|webp|avif|bmp|svg)(\?|$)`)
)

// Rights procura sinais de material protegido: imagens que não são SVG nosso, endereços de imagem
// de terceiros, nomes de arquivo de pôster/logo/cena, símbolos de marca e citações longas.
// É um filtro mecânico: o auditor de direitos (humano ou agente) ainda lê o resto.
func Rights(b *Bundle, opt RightsOptions) *Report {
	r := newReport("check-rights", b.ID)
	allowed := map[string]bool{}
	for _, h := range opt.ImageHosts {
		allowed[strings.ToLower(h)] = true
	}
	hostOK := func(h string) bool { return allowed[strings.ToLower(h)] }

	var textFiles []string
	_ = filepath.WalkDir(b.Dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(b.Dir, path)
		rel = filepath.ToSlash(rel)
		ext := strings.ToLower(filepath.Ext(path))
		switch {
		case rasterExt[ext]:
			r.errorf("raster", rel, "arquivo de imagem/vídeo (%s): a arte do guia é SVG original, sem fotos nem cenas", ext)
		case badNameRe.MatchString(d.Name()):
			r.errorf("name", rel, "o nome lembra pôster, logo ou cena do filme/série")
		}
		if ext == ".html" || ext == ".json" || ext == ".svg" || ext == ".js" || ext == ".css" {
			textFiles = append(textFiles, path)
		}
		return nil
	})

	for _, path := range textFiles {
		rel, _ := filepath.Rel(b.Dir, path)
		rel = filepath.ToSlash(rel)
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		s := string(raw)
		if m := rasterURIRe.FindString(s); m != "" {
			r.errorf("raster", rel, "imagem raster embutida (%s…): use SVG original", clip(m, 40))
		}
		for _, m := range imgSrcRe.FindAllStringSubmatch(s, -1) {
			host := m[2]
			tag := strings.ToLower(m[0])
			if strings.HasPrefix(tag, "<link") && !strings.Contains(tag, "icon") && !strings.Contains(tag, "image_src") {
				continue // stylesheet, canonical, preconnect: não são imagens
			}
			if strings.HasPrefix(tag, "<meta") && !strings.Contains(tag, "image") {
				continue
			}
			if !hostOK(host) {
				r.errorf("external-image", rel, "mídia de endereço externo não permitido: %s", host)
			}
		}
		for _, m := range cssURLRe.FindAllStringSubmatch(s, -1) {
			if !hostOK(m[1]) && !fontHosts[strings.ToLower(m[1])] {
				r.errorf("external-image", rel, "url() para endereço externo não permitido: %s", m[1])
			}
		}
	}

	// Dados: endereços de imagem, símbolos de marca, citações longas.
	for _, f := range []struct {
		name string
		v    any
	}{{"guide.json", b.Guide}, {"deck.json", b.Deck}} {
		walkStrings(f.v, "", func(path, key, s string) {
			where := f.name + " " + path
			if strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") {
				if u, err := url.Parse(s); err == nil && (imageKeyRe.MatchString(key) || imageURLRe.MatchString(u.Path)) && !hostOK(u.Hostname()) {
					r.errorf("external-image", where, "endereço de imagem de terceiros: %s", u.Hostname())
				}
			}
			if strings.ContainsAny(s, "™®©") {
				r.warnf("trademark", where, "símbolo de marca/direito autoral no texto: %q", clip(s, 60))
			}
			for _, re := range quoteRes {
				for _, m := range re.FindAllStringSubmatch(s, -1) {
					if n := len(strings.Fields(m[1])); n >= opt.MaxQuoteWords {
						r.warnf("quote", where, "trecho entre aspas com %d palavras (citação longa?): %q", n, clip(m[1], 60))
					}
				}
			}
		})
	}
	return r.finish()
}

func walkStrings(v any, path string, fn func(path, key, s string)) {
	var walk func(path, key string, v any)
	walk = func(path, key string, v any) {
		switch t := v.(type) {
		case string:
			fn(path, key, t)
		case map[string]any:
			for _, k := range sortedKeys(t) {
				walk(path+"."+k, k, t[k])
			}
		case []any:
			for i, x := range t {
				walk(fmt.Sprintf("%s[%d]", path, i), key, x)
			}
		}
	}
	walk(path, "", v)
}
