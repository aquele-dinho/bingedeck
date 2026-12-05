# Regras do Super Trunfo — BingeDeck

Regras implementadas pelo motor do jogo (`server/internal/engine`). Valem para qualquer
baralho no formato `bingedeck-deck/v1`; o que muda de um baralho para outro (atributos,
cartas, regras especiais) vem do próprio `deck.json`.

## Preparação

- **Jogadores:** de 2 a 4.
- **Baralho:** o baralho inteiro do guia, ou, numa sala criada com tema, só as cartas dos grupos
  escolhidos (mínimo de 8 cartas; veja [temas.md](temas.md)). Se o Super Trunfo ou todas as cartas
  da letra que o vence ficarem de fora do tema, a regra do Super Trunfo não vale naquela partida.
- **Embaralhar:** o baralho é embaralhado a partir de uma semente. No servidor a semente é
  aleatória e secreta; nos testes é fixa, para a partida ser reproduzível.
- **Distribuir:** as cartas são distribuídas uma a uma, em ordem de assento, até acabarem.
  Se a divisão não for exata, os primeiros assentos ficam com uma carta a mais.
- **Primeira rodada:** quem escolhe o atributo é sorteado a partir da mesma semente.

## Rodada

1. Cada jogador ainda na partida mostra a carta do topo do próprio monte.
2. Quem tem a vez escolhe um atributo do baralho, por exemplo "Poder / Magia".
3. A rodada é decidida assim, nesta ordem:
   - **Super Trunfo:** se a carta Super Trunfo está na mesa e **nenhuma** carta com a letra
     indicada pela regra (no baralho dos Anéis, a letra **A**) está na mesa, o Super Trunfo
     vence, independentemente do atributo.
   - Se o Super Trunfo está na mesa **e** há cartas com essa letra, o Super Trunfo perde.
     Só as cartas com essa letra disputam a rodada, comparando o atributo escolhido.
   - **Sem Super Trunfo na mesa:** todas as cartas disputam, comparando o atributo
     escolhido. Vence o maior valor ou o menor, conforme `higherWins` do atributo.
4. **Vitória:** quem vence leva as cartas da mesa e as que estiverem no monte de empate, e
   as coloca embaixo do próprio monte nesta ordem: a própria carta, as dos outros jogadores
   em ordem de assento a partir do vencedor, e depois as do monte de empate. Quem venceu
   escolhe o atributo da próxima rodada.
5. **Empate** (dois ou mais com o melhor valor): todas as cartas da mesa vão para o monte
   de empate e quem escolheu escolhe de novo. Quem vencer a próxima rodada leva o monte.

## Eliminação e fim

- **Eliminação:** quem fica sem cartas sai da partida. Se quem tinha a vez sair num empate,
  a vez passa ao próximo jogador ativo, em ordem de assento.
- **Fim normal:** quando só resta um jogador com cartas, ele vence e leva o monte de empate.
- **Limite de rodadas** (padrão: 200): ao atingir o limite, vence quem tem mais cartas no
  monte (o monte de empate não conta). Se houver empate nesse critério, a partida termina
  empatada entre eles.
- **Todos sem cartas:** se um empate tirar as últimas cartas de todos, a partida termina
  empatada.

## Desistência e abandono (jogo online)

- **Quem participa:** um jogador com cartas deixa de participar quando sai da sala, quando fica
  desconectado por mais de 60 s (tempo para recarregar a página ou trocar de rede) ou quando
  deixa o tempo da vez acabar 3 vezes seguidas estando conectado. Jogar de novo ou reconectar
  faz a pessoa voltar a participar.
- **Vitória por desistência:** se só um jogador continua participando, ele vence na hora.
- **Partida abandonada:** se ninguém continua participando, a partida termina sem vencedor.
- Nos dois casos dá para pedir revanche se os jogadores voltarem à sala.

## O que cada jogador vê

- **Durante a rodada:** só a carta do topo do próprio monte, a quantidade de cartas de cada
  jogador e o tamanho do monte de empate.
- **Depois da rodada:** as cartas que foram para a mesa, o atributo escolhido e o resultado.
- **Nunca:** a ordem do próprio monte além do topo nem o monte dos outros jogadores.
