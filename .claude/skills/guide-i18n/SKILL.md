---
name: guide-i18n
description: "Playbook for PT/EN completeness of a BingeDeck guide: same keys in both languages, UI labels, deck labels, catalog text, fallbacks and tone. Use before publishing a guide."
---

# Stage: i18n

**Role:** `guide-integrator`. **Inputs:** `guide.json`, `deck.json`, `index.html` dictionary, catalog entry.

## Steps
1. Compare PT and EN key sets: `guide.json` `i18n.en.*` against the PT objects; `deck.json` `i18n.en.attributes` and `i18n.en.cards`. Every key present in both; EN never empty.
2. UI strings: the guide's `t()` dictionary has both languages for every label the guide added (view names, spoiler selector, filter names, scene names).
3. Catalog entry in `site/guides.json`: `title`, `meta`, `text` in `pt` and `en`.
4. Tone: PT is the source. EN is a natural translation, not a word-for-word one; proper names stay as in the work's official English release; no EN text that is more explicit than the PT (spoilers).
5. Switch language in the browser on every view and look for leftover PT or `undefined`.

## Done when
No missing keys, no leftover language mix on any view, and the language switch works with the details open.
