# Planejamento — guia Star Wars (filmes)

Pesquisa e plano do segundo guia do BingeDeck (issue #9). Nada aqui está publicado no site:
o rascunho do baralho fica em [`docs/star-wars-filmes/deck.json`](star-wars-filmes/deck.json)
até o guia ser construído.

Cada decisão em aberto tem uma **proposta padrão** (usada no rascunho) e entra na lista
[Perguntas para confirmar](#perguntas-para-confirmar) no fim do documento.

---

## 1. Escopo

### Filmes

| Id | Filme | Lançamento | Ordem no universo |
|---|---|---|---|
| `ep1` | Episódio I — A Ameaça Fantasma | 1999 (4º) | 1 |
| `ep2` | Episódio II — Ataque dos Clones | 2002 (5º) | 2 |
| `ep3` | Episódio III — A Vingança dos Sith | 2005 (6º) | 3 |
| `solo` | Han Solo: Uma História Star Wars | 2018 (10º) | 4 |
| `rogue-one` | Rogue One: Uma História Star Wars | 2016 (8º) | 5 |
| `ep4` | Episódio IV — Uma Nova Esperança | 1977 (1º) | 6 |
| `ep5` | Episódio V — O Império Contra-Ataca | 1980 (2º) | 7 |
| `ep6` | Episódio VI — O Retorno de Jedi | 1983 (3º) | 8 |
| `ep7` | Episódio VII — O Despertar da Força | 2015 (7º) | 9 |
| `ep8` | Episódio VIII — Os Últimos Jedi | 2017 (9º) | 10 |
| `ep9` | Episódio IX — A Ascensão Skywalker | 2019 (11º) | 11 |

**Proposta:** os 9 episódios **mais** *Rogue One* e *Solo* (11 filmes em live action).
*Rogue One* liga diretamente ao IV e dá personagens fortes para o baralho (Jyn, Chirrut, K-2SO);
*Solo* tem peso menor, mas é barato incluir (3 a 4 eventos) e explica Han, Lando e Chewbacca.

**Fora:** o filme animado *The Clone Wars* (2008), que é o piloto da série, e todas as séries
(*The Mandalorian*, *Andor*, *Ahsoka*…). Ficam para guias próprios.

### Spoilers

A unidade de spoiler passa a ser o **filme** (no guia atual é temporada/episódio).

**Proposta:** o leitor escolhe a ordem, com **lançamento (IV → IX)** como padrão.

- Quem vê pela primeira vez quase sempre segue o lançamento, e é nessa ordem que as grandes
  revelações funcionam (a identidade de Vader no V, por exemplo).
- O controle vira "**Filmes assistidos**": um seletor de ordem (Lançamento / Universo) e um
  controle "assisti até…" que marca os filmes em sequência. Por baixo, o filtro é um
  **conjunto de filmes vistos**, não um limite numérico; assim as duas ordens usam a mesma regra
  e quem pulou *Solo* pode desmarcar só ele.
- Um item (evento, personagem, carta, trecho de rota) aparece se o filme dele está no conjunto.
- Revelações de identidade precisam de cuidado extra, porque o próprio nome já é spoiler:

  | Revelação | Filme | Como tratar |
  |---|---|---|
  | Vader é o pai de Luke / é Anakin | V | Cartas Anakin e Vader separadas; o texto de Vader não cita Anakin antes do V |
  | Leia é irmã de Luke | VI | Texto de arco travado até o VI |
  | Kylo Ren é Ben Solo | VII | Nome "Kylo Ren"; "Ben" só no texto de arco |
  | Palpatine é Darth Sidious | I–III (óbvio no VI pela ordem de lançamento) | Carta "Palpatine", epíteto neutro |
  | Origem de Rey e de Snoke | IX | Fora de qualquer texto curto |

- No jogo online o baralho é mostrado inteiro. **Proposta:** aceitar isso e avisar no saguão
  ("contém personagens de todos os 11 filmes"); os textos curtos das cartas já evitam as
  revelações acima. Um baralho filtrado por filme fica como ideia futura (ver §5).

---

## 2. Modelo de dados (`bingedeck-guide/v1`)

O formato atual cabe sem mudanças de schema; só muda o significado de alguns campos.

| Campo v1 | Guia atual | Star Wars |
|---|---|---|
| `seasons` | Prólogo, T1, T2, T3 | Trilogias: `prequel` (I–III), `anthology` (Solo, Rogue One), `original` (IV–VI), `sequel` (VII–IX) |
| `eras` (colunas) | Blocos de episódios | Um filme por coluna (11 colunas); `sub` com o ano de lançamento |
| `events[].season` / `eraCol` | Temporada / bloco | Trilogia / coluna do filme |
| `events[].episode` | "T1 Ep.3" | Id do filme (`ep5`) — campo livre, usado pelo filtro de spoilers |
| `characters[].t2Status` / `latestStatus` | Status por temporada | `status` por filme: `{ "ep4": "…", "ep6": "…" }` (o guia mostra o do último filme visto) |
| `routes` | Rota no mapa da Terra-média | Rota entre planetas, com o filme de cada trecho |

A ordem dos eventos (`order`) segue o **universo**; a visão por lançamento só filtra, não
reordena a rede. Os campos novos (`episode` como id de filme, `status` por filme) são de
apresentação, que o schema já deixa livres.

### Tamanho

O guia atual tem 28 eventos, 16 personagens e 15 locais. Com 11 filmes, a proposta é:

- **Eventos:** ~44 (4 por filme; 3 em *Solo*, 5 no IV, V e VI). A rede fica legível com
  as colunas por filme e o filtro de trilogia ligado por padrão em telas pequenas.
- **Personagens:** ~20 (os 28 do baralho menos droides, criaturas e figuras de um filme só,
  que aparecem nos eventos mas não têm arco próprio).
- **Locais:** ~18 planetas (lista abaixo).

### Mapa da galáxia

Mapa estilizado desenhado do zero (sem copiar mapas oficiais), no mesmo `viewBox` de
1100 × 640. Anéis concêntricos das regiões, do centro para fora: Núcleo Profundo, Mundos do
Núcleo, Colônias, Borda Interior, Região de Expansão, Borda Média, Borda Exterior, e as
Regiões Desconhecidas como uma faixa escura a oeste. O centro fica em (600, 330).

| Id | Planeta | Região | x | y | Filmes |
|---|---|---|---|---|---|
| `coruscant` | Coruscant | Núcleo | 585 | 300 | I II III IX |
| `corellia` | Corellia | Núcleo | 640 | 280 | Solo |
| `alderaan` | Alderaan | Núcleo | 625 | 355 | III IV |
| `naboo` | Naboo | Borda Média | 760 | 470 | I II III |
| `kashyyyk` | Kashyyyk | Borda Média | 470 | 420 | III |
| `bespin` | Bespin | Borda Exterior | 850 | 520 | V |
| `tatooine` | Tatooine | Borda Exterior | 820 | 560 | I II III IV VI |
| `geonosis` | Geonosis | Borda Exterior | 860 | 555 | II |
| `mustafar` | Mustafar | Borda Exterior | 790 | 600 | III |
| `kamino` | Kamino | Borda Exterior | 900 | 300 | II |
| `hoth` | Hoth | Borda Exterior | 905 | 140 | V |
| `dagobah` | Dagobah | Borda Exterior | 900 | 490 | V VI |
| `endor` | Endor (lua) | Borda Exterior | 960 | 210 | VI |
| `yavin` | Yavin 4 | Borda Exterior | 960 | 360 | IV |
| `scarif` | Scarif | Borda Exterior | 960 | 585 | Rogue One |
| `jedha` | Jedha | Borda Média | 700 | 180 | Rogue One |
| `jakku` | Jakku | Borda Interior (oeste) | 300 | 470 | VII IX |
| `takodana` | Takodana | Borda Média | 380 | 330 | VII |
| `ahchto` | Ahch-To | Regiões Desconhecidas | 110 | 240 | VII VIII |
| `crait` | Crait | Borda Exterior | 960 | 470 | VIII |
| `exegol` | Exegol | Regiões Desconhecidas | 70 | 400 | IX |
| `starkiller` | Base Starkiller | Regiões Desconhecidas | 170 | 140 | VII |

As posições são aproximadas e só precisam ser coerentes entre si (planetas da Borda Exterior
longe do centro, Regiões Desconhecidas a oeste). O mapa pode ganhar um filtro "trilogia" para
não ficar poluído; 22 pontos é mais do que os 15 atuais, então vale cortar Takodana, Kashyyyk
ou Corellia se ficar cheio.

### Rotas de personagens

Mesma ideia do tour do mapa atual, agora com o filme de cada trecho. Exemplos:

- **Luke:** Tatooine → Yavin 4 → Hoth → Dagobah → Bespin → Tatooine → Endor → Ahch-To → Crait (projeção)
- **Anakin / Vader:** Tatooine → Naboo → Coruscant → Geonosis → Coruscant → Mustafar → … → Hoth → Bespin → Endor
- **Rey:** Jakku → Takodana → Ahch-To → Crait → Exegol
- **Han:** Corellia → Tatooine → Yavin 4 → Hoth → Bespin → Endor → Starkiller (VII)

---

## 3. Baralho (`bingedeck-deck/v1`)

Rascunho completo em [`docs/star-wars-filmes/deck.json`](star-wars-filmes/deck.json):
28 cartas, grupos 1–7 × A–D, PT/EN. É um rascunho para discutir; os números e os textos
devem mudar.

### Facções (molduras)

| Facção | Cor de destaque | Cartas |
|---|---|---|
| Jedi | azul | Luke, Yoda, Obi-Wan, Qui-Gon, Rey, Mace Windu, Anakin |
| Sith & Separatistas | vermelho | Vader, Palpatine, Dookan, Maul |
| Rebelião & Resistência | laranja | Chirrut, Leia, Padmé, Finn, Jyn, Poe |
| Império & Primeira Ordem | cinza | Kylo Ren, Tarkin, Snoke, Hux |
| Contrabandistas & Caçadores | âmbar | Han, Lando, Boba Fett |
| Droides & Criaturas | ciano | Chewbacca, R2-D2, C-3PO, K-2SO |

Seis facções cabem no modelo atual (o `factions` é livre). Como no baralho dos Anéis, os
grupos numéricos não precisam coincidir com a facção.

### Grupos

| Grupo | A | B | C | D |
|---|---|---|---|---|
| 1 | Luke Skywalker | Yoda | Obi-Wan Kenobi | Qui-Gon Jinn |
| 2 | Rey | Mace Windu | Anakin Skywalker | Chirrut Îmwe |
| 3 | Darth Vader | **Palpatine** (Super Trunfo) | Conde Dookan | Darth Maul |
| 4 | Kylo Ren | Grão-Moff Tarkin | Snoke | General Hux |
| 5 | Leia Organa | Padmé Amidala | Finn | Jyn Erso |
| 6 | Han Solo | Lando Calrissian | Boba Fett | Poe Dameron |
| 7 | Chewbacca | R2-D2 | C-3PO | K-2SO |

### Atributos

Força, Combate, Pilotagem, Estratégia, Influência — todos "maior vence".

- **Força** substitui "Poder / Magia". Quem não é sensível à Força recebe valores baixos e
  diferentes entre si (0–7), para não gerar empates em série.
- **Pilotagem** é o atributo novo e dá chance a quem perde em Força (Han, Poe, Lando, Anakin).
- **"Menor vence":** proposta de **não** usar no primeiro baralho. Um candidato natural seria
  um atributo como "Recompensa pela cabeça" ou "Altura", mas isso muda a estratégia de quem já
  joga o baralho dos Anéis. Fica como pergunta.

### Super Trunfo

**Palpatine (3B)**, que perde para as cartas com a letra **A**: Luke, Rey, Vader, Kylo Ren,
Leia, Han e Chewbacca. A leitura temática: quem derruba Palpatine nos filmes (Vader no VI,
Rey e Ben no IX) e o núcleo rebelde que o enfrenta.

### Temas (issue #33)

As seis facções já viram grupos de tema sem declarar nada (`docs/temas.md`). Ao montar o baralho final (#22), diga em `groups[]` quais facções combinam (por exemplo Jedi com Sith & Separatistas e com Rebelião & Resistência) e, se fizer sentido, grupos extras por `tags` (droides, wookiees). Todo tema precisa de 8 cartas ou mais, e os rótulos não podem ser spoiler de nenhum filme.

### Equilíbrio (`bingedeck simulate`)

O rascunho foi validado e simulado num site temporário (5000 partidas, estratégia `smart`,
semente 42), comparado com o baralho dos Anéis:

| Baralho | Jogadores | Rodadas (média) | Limite de 200 rodadas | Mais vence |
|---|---|---|---|---|
| Star Wars (rascunho) | 2 | 65,5 | 135 (2,7%) | Vader, Palpatine, Anakin, Leia, Yoda |
| Star Wars (rascunho) | 3 | 66,4 | 176 (3,5%) | igual |
| Star Wars (rascunho) | 4 | 64,3 | 146 (2,9%) | igual |
| Anéis de Poder | 2 | 69,1 | 178 (3,6%) | Galadriel, Sauron, Gil-galad, Gandalf, Elendil |
| Anéis de Poder | 4 | 68,8 | 203 (4,1%) | igual |

A duração e a vantagem por assento estão no mesmo patamar do baralho atual. Vader vence mais
rodadas que o próprio Super Trunfo; se isso incomodar, basta tirar 2–3 pontos dos atributos
dele na versão final.

Para repetir: copie o `deck.json` para `site/<guia>/data/`, crie um `guide.json` mínimo e o
manifesto, aponte um `guides.json` para ele e rode

```bash
go run ./cmd/bingedeck validate -site <pasta>
go run ./cmd/bingedeck simulate -site <pasta> -guide star-wars-filmes -players 2 -games 5000
```

### Precisa de formato novo?

Não. 7 grupos × 4 letras, 6 facções, 5 atributos e um Super Trunfo cabem no `v1`. Os campos
novos das cartas (`films`, `bio`) são de apresentação, que o schema já deixa livres. Um `v2`
só seria necessário para um baralho filtrado por filme no jogo online (ver §5).

---

## 4. Arte e direitos

Mantém a abordagem atual:

- Cenas em SVG e brasões desenhados para o guia; **nada de imagens dos filmes, pôsteres ou
  logos** (incluindo o logotipo amarelo e a fonte dele).
- Descrições curtas com palavras nossas; nada de citações longas dos filmes.
- Rodapé: projeto de fã, sem vínculo com a Lucasfilm ou a Disney.
- Nomes de atores entram como informação factual, como no guia atual.

### Cenas SVG novas

O renderizador atual tem `sea`, `harbor`, `mountains`, `forest`, `forge`, `volcano`,
`desert`, `halls`, `night`, `meadow` e `city`. Reaproveitáveis: `desert` (com dois sóis como
variação), `forest` (Endor, Kashyyyk), `volcano` (Mustafar), `sea` (Scarif), `meadow` (Naboo),
`city` (Coruscant à noite, com mais torres). Novas:

| Cena | Uso | Descrição |
|---|---|---|
| `space` | Vader, Tarkin, Snoke, Han, Poe | Campo de estrelas, planeta no horizonte, silhuetas de naves genéricas |
| `ice` | Hoth, Starkiller, Kylo, Finn, Hux | Planície branca, céu frio, cristas de gelo |
| `swamp` | Dagobah, Yoda | Neblina verde, raízes e água parada |
| `clouds` | Bespin, Lando | Mar de nuvens ao pôr do sol, plataformas flutuantes |
| `rain` | Kamino, Boba Fett | Oceano sob chuva, estruturas sobre pilares |
| `salt` | Crait (opcional) | Chão branco com rastros vermelhos |
| `island` | Ahch-To (opcional) | Ilhas rochosas num oceano |

O rascunho usa apenas `space`, `ice`, `swamp`, `clouds` e `rain` como novas. Brasões novos
sugeridos (hoje são 14): sabre de luz, capacete, nave estelar, engrenagem de droide.

---

## 5. Produto

### Catálogo

Pasta `site/star-wars-filmes/`, entrada em `site/guides.json`:

```json
{
  "id": "star-wars-filmes",
  "path": "star-wars-filmes/",
  "manifest": "star-wars-filmes/manifest.json",
  "playable": true,
  "title": { "pt": "Star Wars", "en": "Star Wars" },
  "meta": { "pt": "Episódios I–IX + Rogue One e Solo", "en": "Episodes I–IX + Rogue One and Solo" },
  "text": {
    "pt": "Rede de eventos dos 11 filmes, mapa da galáxia, arcos de personagens e cartas Super Trunfo. Escolha a ordem: lançamento ou cronologia.",
    "en": "Event network across all 11 films, galaxy map, character arcs and trump cards. Pick your order: release or chronological."
  }
}
```

### Ideias para depois

- Baralho filtrado no jogo online ("só a trilogia original"): o servidor precisaria aceitar
  um subconjunto de cartas por sala, o que é uma mudança de protocolo, não de formato.
- Guias das séries (*The Mandalorian*, *Andor*) reaproveitando o mapa da galáxia.

---

## 6. Issues de construção propostas

1. **Dados do guia** — `guide.json` com trilogias, 11 colunas, ~44 eventos, ~20 personagens,
   status por filme e traduções EN.
2. **Spoilers por filme** — seletor de ordem (lançamento/universo) + conjunto de filmes
   vistos no `index.html` do guia; textos de revelação travados.
3. **Mapa da galáxia** — SVG das regiões, 18–22 planetas, rotas com filme por trecho.
4. **Baralho final** — revisar textos e números do rascunho, `simulate` de novo, mover para
   `site/star-wars-filmes/data/deck.json`.
5. **Arte** — cenas `space`, `ice`, `swamp`, `clouds`, `rain` e os brasões novos.
6. **Publicação** — entrada no `guides.json`, manifesto, QR code, linha na tabela do README.

---

## Perguntas para confirmar

1. **Filmes:** 9 episódios + *Rogue One* + *Solo*, sem o *Clone Wars* de 2008? (proposta: sim)
2. **Ordem de spoilers:** o leitor escolhe, com lançamento como padrão? (proposta: sim)
3. **Jogo online:** tudo bem o baralho mostrar personagens de todos os filmes, com aviso no
   saguão? (proposta: sim)
4. **Tamanho:** ~44 eventos, ~20 personagens, ~18–22 planetas é aceitável, ou prefere manter
   perto dos 28 eventos atuais (2–3 por filme)?
5. **Cartas:** a lista de 28 está boa? Ficaram de fora General Grievous, Jango Fett, Qi'ra,
   Cassian Andor, Rose Tico, BB-8 e Ahsoka.
6. **Atributo "menor vence":** nenhum no primeiro baralho? (proposta: nenhum)
7. **Super Trunfo:** Palpatine perdendo para a letra A? (proposta: sim)
8. **Pasta/id:** `star-wars-filmes`, seguindo o padrão em português de `aneis-de-poder`?
