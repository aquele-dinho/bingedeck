---
name: guide-data
description: "Playbook for writing a BingeDeck guide's guide.json (bingedeck-guide/v1): seasons, eras, characters, events, PT text and EN translations, with counts and references checked. Use after the plan is approved and the core is frozen."
---

# Stage: data

**Role:** `guide-data-author`. **Inputs:** approved plan, `core.json`, `reveals.json`, `site/schemas/guide.v1.json`.
**Reference:** `site/aneis-de-poder/data/guide.json`. Issue #19 is a worked example of the checklist.

## Steps
1. Create `site/<id>/` from the nearest guide's structure (until the scaffold exists, copy the shape of `site/aneis-de-poder/`); start `data/guide.json` with `format`, `id`, `version: "1.0.0"`, `defaultLanguage: "pt"`.
2. `seasons` and `eras`: one entry per unit group and one column per era, as the plan says. `eras[].col` is consecutive from 0.
3. `characters`: ids exactly as in `core.json`. Presentation fields (`role`, `color`, per-unit `status`) are free but follow the reference guide's names so the UI reads them.
4. `events`: target count from the plan. Each has a unique `id`, `order` (consecutive, in the order the plan defines), `season`, `eraCol`, `title`, `location`, `characters` (all existing ids), optional `nextEvents` (existing ids, no cycles), plus `summary` and the unit that releases it (the field the plan chose, `episode`/`film`).
5. `locations`: ids only and names for now; coordinates and `routes` belong to the cartographer.
6. PT first. Then `i18n.en` for every `name`, `title`, `summary`, `role`, `status`, `desc` and label, same keys as PT. Nothing left in PT inside the EN block.
7. Writing rules: own words, one to three sentences per summary, present tense, no quotes from the work.
8. Run, from `server/`: `go run ./cmd/bingedeck validate -site ../site`. Then skim the page in the browser for the red data warning.

## Done when
- Counts match the plan (±10%); every reference resolves; PT and EN have the same keys.
- Every spoiler-bearing text has its release point (see skill `guide-spoilers`).
- `validate` passes. Append to `decisions.md` any choice the plan left open.

## Checks to add when available
`bingedeck check-guide` (cross references, cycles, i18n coverage): see issue #30, section 2. Until then, rely on the browser validator (`validateData()`) and read its output.
