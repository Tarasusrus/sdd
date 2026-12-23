---
project: {project}
parent_spec: {path to feature-spec it modifies}
type: change-delta
status: draft
created: {YYYY-MM-DD}
owner: {who}
tags: []
---

# Change: {short title}

## Why this change
{What triggered it. Bug? New requirement? User feedback? Reference ticket / incident.}

## What changes
- **Added:** {bullet}
- **Modified:** {bullet — old behavior → new behavior}
- **Removed:** {bullet}

## Impact
- Capabilities touched: {list}
- Breaking? {yes/no — if yes, migration plan}
- Tests to update: {list or "tbd"}

## Acceptance for the change
- [ ] AC-1 — WHEN {trigger} THEN {action} SHALL {observable outcome}

{IDs are permanent: never renumber, never reuse. The plan and the convergence report point at them.}

## Decisions & Trade-offs
- **{decision}** — {why}.

## After ship
{One line — what to merge back into parent spec on archive.}
