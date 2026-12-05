---
name: guide-research
description: "Playbook for the research stage of a new BingeDeck guide: turn a brief into the plan docs/guia-<id>.md with scope, spoiler model, data outline, map table, deck draft, art list and open questions. Use when planning a new series or movie guide."
---

# Stage: research

**Role:** `guide-researcher`. **Gate after this stage:** G1 (a person confirms scope and spoiler policy).
**Reference output:** `docs/guia-star-wars.md` and `docs/star-wars-filmes/deck.json` (issue #9 produced them).

## Inputs
`harness/runs/<id>/brief.md` (from `harness/brief.template.md`), public sources, `docs/roadmap.md`.

## Steps
1. Read the brief. If a required field is empty (scope, spoiler unit, reading order), do not guess: list it as an open question with a default.
2. Collect sources. For each, add a line to `harness/runs/<id>/sources.md`: `S<n> | title | url | what it supports`. Prefer official or well-established references; no fan-fiction.
3. Write `docs/guia-<id>.md` in Portuguese with the same sections as the Star Wars plan:
   1. Escopo (what is in and out, and why)
   2. Spoilers (unit, order(s), table of identity/plot reveals and how each is handled)
   3. Modelo de dados (how seasons, eras, events, characters and locations map to `bingedeck-guide/v1`; target counts)
   4. Mapa (stylised, original; region list; table of locations with provisional x, y in the `viewBox`)
   5. Rotas (3 to 5 example character routes)
   6. Baralho (cards, factions, attributes, which card is the Super Trunfo and which letter beats it; "lower wins" only if justified)
   7. Arte e direitos (new scenes and sigils needed, with the usual no-stills rule)
   8. Produto (the `guides.json` entry text in PT and EN; folder id)
   9. Issues de construção (one per stage) and **Perguntas para confirmar**, each with a default.
4. Draft the machine-readable files:
   - `core.json`: `{ "id", "units": [ {id, label, order} ], "characters": [ids], "locations": [ids], "factions": [names], "scenes": [names] }`. Ids match `^[a-z0-9_]+$`. This is the **frozen core** after G1.
   - `reveals.json` (format `bingedeck-reveals/v1`, spec and example in `docs/verificacoes.md`): `units` (the release ruler, in order, same as `core.json`), `release` (where each collection keeps its release point, and its default) and `terms` (one per identity or plot reveal in the spoiler table: terms per language, including nicknames and spoiler titles, and the unit that releases it). `bingedeck scaffold -only run <id>` writes a skeleton.
   - the draft deck in `docs/<id>/deck.json`, validated by temporarily placing it in a scratch site (see how #9 did it) and running `simulate`.
5. Re-read the plan once as a stranger: could the data author build from it without asking anything? Fix gaps.

## Done when
- The plan has all nine sections, every factual claim has a source id, open questions have defaults.
- `core.json` and `reveals.json` parse and agree with the plan's tables (`bingedeck check-spoilers` loads `reveals.json` strictly: a typo in a field name is an error).
- Status for this stage is `needs-human` (G1). **Stop; do not start building.**

## Mistakes seen before
- Spoiler unit chosen after the data was written (decide it first).
- Locations with coordinates that overlap or leave the `viewBox`.
- Deck draft with more cards than the format allows (max 200, usually 28) or letters unused.
