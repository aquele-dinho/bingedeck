# Observabilidade

Métricas e logs do servidor do jogo (issue #10, parte de observabilidade). As
análises do site ficam em `docs/analytics.md` (PR #14).

Regra geral: **só contagens e distribuições**. Nada de IPs, nomes, códigos de
convite, segredos ou tokens em métricas; nos logs, só o necessário para
depurar uma sala.

## `/metrics`

Formato de texto do Prometheus, servido **num endereço separado** do público:

| Variável | Efeito |
|---|---|
| `BINGEDECK_METRICS_ADDR` | Endereço de escuta, ex.: `:9090`. Vazio (padrão): desligado. |
| `BINGEDECK_METRICS_TOKEN` | Se definido, exige `Authorization: Bearer <token>`. |

Em casa (`server/compose.yml`) a porta `9090` fica só na rede Docker `proxy`:
não é publicada no host e o nginx-proxy só encaminha a `8080`, então o Cloudflare
Tunnel nunca chega nela. Um Prometheus no stack de `~/Projects/infra`, na mesma
rede, coleta assim:

```yaml
scrape_configs:
  - job_name: bingedeck
    static_configs:
      - targets: ["bingedeck:9090"]
    # Se BINGEDECK_METRICS_TOKEN estiver definido:
    # authorization: { credentials: "<token>" }
```

Para olhar na mão, de outro container da mesma rede:
`docker run --rm --network proxy curlimages/curl -s http://bingedeck:9090/metrics`.

Os contadores zeram quando o container reinicia (o Prometheus lida com isso em
`rate()`/`increase()`).

### Métricas

**Salas e partidas**

| Métrica | Tipo | Rótulos |
|---|---|---|
| `bingedeck_rooms_open` | gauge | |
| `bingedeck_rooms_created_total` | counter | `guide`, `players` (2–4) |
| `bingedeck_rooms_closed_total` | counter | `guide`, `phase` (`lobby`, `playing`, `over`) |
| `bingedeck_games_started_total` | counter | `guide`, `deck_version`, `rematch` (`true`/`false`) |
| `bingedeck_games_ended_total` | counter | `guide`, `reason` (`finished`, `forfeit`, `abandoned`) |
| `bingedeck_game_rounds` | histogram | `guide` |
| `bingedeck_game_duration_seconds` | histogram | `guide` |
| `bingedeck_auto_picks_total` | counter | `guide` |

`rooms_closed_total{phase="lobby"}` são salas em que a partida nunca começou
(convite não usado). Os motivos de fim são os mesmos de `state.reason`
(docs/protocolo.md).

**Conexões e protocolo**

| Métrica | Tipo | Rótulos |
|---|---|---|
| `bingedeck_ws_connections` | gauge | |
| `bingedeck_ws_connections_total` | counter | |
| `bingedeck_ws_messages_total` | counter | `type` (tipos do protocolo; o resto vira `unknown`) |
| `bingedeck_protocol_errors_total` | counter | `code` (códigos de erro do protocolo) |
| `bingedeck_rate_limited_total` | counter | `limit` (`connections`, `create`, `messages`, `invite_code`) |
| `bingedeck_invite_code_failures_total` | counter | |
| `bingedeck_send_queue_drops_total` | counter | |
| `bingedeck_round_latency_seconds` | histogram | |
| `bingedeck_deck_cache_total` | counter | `result` (`hit`, `miss`, `error`) |

`round_latency_seconds` mede, no servidor, do `choose` recebido até o `state` da
rodada entrar na fila de cada jogador (não inclui a rede). `deck_cache_total`
com `result="error"` são falhas ao carregar o baralho do site.

O rótulo `guide` só aparece depois que o baralho carrega, então só tem guias do
catálogo: um navegador não consegue criar séries novas mandando nomes
inventados.

### Consultas úteis

```promql
# Partidas por dia, por motivo
sum by (reason) (increase(bingedeck_games_ended_total[1d]))
# Fração de partidas abandonadas ou por desistência
sum(rate(bingedeck_games_ended_total{reason!="finished"}[1d])) / sum(rate(bingedeck_games_ended_total[1d]))
# Popularidade por guia
sum by (guide) (increase(bingedeck_games_started_total[7d]))
# p95 da latência da rodada
histogram_quantile(0.95, sum by (le) (rate(bingedeck_round_latency_seconds_bucket[5m])))
# Falhas ao carregar baralho (bom alerta)
increase(bingedeck_deck_cache_total{result="error"}[15m]) > 0
```

## Logs

JSON (`log/slog`) na saída padrão, com rodízio no Docker (3 × 10 MB, #11).

### Revisão dos campos

| Evento | Nível | Campos |
|---|---|---|
| `servidor no ar`, `métricas no ar`, `desligando` | info | `addr`, `fonte`, `token` (só se há token, nunca o valor) |
| `sala criada` | info | `room`, `guide`, `jogadores`, `deck` |
| `jogador entrou`, `jogador voltou` | info | `room`, `guide`, `assento` |
| `partida iniciada` | info | `room`, `guide`, `jogadores`, `deck`, `revanche` |
| `prazo esgotado, atributo sorteado` | info | `room`, `guide`, `assento`, `atributo` |
| `partida terminou` | info | `room`, `guide`, `motivo`, `rodadas`, `vencedores` (assentos), `duracao_s` |
| `sala encerrada` | info | `room`, `guide`, `motivo`, `fase` |
| `não foi possível iniciar a partida` | error | `room`, `guide`, `erro` |
| `baralho indisponível` | warn | `guide`, `erro` (ainda não há sala; os dois cortados) |
| `websocket recusado` | info | `origin` (cortado em 100 caracteres), `erro` |
| `mensagem`, `conexão encerrada` | debug | `room`, `guide`, `assento`, `t` / `erro` |

Conferido nesta revisão:

- **Sempre `room` e `guide`** em eventos de sala (o logger da sala já leva os dois;
  os logs de debug da conexão passaram a levar `guide` também).
- **Nunca segredos:** código de convite, segredo do link, token de retorno e
  nomes dos jogadores não aparecem em nenhum log. Jogadores aparecem só como
  número do assento.
- **IPs:** não são registrados. Os limites por IP (conexões, salas criadas,
  códigos errados) funcionam em memória e aparecem só como contagem em
  `bingedeck_rate_limited_total`. Se um dia for preciso investigar abuso, o
  caminho é um log `warn` pontual nesses limites, não IP em todo evento.
- **Texto vindo do navegador** (id de guia inválido, `Origin`) é cortado antes
  de ir para o log, para uma requisição não encher o arquivo.
- `partida terminou` ganhou `duracao_s`; `sala encerrada` ganhou `fase`;
  `partida iniciada` ganhou `revanche`.

## Fora deste PR

- Painel (Grafana) e alertas de erro: dependem do Prometheus no
  `~/Projects/infra`.
- Alerta de disponibilidade externo para `/healthz` (#10, parte c).
- Envio de logs para um lugar central (Loki) e tracing: opcionais.
