---
name: guide-spoilers
description: "Playbook for spoiler control in a BingeDeck guide: reveal list, release point on every revealing text, identity reveals, and what the UI may show for each watched/read set. Use while writing guide and deck data, and before auditing."
---

# Stage: spoiler gating

**Role:** `guide-data-author` writes; `guide-spoiler-auditor` audits (separate agent, fresh context).
**References:** the spoiler sections of `docs/guia-star-wars.md`; `state.spoilerLimit` and `isTrumpCardAllowedBySpoiler()` in `site/aneis-de-poder/index.html`; issue #20.

## Model
- The **unit** (season/episode, film) is set by the plan. Every item that can reveal something carries a **release point**: the unit after which it may be shown.
- The filter is a set of units the reader has seen. An item shows only if its release point is in the set. Items past the limit are not shown at all: no "hidden" placeholder, since it hints that a secret exists.
- Names can spoil. A card or event title that contains a revealed identity gets a neutral name before its release point (the plan's spoiler table says which).

## Steps
1. Open `reveals.json`. For each reveal confirm: term, aliases (nicknames, spoiler titles, EN and PT), language, release point.
2. Write texts so that the *short* fields (names, epithets, event titles, card bios, route labels) never contain a revealing term before its release point. Put the reveal itself in a long, gated field (arc text, status at that unit).
3. Give each gated field its release point in the same object. Per-unit status fields (like `status.ep5`) are gated by their own key.
4. Re-read the whole guide as someone who has seen only the first unit. Anything that makes them ask "wait, what does that mean?" is a leak.
5. Hand over to the auditor: list the reveals and where you put the gated text; **do not** audit your own work.

## Done when
- Every spoiler-bearing field has a release point; `reveals.json` is complete and matches the plan.
- The auditor's `spoilers.json` report passes with no high-severity finding.

## Mistakes seen before
- Epithet or card name that gives the reveal away ("Anakin" on Vader's card before the reveal).
- EN translation more explicit than the PT text.
- Route label or map tooltip quoting a late event.
