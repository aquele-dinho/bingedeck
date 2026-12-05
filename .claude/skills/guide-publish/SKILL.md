---
name: guide-publish
description: "Playbook for publishing a finished BingeDeck guide: catalog entry, manifest hashes, QR code, README row, roadmap status, footer, analytics and privacy link, PWA cache, and the PR. Use as the last stage of /new-guide."
---

# Stage: publish

**Role:** `guide-integrator`. **Reference:** README "Editar dados ou adicionar um guia", `docs/pwa.md`, issue #24.

## Steps (from `server/` unless noted)
1. `site/guides.json`: add the entry (`id`, `path` ending in `/`, `manifest`, `playable: true` if there is a deck, `title`, `meta`, `text` in PT and EN). Do not change other entries.
2. `go run ./cmd/bingedeck manifest ../site/<id>` (recomputes sizes and sha256). Run it again after **any** later edit of `data/*.json`.
3. `go run ./cmd/bingedeck validate -site ../site`, `go test ./...` and `go run ./cmd/bingedeck check -strict -site ../site -reports ../harness/runs/<id>/reports <id>` (strict: warnings fail, so no TODO may remain). Then, from the repo root, `node scripts/check-render.mjs <id>`.
4. `index.html` of the guide: `<script src="../assets/analytics.js" defer></script>`, a link to `../privacidade/`, the fan-project footer, and the Tailwind block rebuilt if new classes were used (README, CSS section).
5. QR code: `go run ./cmd/bingedeck qr https://bingedeck.tiodati.dev/<id>/ ../qrcodes/<id>.svg` and the same for `.png`.
6. README: add the row to the "Guias" table; `docs/roadmap.md`: set the status to **publicado** and link the plan.
7. PWA: if the guide's files are not covered by the service worker's rules, add them as `docs/pwa.md` says and bump `VERSION` in `site/sw.js`.
8. Serve the site locally (`python3 -m http.server 8765 --directory site`), open `/<id>/` and the home; no red data warning, no console errors, language switch works, game panel opens. Also check the `/bingedeck/` sub-path layout (relative links).
9. Open the PR from `claude/guide-<id>-publish`. Description: what changed, the `validate`/`check`/`check-render` results, the auditor verdicts (`reports/spoilers.json`, `reports/rights.json`), screenshots, and a "needs a person" list (e.g. `git pull` on the home server; nothing else is deployed by agents).

## Done when
All checks pass, the PR is open and linked from the run's `status.json`. **Do not merge.** Stage state becomes `needs-human` (gate G3).
