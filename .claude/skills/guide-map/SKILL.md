---
name: guide-map
description: "Playbook for the map stage of a BingeDeck guide: original stylised map, location coordinates, regions and character routes with a release point per leg. Use in parallel with data, deck and art once ids are frozen."
---

# Stage: map

**Role:** `guide-cartographer`. **Inputs:** plan map section, `core.json`. **Reference:** map of `site/aneis-de-poder/`; issue #21.

## Steps
1. Read the plan's location table. Keep the ids from `core.json`; coordinates are provisional.
2. Pick the `viewBox` (the reference guides use 1100 × 640). Define regions as simple shapes or rings, labelled in PT and EN. **Draw an original map**; never trace an official or fan map.
3. Place every location. Keep at least ~40 units between points; keep points inside the `viewBox` minus a margin for labels. Distances should be coherent with the story (far places far apart).
4. `desc` per location: one sentence, own words, no late-story reveals (gate it if needed).
5. `routes`: one array of location ids per character, in story order, with a release point per leg when the guide has spoiler gating. 3 to 5 routes is enough.
6. If the map is crowded (more than ~20 points), add the filter the plan names (by trilogy, by season).
7. Render at 390 px and 1280 px; check labels do not collide and tapping a point works on a phone.

## Done when
- Every location has coordinates inside the `viewBox` and no overlaps; all routes reference existing ids.
- `validate` and `check-guide` pass (coordinates inside 1100×640, routes reference real ids) and `node scripts/check-render.mjs <id>` passes: the map renders without console errors or horizontal scroll.
