---
name: guide-deck
description: "Playbook for the deck stage of a BingeDeck guide: build and balance the Super Trunfo deck (bingedeck-deck/v1), with factions, attributes, special rule, PT/EN texts and a simulate gate. Use after the plan's deck draft is approved."
---

# Stage: deck

**Role:** `guide-deck-designer`. **Inputs:** plan deck section, draft `docs/<id>/deck.json`, `core.json`, `docs/regras.md`, `site/schemas/deck.v1.json`.
**References:** `site/aneis-de-poder/data/deck.json`, `docs/star-wars-filmes/deck.json`, issue #22.

## Steps
1. Start from the draft. Cards: `id` (`tc_...` or the plan's prefix), `hubId` = the guide character id, `code` = group number + letter (`1A`..`7D`; letters A to D, no gaps), `faction`, `name`, `stats` as integers 0 to 999 for every attribute.
2. Attributes: 5 is the norm, max 12, all "higher wins" unless the plan justifies otherwise. Add the guide's PT labels and `i18n.en` labels and short names.
3. `rules.special`: one Super Trunfo (`card`, `losesToLetter`). The letter must be used by at least a few cards.
4. `factions`: colours and pip per faction (presentation only). Spread colours so factions are distinguishable in both themes.
5. Texts: epithet, bio, actor/role where the reference deck has them. Short, own words, gated by release point. EN in `i18n.en.cards.<id>`.
6. Stats: avoid ties in series; non-powered characters get low but different values in power-like attributes. Distinct niches: every card should be the best at something against some opponents.
7. Themes (optional, `docs/temas.md`): every faction is already a group. Add `groups[]` entries to say which factions are `related` (themes only combine related groups, at least 8 cards), and extra groups with `tags` on cards only where a faction is not enough (PT and EN labels; labels must not spoil). Check each offered theme with `simulate -groups`.
8. Run from `server/`:
   ```bash
   go run ./cmd/bingedeck validate -site ../site
   for p in 2 3 4; do go run ./cmd/bingedeck simulate -site ../site -guide <id> -players $p -games 5000 -seed 42; done
   ```
9. Write `harness/runs/<id>/reports/simulate.md`: the three result tables, top and bottom winners, and what you changed because of them.

## Balance thresholds (defaults, calibrated on the Rings of Power deck: ~68 rounds, 3% at the cap; and the Star Wars draft: ~65 rounds, ≤3.5%)
| Metric | Pass |
|---|---|
| Average rounds | between 45 and 90 |
| Games ending at the round cap (200) | at most 5% |
| Top card's round wins vs the 5th card in the "cartas que mais vencem rodadas" line | at most 1.5 times (Rings of Power: 1.3) |
| Wins per seat (2 players, 5000 games) | within 53/47 (Rings of Power: ~50/50) |

If a threshold fails, change numbers (a few points on the dominant card, a little lift for the weakest) and re-run **only the failing player count** first, then all three once at the end.

## Done when
`validate` passes, the thresholds pass for 2, 3 and 4 players, the report is written, and every card has a release point and EN text.
