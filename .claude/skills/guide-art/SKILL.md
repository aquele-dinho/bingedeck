---
name: guide-art
description: "Playbook for the art stage of a BingeDeck guide: original SVG card scenes and sigils, PT/EN names, rights rules and render checks. Use after the deck's scene and sigil list exists."
---

# Stage: art

**Role:** `guide-art-director`. **Inputs:** plan art section, deck `scene` and `sigil` fields. **Reference:** scene and sigil code in `site/aneis-de-poder/index.html`; issue #23.

## Rules (hard)
- **Original SVG only.** No stills, posters, logos, official artwork, logo fonts or trademark shapes. Describe places and objects generically (a desert with two suns, a cloud city), not as a copy of a known image.
- No external images or fonts; everything inline. Keep each scene small (a few KB).
- Both themes (light and dark) must read well. Respect `prefers-reduced-motion` for any animation.

## Steps
1. List scenes and sigils used by the deck. Reuse the existing renderer when one fits (see the plan's reuse table); draw only what is missing.
2. For each new scene: a function of the same signature as the existing ones, a PT and EN name, and a one-line note in `reports/art.md` on what it depicts.
3. For each new sigil: simple, symmetric, readable at 24 px.
4. Render a card for each scene at 390 px and 1280 px, light and dark, and store the screenshots under `/mnt/project-files/<id>/art/` (or the run folder). Check contrast of the card text over the scene.
5. Ask yourself for each scene: could this be mistaken for a frame from the work or for its logo? If yes, redraw.

## Done when
Every scene and sigil named in the deck renders; PT/EN names exist; `go run ./cmd/bingedeck check-rights ../site/<id>` passes (no raster files, no third-party image hosts, no trademark symbols); the rights auditor finds nothing; `node scripts/check-render.mjs <id>` passes (4 screen sizes, no console errors).
