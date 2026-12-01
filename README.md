# BingeDeck

Guias interativos de séries — linhas do tempo, mapas, personagens e cartas, com controle de spoilers. PT/EN.

Site: https://aquele-dinho.github.io/bingedeck/

## QR codes

[`qrcodes/`](qrcodes/) — `bingedeck.*` (página inicial) e `aneis-de-poder.*` (guia), em PNG e SVG.

## Guias

| Guia | Pasta |
|---|---|
| Os Anéis de Poder (T1–T3) | [`aneis-de-poder/`](aneis-de-poder/) |

## Estrutura

Cada guia é um único arquivo `index.html` autocontido na sua pasta (dados, CSS e JS embutidos).
A página inicial (`index.html` na raiz) lista os guias pela constante `GUIDES`.

Para adicionar um guia:

1. Crie `<slug>/index.html`.
2. Acrescente a entrada em `GUIDES` no `index.html` da raiz.
3. `git push` — o GitHub Pages publica em cerca de 1 minuto.

## CSS (Tailwind)

Os guias usam Tailwind pré-compilado, embutido em `<style id="tailwind">`.
Ao usar uma classe nova, gere o CSS de novo e cole o resultado nesse bloco:

```bash
npx tailwindcss@3.4.17 --content <slug>/index.html -o tailwind.min.css --minify
```

## Validação

Cada guia valida os próprios dados ao carregar. Erros aparecem num aviso vermelho no topo da página; detalhes no console.

---

Projeto de fã, sem vínculo com os estúdios.
