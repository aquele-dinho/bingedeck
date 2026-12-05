# Protocolo do jogo online — v1

O navegador conversa com o servidor por **um WebSocket** em `/v1/ws`. Cada mensagem é um
objeto JSON com o campo `t` (tipo). O servidor conhece as regras e as cartas; o navegador
só desenha o que recebe e envia escolhas.

- **Endereço:** site e jogo ficam no mesmo servidor, `https://bingedeck.tiodati.dev`. O site
  lê o WebSocket em `site/game.json` (`wss://bingedeck.tiodati.dev/v1/ws`). Em `localhost` usa
  `ws://localhost:8080/v1/ws`, e `?server=wss://…` na URL troca o servidor para testes.
- **Origem:** só são aceitas páginas das origens configuradas (`BINGEDECK_ALLOWED_ORIGINS`).
- **Limites:** mensagens de até 4 KB; 5 mensagens por segundo por conexão (rajada de 10);
  16 conexões e 10 salas novas por minuto por IP; o servidor manda ping a cada 25 s.

## Entrar numa sala (primeira mensagem)

A primeira mensagem precisa chegar em até 15 s e ser uma destas:

| Mensagem | Quando |
|---|---|
| `{"t":"create","v":1,"guide":"aneis-de-poder","players":2,"name":"Ana"}` | Criar sala (2 a 4 jogadores). Quem cria fica no assento 0 |
| `{"t":"create","v":1,"guide":"aneis-de-poder","players":2,"name":"Ana","filter":{"groups":["faction:Elfos","faction:Anões"]}}` | O mesmo, mas a partida usa só as cartas desses grupos ([temas.md](temas.md)). `filter` é opcional: sem ele, o baralho inteiro, como antes |
| `{"t":"join","v":1,"code":"K7P3XQ9M","name":"Bia"}` | Entrar pelo código curto (link `/j/…`, QR code ou digitado) |
| `{"t":"join","v":1,"room":"<id>","secret":"<segredo>","name":"Bia"}` | Entrar pelo link longo (`#sala=<id>.<segredo>`, versão anterior) |
| `{"t":"resume","v":1,"room":"<id>","token":"<token>"}` | Voltar ao próprio assento (conexão caiu, página recarregada) |

A resposta é `joined`:

```json
{"t":"joined","room":"fmgxgghaze","code":"K7P3XQ9M","secret":"","seat":1,"token":"…","guide":"aneis-de-poder",
 "deck":{"id":"aneis-de-poder","version":"1.0.0","sha256":"3b91…"}}
```

- **Código de convite:** 8 caracteres sem os ambíguos `0 O 1 I L`, exibido como `K7P3-XQ9M`;
  maiúsculas, minúsculas, espaços e hífen tanto faz. Vale só no saguão: depois que a partida
  começa, entrar com ele responde `not_found`. Códigos inexistentes contam como tentativa
  errada: 20 a cada 10 minutos por IP, depois `rate_limited`.
- **Segredo (link longo):** só volta em `joined` para quem criou a sala ou entrou com ele; o
  servidor guarda apenas o hash.
- **Token:** pessoal, guardado no navegador (`localStorage`) por até 24 h. Também só o hash
  fica no servidor.
- **Baralho:** `sha256` permite ao site avisar se a versão do servidor for diferente da carregada.
  Numa sala com tema, `deck` continua sendo o do baralho inteiro (versão e `sha256` publicados); o servidor só distribui as cartas do tema.

## Rotas HTTP

| Rota | Resposta |
|---|---|
| `GET /j/{código}` (ou `/J/…`) | `302` para `/<guia>/#convite=<código>` enquanto a sala estiver no saguão com lugar livre; `404` se não existir, se a partida já começou ou se a sala encheu (sem distinguir os casos); `429` após muitas tentativas erradas |
| `GET /qr/{código}.svg` | QR code do link curto (`HTTPS://BINGEDECK.TIODATI.DEV/J/<CÓDIGO>`, em maiúsculas para um desenho menor). Não consulta as salas |
| `GET /healthz` | `{"ok":true,"rooms":N}` |
| `GET /…` | Arquivos do site (pasta `site/`), sem listagem de diretório nem arquivos ocultos |

`GET /metrics` (Prometheus) não fica nestas rotas públicas: é servido num endereço
separado (`BINGEDECK_METRICS_ADDR`). Veja [observabilidade.md](observabilidade.md).

## Durante a partida

| Mensagem do navegador | Efeito |
|---|---|
| `{"t":"choose","attr":"poder"}` | Quem tem a vez escolhe o atributo; a rodada é jogada |
| `{"t":"rematch"}` | Pede revanche (quando todos os conectados pedem, nova partida) |
| `{"t":"leave"}` | Sai: no saguão libera o lugar; na partida desconecta e deixa de contar como participante na hora (ainda pode voltar com `resume`) |

A cada mudança, cada jogador recebe o **seu** `state`:

```json
{"t":"state","you":1,
 "room":{"id":"fmgxgghaze","guide":"aneis-de-poder","players":2,"phase":"playing",
         "seats":[{"taken":true,"name":"Ana","connected":true},{"taken":true,"name":"Bia","connected":true}],
         "deadlineMs":1764645000000,"turnMs":30000},
 "game":{"seat":1,"round":3,"chooser":0,"yourTurn":false,"topCard":"tc_cirdan","counts":[15,13],"pot":0,
         "over":false,"lastRound":{"round":3,"chooser":1,"attribute":"resiliencia","outcome":"attribute",
         "winner":0,"potAfter":0,"played":[{"seat":0,"card":"tc_galadriel","value":96,"contender":true},
                                           {"seat":1,"card":"tc_poppy","value":88,"contender":true}]},
         "deckId":"aneis-de-poder","deckVersion":"1.0.0"},
 "rematch":[]}
```

- **Tema:** numa sala criada com `filter`, `room.theme` aparece em todo `state` (inclusive no saguão e no fim),
  igual para todos: `{"groups":["faction:Anões","faction:Elfos"],"cards":12,"specialDropped":true}`.
  `cards` é o tamanho do baralho da partida; `specialDropped` avisa que o Super Trunfo ficou de fora
  (ou sem carta que o vença) e a regra especial não vale. Sem filtro, `theme` não existe. O tema não muda
  durante a vida da sala. Detalhes em [temas.md](temas.md).
- **Fases:** `lobby` (esperando jogadores) → `playing` → `over` → (revanche) `playing`.
- **Motivo do fim:** na fase `over`, o `state` traz `"reason"`:
  - `finished` — a partida terminou pelas regras (um jogador ficou com todas as cartas,
    limite de rodadas ou empate final);
  - `forfeit` — só um jogador continuou participando e venceu por desistência (`winners` tem
    só ele);
  - `abandoned` — ninguém continuou participando; a partida termina sem vencedor (`winners`
    vazio).

  Fora da fase `over`, `reason` não aparece.
- **Resumo da partida:** na fase `over`, o `state` também traz `"summary"`, igual para todos
  os jogadores. O servidor calcula os números a partir das rodadas e os guarda só na memória
  da sala (some na revanche ou quando a sala fecha):

  ```json
  "summary":{"end":"finished","rounds":42,"durationMs":512000,"winners":[0],"ties":3,"biggestPot":4,
    "players":[{"seat":0,"cards":28,"roundsWon":25,"bestStreak":6,"favoriteAttr":"poder","favoriteTimes":11},
               {"seat":1,"cards":0,"roundsWon":14,"bestStreak":3,"favoriteAttr":"estrategia","favoriteTimes":7}],
    "mvp":{"card":"tc_galadriel","wins":7},
    "superTrunfo":{"card":"tc_sauron","played":4,"wins":3,"losses":1}}
  ```

  - `end`: `finished` (alguém ficou com todas as cartas), `round-limit` (limite de 200 rodadas:
    vence quem tem mais cartas), `forfeit` ou `abandoned` (como em `reason`).
  - `winners`: quem recebe o troféu. Um assento; vários num empate; `[]` sem vencedor.
  - `ties`: rodadas empatadas; `biggestPot`: maior monte de empate acumulado.
  - `players[]`, um por assento: `cards` no fim, `roundsWon`, `bestStreak` (maior sequência de
    rodadas vencidas) e `favoriteAttr` (o atributo que a pessoa mais escolheu, sem contar as
    escolhas automáticas do servidor; no empate, o primeiro na ordem do baralho; ausente se
    ela nunca escolheu).
  - `mvp`: a carta que venceu mais rodadas (no empate, a que chegou primeiro a esse número);
    ausente se nenhuma rodada teve vencedor.
  - `superTrunfo`: rodadas em que o Super Trunfo foi à mesa (`played`), vitórias sem disputa
    (`wins`) e derrotas para cartas com a letra da regra (`losses`); ausente se o baralho não
    tem Super Trunfo.

  O site guarda o último resumo na tela mesmo depois de receber `room_closed`.
- **Cartas escondidas:** `topCard` é só a carta do topo de quem recebe. A ordem dos montes
  nunca é enviada. As cartas jogadas aparecem em `lastRound` depois da rodada.
- **Resultado da rodada:** `outcome` é `attribute`, `super-trunfo`, `letter-beats` ou `tie`
  (veja `docs/regras.md`).
- **Prazo:** se quem tem a vez não escolher até `deadlineMs`, o servidor sorteia um atributo
  (30 s; 10 s se a pessoa estiver desconectada).
- **Quem ainda participa:** um jogador com cartas deixa de participar quando envia `leave`,
  quando fica desconectado por mais de 60 s (`BINGEDECK_GRACE`) ou quando, conectado, deixa
  3 vezes seguidas o servidor escolher por ele (`BINGEDECK_AUTO_PICKS`). Voltar com `resume`
  ou escolher um atributo faz a pessoa participar de novo.
- **Fim antecipado:** com menos de 2 participantes, a partida vai para `over` na hora: com um,
  ele vence (`forfeit`); com nenhum, sem vencedor (`abandoned`). Se o único que resta estiver
  desconectado dentro da tolerância, o servidor espera: se ele voltar, vence; se não, a partida
  é abandonada. A revanche continua possível se os jogadores voltarem.
- **Fim da sala:** a sala fecha após 5 min sem ninguém conectado ou 30 min sem jogadas. Jogadas
  automáticas do servidor não contam como jogadas.

## Erros

`{"t":"error","code":"…","message":"…"}` — `code` é estável; `message` é só para depuração.

| Código | Significado | Encerra a sessão? |
|---|---|---|
| `bad_request` | Mensagem inválida ou fora de ordem | na entrada, sim |
| `not_found` | Sala não existe ou já fechou | sim |
| `unauthorized` | Convite ou token inválido | sim |
| `full` | Sala cheia ou partida já começou | sim |
| `deck_unavailable` | Baralho do guia indisponível | sim |
| `deck_too_small` | O tema escolhido em `create` tem menos de 8 cartas | sim |
| `server_full` | Limite de salas atingido | sim |
| `unsupported_version` | Protocolo diferente; recarregar a página | sim |
| `room_closed` | Sala encerrada | sim |
| `rate_limited` | Mensagens rápidas demais | não |
| `not_your_turn`, `wrong_phase`, `game_over` | Ação fora de hora | não |
