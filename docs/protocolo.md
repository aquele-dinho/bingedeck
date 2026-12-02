# Protocolo do jogo online — v1

O navegador conversa com o servidor por **um WebSocket** em `/v1/ws`. Cada mensagem é um
objeto JSON com o campo `t` (tipo). O servidor conhece as regras e as cartas; o navegador
só desenha o que recebe e envia escolhas.

- **Endereço:** o site lê o servidor em `site/game.json`
  (`wss://bingedeck.tiodati.dev/v1/ws`). Em `localhost` usa `ws://localhost:8080/v1/ws`, e
  `?server=wss://…` na URL troca o servidor para testes.
- **Origem:** só são aceitas páginas das origens configuradas (`BINGEDECK_ALLOWED_ORIGINS`).
- **Limites:** mensagens de até 4 KB; 5 mensagens por segundo por conexão (rajada de 10);
  16 conexões e 10 salas novas por minuto por IP; o servidor manda ping a cada 25 s.

## Entrar numa sala (primeira mensagem)

A primeira mensagem precisa chegar em até 15 s e ser uma destas:

| Mensagem | Quando |
|---|---|
| `{"t":"create","v":1,"guide":"aneis-de-poder","players":2,"name":"Ana"}` | Criar sala (2 a 4 jogadores). Quem cria fica no assento 0 |
| `{"t":"join","v":1,"room":"<id>","secret":"<segredo>","name":"Bia"}` | Entrar pelo convite |
| `{"t":"resume","v":1,"room":"<id>","token":"<token>"}` | Voltar ao próprio assento (conexão caiu, página recarregada) |

A resposta é `joined`:

```json
{"t":"joined","room":"fmgxgghaze","secret":"…","seat":1,"token":"…","guide":"aneis-de-poder",
 "deck":{"id":"aneis-de-poder","version":"1.0.0","sha256":"3b91…"}}
```

- **Convite:** o link é `…/aneis-de-poder/#sala=<id>.<segredo>`. O fragmento (`#…`) não é
  enviado ao servidor do site. O servidor do jogo guarda só o hash do segredo.
- **Token:** pessoal, guardado no navegador (`localStorage`) por até 24 h. Também só o hash
  fica no servidor.
- **Baralho:** `sha256` permite ao site avisar se a versão do servidor for diferente da carregada.

## Durante a partida

| Mensagem do navegador | Efeito |
|---|---|
| `{"t":"choose","attr":"poder"}` | Quem tem a vez escolhe o atributo; a rodada é jogada |
| `{"t":"rematch"}` | Pede revanche (quando todos os conectados pedem, nova partida) |
| `{"t":"leave"}` | Sai: no saguão libera o lugar; na partida equivale a desconectar |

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

- **Fases:** `lobby` (esperando jogadores) → `playing` → `over` → (revanche) `playing`.
- **Cartas escondidas:** `topCard` é só a carta do topo de quem recebe. A ordem dos montes
  nunca é enviada. As cartas jogadas aparecem em `lastRound` depois da rodada.
- **Resultado da rodada:** `outcome` é `attribute`, `super-trunfo`, `letter-beats` ou `tie`
  (veja `docs/regras.md`).
- **Prazo:** se quem tem a vez não escolher até `deadlineMs`, o servidor sorteia um atributo
  (30 s; 10 s se a pessoa estiver desconectada).
- **Fim da sala:** a sala fecha após 5 min sem ninguém conectado ou 30 min sem jogadas.

## Erros

`{"t":"error","code":"…","message":"…"}` — `code` é estável; `message` é só para depuração.

| Código | Significado | Encerra a sessão? |
|---|---|---|
| `bad_request` | Mensagem inválida ou fora de ordem | na entrada, sim |
| `not_found` | Sala não existe ou já fechou | sim |
| `unauthorized` | Convite ou token inválido | sim |
| `full` | Sala cheia ou partida já começou | sim |
| `deck_unavailable` | Baralho do guia indisponível | sim |
| `server_full` | Limite de salas atingido | sim |
| `unsupported_version` | Protocolo diferente; recarregar a página | sim |
| `room_closed` | Sala encerrada | sim |
| `rate_limited` | Mensagens rápidas demais | não |
| `not_your_turn`, `wrong_phase`, `game_over` | Ação fora de hora | não |
