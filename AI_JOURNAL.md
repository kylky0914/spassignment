# AI_JOURNAL.md

Required by §7 of the assignment. Assessed under §10 "Agentic workflow" (15%).

> **How to use this file.** Four of the seven sections below are *accumulated* evidence, not
> end-of-project summary — they cannot be reconstructed accurately after the fact. Append to the
> sections marked **running log** as things happen. Distil into final prose at submission.
>
> §7 also says: do not submit raw chat transcripts. This is the curated record, not a dump.

## Tools and models

- **Claude Code** (CLI), model **Claude Opus 5**.
- **Process skills** — the `mattpocock-skills` plugin, installed at user scope rather than
  vendored, so it is shared across projects and stays on its own release cadence.
- **Stack skills** — 9 skills extracted from `ecc-universal` (Go, React, PostgreSQL, API design),
  vendored into the repo at `.claude/skills/` so they travel with the clone. ECC ships no plugin,
  so vendoring is the only way to pin them.
- See `AGENTS.md` for the division of labour between the two sets.

## Decomposition and sequencing

_How the work was broken down and in what order. The `.scratch/` tickets are the primary evidence;
this section explains the reasoning behind their shape and ordering._

<!-- Written at submission, from the ticket history. -->

## Representative prompts

_Three prompts or instructions that materially shaped the result. Prefer ones that changed
direction over ones that merely produced code._

<!-- running log: capture as they happen, trim to three at the end -->

## Corrections and rejections

**running log** — _Suggestions from the agent that were rejected, corrected, or substantially
revised. §7 requires at least one. Record what was proposed, what was wrong with it, and what
replaced it._

<!-- Append entries here as they occur. Format:
### <short title>
- **Proposed:**
- **Problem:**
- **Resolution:**
-->

## Review and verification

_How generated code was reviewed and verified: tests, review passes, manual checks, what was run
before anything was committed._

<!-- Written at submission. -->

## Where the agent struggled

**running log** — _What the agent did poorly, or where it needed more context than it had._

<!-- Append entries here as they occur. -->

## Human working time

**running tally** — _Approximate hands-on time, excluding unattended agent execution._

| Date | Hours | What |
|---|---|---|
| | | |
