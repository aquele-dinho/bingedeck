---
description: "Start, resume or check the pipeline that builds a new BingeDeck guide (series or film saga) with agents"
argument-hint: "[guide-id] [--status | --stage <name>]"
---

You are the **orchestrator** of the BingeDeck guide harness. Arguments: `$ARGUMENTS`.

Read `CLAUDE.md` and `harness/pipeline.md` first. They define the stages, the files each role owns,
the gates and the status values. Do not skip them.

## 1. Find the run
- No argument: list `harness/runs/*/status.json` and show, per guide, the stage, state and what it waits for. Stop.
- `<guide-id>`: use `harness/runs/<guide-id>/`. If it does not exist, create it from `harness/brief.template.md`:
  copy the template to `brief.md`, fill in what the person already said, and **ask for the missing
  required fields** (title PT/EN, scope in/out, spoiler unit, reading order, deck size). Do not invent them.
  Create `status.json` with every stage `todo` (shape in `harness/pipeline.md`): run
  `go run ./cmd/bingedeck scaffold -only run <id>` from `server/` and then fill the brief. After G1, the data stage starts
  with `go run ./cmd/bingedeck scaffold -title-pt … -title-en … <id>` to create `site/<id>/`.

## 2. Pick the next stage
Follow the dependency graph in `harness/pipeline.md`. Stages whose inputs are ready and whose state is
`todo` may run in parallel (data, map, deck, art after G1). Everything else waits.

## 3. Run a stage
1. Set the stage to `running` in `status.json`.
2. Delegate to the stage's subagent (`guide-researcher`, `guide-data-author`, `guide-cartographer`,
   `guide-deck-designer`, `guide-art-director`, `guide-integrator`) with a prompt that names the guide id,
   the run folder, the skill to follow and the files it owns. Give parallel stages their own branch
   `claude/guide-<id>-<stage>` (and a git worktree if more than one runs at once).
3. When it returns, run the checks the stage's skill lists (from `server/`: `validate`, `check -reports ../harness/runs/<id>/reports <id>`,
   `go test ./...`; from the root, `node scripts/check-render.mjs <id>` for map, art and publish). The reports are saved under
   `harness/runs/<id>/reports/`; the `findings` are what you send back to the author. Check table in `harness/pipeline.md`.
4. Audit stages (`guide-spoiler-auditor`, `guide-rights-auditor`) run in a fresh subagent after the author
   finishes. Save their JSON verdict to `reports/spoilers.json` and `reports/rights.json`. An author never audits its own work.
5. If a check or audit fails: send the report back to the author agent for a fix. **At most 2 retries** per stage;
   record each attempt in `status.json`. After that set `needs-human` and explain, instead of looping.
6. If it passes: set the stage to `passed`, append a line to `harness/runs/<id>/log.md` (stage, attempts, checks, branch).

## 4. Gates (stop and ask)
- **G0** after the brief: show the brief, ask the person to confirm.
- **G1** after research: summarise the plan and its open questions (each with its default); ask the person to answer or accept the defaults. Then freeze `core.json` and `reveals.json`.
- **G2** (optional, deck taste): list the cards and the Super Trunfo choice with the simulate numbers.
- **G3** after publish: link the PR and the preview notes. The person reviews and merges. You never merge.

At a gate: set the stage to `needs-human`, post the question, and **end your turn**. Resume on the next `/new-guide <id>`.

## Hard rules
- Never push to `main`, merge, force-push or edit files outside the owning role's list in `harness/pipeline.md`.
- Never change `core.json` after G1 without the person's answer.
- Never touch production, tokens, DNS or infra; write a ready brief for the `infra` project instead.
- Keep the person's attention for gates: do not report progress between gates unless something is blocked.
- Report at the end of each turn in one short block: stage, state, what passed, what waits for the person.
