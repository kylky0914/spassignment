# Smart Grid & Asset Management

_Take-Home Assignment_

> **Provenance.** Converted from `take-home_assignment_kang_yang.docx`, which remains the
> authoritative brief — if the two ever disagree, the `.docx` wins.
>
> Requirements are verbatim, with two formatting reconstructions: the asset-tree illustration in
> §4.3 and the endpoint list in §6 were single-cell tables in the source and are rendered here as
> code blocks (the tree's indentation was lost in the source and has been restored to follow the
> §3 hierarchy rules).
>
> **One deliberate omission:** the delivery timeline ("7 working days upon acknowledgment") has
> been removed from this copy — it is scheduling, not a requirement, and is tracked outside the
> repo. It remains in the `.docx`. Nothing else was cut.

| Scope | Submission |
| --- | --- |
| Full-stack web application | Source repository + documentation |

## 1. Scenario & Objective

Your team receives master asset data extracted as CSV files from upstream data source systems.

The records describe substations and installed equipment, linked by parent asset ID.

Data-quality problems currently make the files difficult to import and navigate.

Build a web application that accepts the supplied CSV, validates it, stores accepted records in PostgreSQL, and lets users explore or search the resulting asset hierarchy.

We value sound decisions, clear trade-offs and effective verification more than feature volume or visual polish.

## 2. Supplied data

You will receive:

- grid_assets.csv - a valid dataset of 220 fictional assets across 13 substations.

Important: CSV row order must not determine validity. A child may appear before its parent in the same file.

## 3. Permitted hierarchy

Use the following domain rules. No prior electricity-industry knowledge is expected.

| Asset type | Permitted parent | Notes |
| --- | --- | --- |
| SUBSTATION | None | Root of an asset tree |
| TRANSFORMER | SUBSTATION | Power transformer installed at a substation |
| LV_BOARD | SUBSTATION | Low-voltage board |
| SWITCHBOARD | SUBSTATION | Switchboard installed at a substation |
| SWITCHBOARD_PANEL | SWITCHBOARD | Panel belonging to a switchboard |

Supported operational statuses are IN_SERVICE, MAINTENANCE and OUT_OF_SERVICE.

## 4. Functional requirements

### 4.1 CSV upload and validation

Provide a frontend workflow for selecting and uploading a CSV file. The backend must parse and validate the file before persistence.

- asset_id, asset_type and asset_name are required.

- Asset IDs must be unique.

- Asset type and operational status must be supported.

- Dates and numeric fields must be valid; rating_kva cannot be negative.

- A substation cannot have a parent; every other asset requires one.

- The parent must already exist in PostgreSQL or be present somewhere in the uploaded file.

- An asset cannot parent itself and the hierarchy cannot contain cycles.

- Every parent-child relationship must conform to the permitted hierarchy and ultimately resolve to a substation root.

Choose either all-or-nothing import or partial import. Document the choice and make the outcome transactionally predictable.

### 4.2 Results

After processing, show total rows, imported rows and rejected rows. For every rejection, report the original CSV row, asset ID where available, and a meaningful validation message. Make it clear whether data was committed.

### 4.3 Asset explorer

Display the stored hierarchy as an expandable tree with a selected-asset details area. Selecting a substation should show its details, immediate children grouped by type, and counts for transformers, LV boards, switchboards and switchboard panels beneath it.

```
Aurora Substation
  Transformer T1
  Transformer T2
  Main LV Board 1
  22kV Switchboard A
    Panel A1
    Panel A2
```

Provide appropriate loading, empty and error states.

The focus and priority would be in this order - correctness, readability followed by optimization (aesthetics and performance).

### 4.4 Search and navigation

Allow exact or partial search by asset ID or asset name. Search may additionally support asset type. Selecting a result must:

- Navigate to the asset page.

- Expand the tree sufficiently to reveal its ancestors.

- Highlight the selected asset.

- Display the asset details.

Use a stable route such as /…/asset_id. Direct navigation and browser refresh should retain the selected asset.

## 5. Technical expectations

- A browser-based frontend that communicates only with your backend API.

- A backend HTTP API with input validation and meaningful errors.

- PostgreSQL persistence with migrations or reproducible schema setup.

- A relational representation of the parent-child hierarchy.

- Unit tests for the most important import and hierarchy behaviours.

- Clear containerized local setup, run and test instructions.

- Reasonable separation of concerns without unnecessary abstraction.

You may choose the programming languages and frameworks.

Our preference:

Front-end: React with Typescript

Back-end: Golang

Database: PostgreSQL

Cloud deployment is a bonus.

## 6. API and data design

Design the API and PostgreSQL schema. We expect you to consider self-referencing relationships, indexes, transaction boundaries, hierarchy traversal and search. You are not required to implement a graph database, full-text search engine or production-scale bulk ingestion.

Examples of reasonable endpoints are shown only to clarify scope; you may choose a different design:

```
POST /api/imports
GET  /api/assets/search?q=panel
GET  /api/assets/{assetId}
GET  /api/assets/{assetId}/children
GET  /api/assets/{assetId}/ancestors
```

## 7. Agentic development

Use of an agentic coding tool is required. You may use Codex, Claude Code, Cursor or another comparable tool. You remain responsible for every submitted design and implementation decision.

Include a custom AI development document named AI_JOURNAL.md containing:

- Tool(s) and model(s) used.

- How you decomposed and sequenced the work.

- Three representative prompts or instructions.

- At least one suggestion or change you rejected, corrected or substantially revised.

- How you reviewed and verified generated code.

- What the agent did poorly or where it needed more context.

- Approximate human working time, excluding unattended agent execution.

Also include AGENTS.md, CLAUDE.md or an equivalent repository instruction file with architecture conventions, development commands, test commands, constraints and your definition of done. Do not submit complete private chat transcripts.

## 8. Explicitly out of scope

- Authentication or user accounts

- Editing and deleting individual assets

- GIS maps

- Telemetry or time-series data

- Power-flow calculations

- Cloud deployment or Kubernetes

- Role-based access control

- Pixel-perfect visual design

## 9. Submission

Submit a Git repository or archive containing:

- Frontend, backend and database setup.

- README.md with prerequisites and exact run/test commands.

- Database migrations and any seed/import instructions.

- Automated tests.

- AI_ JOURNAL.md and repository agent instructions.

- A short architecture and trade-off note.

- A KNOWN_LIMITATIONS.md section or equivalent.

Prioritize CSV upload, validation, storage, hierarchy retrieval, basic search and a functional asset explorer.

Incomplete but well-explained work is acceptable. State what you would implement next and why.

## 10. Assessment criteria

| Area | Weight | What we look for |
| --- | --- | --- |
| CSV validation | 15% | Correct rules, useful errors, order independence |
| Agentic workflow | 15% | Planning, oversight, correction and verification |
| Frontend | 15% | Reusable components, details, states and navigation |
| PostgreSQL and hierarchy | 10% | Sound relational model and traversal |
| Backend/API | 10% | Clear contracts, validation and transactions |
| Search | 10% | Correct lookup |
| Logging & Unit Tests | 10% | Appropriate logs and sufficient unit test coverage |
| Infra | 5% | Can deploy and run locally |
| Documentation | 5% | Reproducibility, assumptions and trade-offs |
| Bonus | 5% | Other features e.g. hosting on cloud |
| Total | 100% |   |

We will discuss your decisions and may ask you to make a small change using your agentic tool during the follow-up interview.

## 11. Clarifications and assumptions

If a requirement is ambiguous, make a reasonable assumption and document it. You may ask clarifying questions, but the ability to proceed with explicit assumptions is part of thae assessment.
