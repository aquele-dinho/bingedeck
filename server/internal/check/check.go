package check

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/aquele-dinho/bingedeck/server/internal/deck"
)

// Manifest confere que manifest.json descreve os arquivos de dados como estão no disco.
func Manifest(b *Bundle) *Report {
	r := newReport("check-manifest", b.ID)
	raw, err := os.ReadFile(filepath.Join(b.Dir, "manifest.json"))
	if err != nil {
		r.errorf("manifest", "manifest.json", "não existe")
		return r.finish()
	}
	var m deck.Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		r.errorf("manifest", "manifest.json", "%v", err)
		return r.finish()
	}
	if m.ID != b.ID {
		r.errorf("manifest", "manifest.json", "id %q, esperado %q", m.ID, b.ID)
	}
	for _, f := range []struct {
		ref  deck.FileRef
		data []byte
	}{{m.Files.Guide, b.GuideRaw}, {m.Files.Deck, b.DeckRaw}} {
		if f.ref.SHA256 != deck.SHA256(f.data) || f.ref.Bytes != len(f.data) {
			r.errorf("manifest", "manifest.json "+f.ref.Path, "tamanho ou sha256 desatualizado: rode `bingedeck manifest site/%s`", b.ID)
		}
	}
	return r.finish()
}

// Options escolhe o que `bingedeck check` roda.
type Options struct {
	RevealsPath string
	Rights      RightsOptions
	Balance     BalanceOptions
	SkipBalance bool
}

func DefaultOptions() Options {
	return Options{Rights: DefaultRightsOptions(), Balance: DefaultBalanceOptions()}
}

// All roda todas as verificações de um guia, na ordem em que o agente deve corrigir
// (estrutura → spoilers → direitos → equilíbrio).
func All(b *Bundle, opt Options) []*Report {
	reports := []*Report{Manifest(b), Guide(b), Spoilers(b, opt.RevealsPath), Rights(b, opt.Rights)}
	if !opt.SkipBalance {
		reports = append(reports, Balance(b, opt.Balance))
	}
	return reports
}
