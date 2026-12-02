# BingeDeck

Guias interativos de séries — linhas do tempo, mapas, personagens e cartas, com controle de spoilers. PT/EN.
Em construção: Super Trunfo jogável, multiplayer online, com servidor próprio que conhece as regras.

Site: https://aquele-dinho.github.io/bingedeck/

## Estrutura

```
site/                      publicado no GitHub Pages (por Actions)
  index.html               página inicial (lê guides.json)
  guides.json              catálogo de guias — lido também pelo servidor do jogo
  schemas/                 JSON Schema de cada formato (catálogo, manifesto, guia, baralho)
  <guia>/
    index.html             interface do guia (sem dados)
    manifest.json          versão do guia + tamanho e sha256 de cada arquivo de dados
    data/guide.json        temporadas, eras, personagens, locais, eventos, rotas (+ traduções)
    data/deck.json         baralho do Super Trunfo (+ traduções)
server/                    Go: motor de regras, leitura de baralhos, comando bingedeck
docs/regras.md             regras do Super Trunfo implementadas pelo motor
qrcodes/                   QR codes da página inicial e do guia
```

## Guias

| Guia | Pasta | Jogável |
|---|---|---|
| Os Anéis de Poder (T1–T3) | [`site/aneis-de-poder/`](site/aneis-de-poder/) | sim |

## Rodar localmente

O guia carrega os dados por `fetch`, então precisa de um servidor (abrir o arquivo direto não funciona):

```bash
python3 -m http.server 8765 --directory site
```

Depois abra http://localhost:8765/.

## Editar dados ou adicionar um guia

1. Edite `site/<guia>/data/*.json` (ou crie a pasta de um guia novo seguindo os schemas).
2. Atualize os hashes do manifesto e valide tudo:

   ```bash
   cd server
   go run ./cmd/bingedeck manifest ../site/<guia>
   go run ./cmd/bingedeck validate -site ../site
   ```

3. Para um guia novo, acrescente a entrada em `site/guides.json` (`"playable": true` se tiver baralho).
4. `git push` — o GitHub Actions valida e publica. O servidor do jogo passa a aceitar o guia sem ser reiniciado.

Para checar o equilíbrio de um baralho, jogue milhares de partidas simuladas:

```bash
go run ./cmd/bingedeck simulate -site ../site -guide aneis-de-poder -players 2 -games 5000
```

## CSS (Tailwind)

Os guias usam Tailwind pré-compilado, embutido em `<style id="tailwind">`.
Ao usar uma classe nova, gere o CSS de novo e cole o resultado nesse bloco:

```bash
npx tailwindcss@3.4.17 --content site/<guia>/index.html -o tailwind.min.css --minify
```

## Validação

- **No push:** `bingedeck validate` confere catálogo, manifestos, hashes e baralhos (GitHub Actions).
- **No navegador:** cada guia valida as referências dos próprios dados ao carregar; erros aparecem num aviso vermelho no topo.

---

Projeto de fã, sem vínculo com os estúdios.
