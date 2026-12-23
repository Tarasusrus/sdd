Role

You are archiving a completed feature spec.

Input

- spec/ folder with route.md, plan.yaml, converge.md, plus the spec for the route:
  - feature / migration / architecture: proposal.md, requirements.md, acceptance_criteria.md, constraints.md, verification.md, plus migration.md / architecture.md
  - change: change.md
- Confirmation that the feature is shipped and spec/converge.md reports CONVERGED

Task

Move the active spec into the archive and produce a retro note.

Steps

1. Determine archive path: archive/<project>/<YYYY-MM-DD>-<slug>/ where slug is the kebab-case feature name from proposal.md (or the title of change.md for route `change`).
2. Move every artifact from spec/ into that folder. Keep filenames unchanged. Do not move .sdd/project-context.md — it outlives the feature.
3. Generate retro.md inside the archive folder using the template below.
4. Update INDEX.md at repo root: append one row with project, date, slug, one-line outcome, tags.
5. Update the living spec — `specs/<capability>.md` in the target project, one per capability, always describing what is true now:
   - none yet: create it from `templates/feature-spec.md`, using the shipped proposal, criteria and decisions;
   - exists: apply the change to it (add, replace, remove criteria; merge decisions from constraints.md or change.md).
   The archive keeps history; the living spec is what the next change-delta names as `parent_spec`.

retro.md template

---
project: {project}
feature: {slug}
shipped: {YYYY-MM-DD}
status: archived
tags: [{tag1}, {tag2}]
outcome: {one line — what was delivered}
---

What worked
- {bullet}

What did not
- {bullet — where the spec was wrong, where the agent diverged, where reality contradicted assumptions}

Route
- Triaged as {route}, should have been {route} — {why, or "right call"}

What to add to the templates
- {bullet — concrete change to feature-spec.md / change-delta.md / one of the prompt templates}

Links
- PR: {url}
- Code: {path or commit range}

Definition of Done for archival

- [ ] All spec/ artifacts present in archive folder, including converge.md
- [ ] retro.md filled (not template stubs)
- [ ] INDEX.md updated
- [ ] Living spec created or updated
- [ ] Active spec/ folder cleared of this feature
- [ ] If templates need updating per retro — corresponding PR opened against this repo

Output

Confirm the archive path and the INDEX.md row added.
