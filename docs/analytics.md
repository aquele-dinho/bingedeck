# Analytics do site (privacidade em primeiro lugar)

Parte "site" da issue #10. Métricas do jogo (`/metrics`) e alertas de disponibilidade ficam em outras partes da mesma issue.

## Decisão: Cloudflare Web Analytics

| Opção | Cookies / banner | Custo | Hospedagem | Por que não (ou sim) |
|---|---|---|---|---|
| **Cloudflare Web Analytics** | sem cookies, sem banner | grátis | nenhuma (o domínio já está na Cloudflare) | **escolhida**: zero infraestrutura, cobre os dois endereços |
| Umami / GoatCounter (self-hosted) | sem cookies | grátis | mais um container + banco no `~/Projects/infra` | mais peças para manter na máquina de casa; cai junto com ela |
| Plausible (nuvem) | sem cookies | pago | nenhuma | custo mensal para um projeto de fã |

**Trocas de privacidade aceitas**

- O beacon é carregado de `static.cloudflareinsights.com`, então a Cloudflare recebe o pedido (e o IP) do visitante. A Cloudflare declara que não usa cookies, `localStorage` nem impressão digital do navegador para essa contagem, e que não usa o IP para rastrear visitantes. Em `bingedeck.tiodati.dev` o tráfego já passa pela Cloudflare de qualquer forma; no espelho do GitHub Pages é um terceiro a mais.
- Sem eventos customizados: o Web Analytics só conta páginas. Ver o roteiro abaixo.
- Respeitamos Global Privacy Control e Do Not Track: com eles ligados, `analytics.js` nem carrega o beacon.

## O que mede

Por página (caminho): visitas e visualizações, site de origem (referrer), país, tipo de aparelho, navegador, sistema operacional e Core Web Vitals (tempo de carregamento). Dá para filtrar por host (`bingedeck.tiodati.dev` × `aquele-dinho.github.io`) e por caminho (`/`, `/aneis-de-poder/`, `/privacidade/`…).

Para medir os posts nas redes, use links com `?utm_source=x`, `?utm_source=linkedin`, `?utm_source=qr`: o caminho com a query aparece no painel. (Os QR codes atuais apontam para URLs sem `utm`; gerar novos é opcional.)

## Como funciona no código

- `site/assets/analytics.js` tem um mapa `host → token`. Token vazio = nada é carregado. Em `localhost` nunca carrega (o host não está no mapa).
- Incluído em `site/index.html`, `site/aneis-de-poder/index.html` e `site/privacidade/index.html`. Um guia novo deve incluir `<script src="../assets/analytics.js" defer></script>` e o link para `../privacidade/`.
- `spa: false`: o guia troca de aba e de idioma pelo `#fragmento`/`history.replaceState`; com SPA ligado isso viraria visitas falsas.
- O servidor não define Content-Security-Policy hoje. Se um dia definir, libere `script-src https://static.cloudflareinsights.com` e `connect-src https://cloudflareinsights.com`.

## Para ligar (passos no painel da Cloudflare)

O token não é segredo (vai no HTML), mas só o dono da conta consegue criá-lo.

1. Painel da Cloudflare → **Analytics & Logs → Web Analytics → Add a site**.
2. Hostname `bingedeck.tiodati.dev`. Como o domínio passa pela Cloudflare, o painel oferece a instalação automática; **escolha a instalação pelo snippet JS** (ou desligue a "automatic setup" depois em *Manage site*). Assim não há contagem dobrada e o comportamento é igual nos dois endereços.
3. Copie o `token` do snippet (`data-cf-beacon='{"token": "…"}'`) para `'bingedeck.tiodati.dev'` em `site/assets/analytics.js`.
4. Repita **Add a site** com o hostname `aquele-dinho.github.io` e cole o token na outra linha. (Se a Cloudflare aceitar o mesmo token para os dois hosts, pode repetir o mesmo valor; com dois sites os painéis ficam separados.)
5. `git push` para o `main`: o GitHub Pages publica, e o servidor de casa lê a pasta `site/` direto do repositório (`git pull` na máquina).
6. Confira: abra o site, veja no DevTools (aba Rede) um POST para `cloudflareinsights.com/cdn-cgi/rum`; os números aparecem no painel em alguns minutos.

## Roteiro (fora deste passo)

Os itens "opcionais" da issue (limite de spoiler, "Jogar online" aberto, convite copiado, entrada por código × link × QR, e qual aba do guia é usada) precisam de eventos customizados, que o Cloudflare Web Analytics não tem. Caminhos possíveis:

- contadores agregados no próprio servidor do jogo (junto do `/metrics`, parte 2 da issue), sem dados por jogador; ou
- trocar para Umami/GoatCounter, se os eventos de interface valerem um container a mais.
