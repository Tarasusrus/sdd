<img src="assets/banner.svg" width="100%" alt="Pixel art circus poster: the letters SHAPITO on coloured boards in front of striped tents and bunting. The Archivist, Daedalus and the Scarecrow peek out from behind the letters; a crow sits on the letter I">

# Shapito

**Circus-driven development.** *The circus leaves town. The spec stays.*

A *shapito* (шапито) is a travelling circus tent: it goes up in any field, and SDD is meant to go up in any folder. Under the big top: a troupe of AI agents, a journal, and a grumpy Archivist. The method underneath is still SDD, Spec-Driven Development, and so is the name of this repo.

Personal methodology for spec-driven AI development plus a public archive of sanitized examples.

**[Research and experiments (in Russian)](research/README.md)** — Explore specification graphs, feature passports, agent workflows, and code quality checks. The collection includes webinar transcripts, independent critiques, and proposed experiments. Some ideas are still untested.

[Software factory workflow](research/008-software-factory/README.md) · [Agent lifecycle](research/009-agent-lifecycle/README.md) — draft diagrams in Russian

## Meet the crew

| <img src="assets/crew-archivist.svg" width="220" alt="Pixel art: the Archivist, a grumpy house-spirit butler with pointed ears, a white moustache and a monocle, looks out of a red puppet booth"> | <img src="assets/crew-architect.svg" width="220" alt="Pixel art: Daedalus, a bearded Greek craftsman with feathered wings and a pencil behind his ear, looks out of a green puppet booth"> | <img src="assets/crew-analyst.svg" width="220" alt="Pixel art: the Scarecrow, with a burlap face, a stitched smile and a pointed blue hat, looks out of a blue puppet booth"> |
|:---:|:---:|:---:|
| **The Archivist** | **Daedalus**, the architect | **The Scarecrow**, the analyst |
| <img src="assets/crew-tester.svg" width="220" alt="Pixel art: Chronos, an old man with a long white beard in a dark hooded robe, holds an hourglass and a scythe in a teal puppet booth"> | <img src="assets/crew-coder.svg" width="220" alt="Pixel art: Byron, a curly-haired poet dressed as a sad Pierrot with a ruff and a tear, holds a quill and a scroll of code in an orange puppet booth"> | <img src="assets/crew-acceptor.svg" width="220" alt="Pixel art: Anubis, a black jackal in a striped Egyptian headdress and a red usher's cap with a feather, holds a ticket and a ticket punch in a purple puppet booth"> |
| **Chronos**, the tester | **Byron**, the coder | **Anubis**, the ticket taker |

**The Archivist** is a grumpy house-spirit butler who watches over the journal and the document passports. He cares about the card boxes, not about what the papers inside say. He checks that every document has a valid passport, looks for orphans and outdated inputs, and fixes the service fields himself. Everything else gets a red flag, and the agent takes it from there. *The role is still being designed.*

**Daedalus** is the architect. He built the Labyrinth so well that he barely got out of it himself, which makes him the right person to design a place no agent can wander out of. He designs one story at a time: the parts, the borders between them, and the thread that leads back. *The role is still being designed.*

**The Scarecrow** is the analyst, borrowed from *The Wonderful Wizard of Oz*: he went looking for brains and did the thinking for everyone on the way. He takes a finished spec and cuts it into stories, and each story, once Daedalus has designed it, into tasks: one task, one agent, one sitting. When an agent hits a wall, the task comes back to him: he re-cuts the remaining work or sends a faulty requirement back to the spec. *The role is still being designed.*

**Chronos** is the tester. Time breaks everything, so he was the natural hire. He writes the tests from the task alone, before there is any code to be polite about, and every one of them has to fail first. *The role is still being designed.*

**Byron** is the coder. Every function is his last, and every returned one is a tragedy. He writes the smallest code that passes the tests Chronos left him, and the tests are not his to rewrite. Engineering runs in the family: his daughter, Ada Lovelace, published what is often called the first computer program. *The role is still being designed.*

**Anubis** is the acceptor. He spent a few thousand years weighing hearts against a feather; now he checks tickets at the entrance and keeps the feather in his cap. Every criterion met: the ticket is punched, come in. One missing: back you go, with a list. He does not read the author's explanations and does not fix anything himself. *The role is still being designed.*

<img src="assets/bunting.svg" width="100%" alt="">

## Where this is going

Shapito is growing from a set of prompts into a tool with three parts:

| Part | What it does | State |
|---|---|---|
| **Specification** | Turns an idea into requirements that can be checked | Works: document passports, a journal and a store of every revision, in [`shapito/`](shapito/README.md) |
| **Agent factory** | Gives a finished task to agents that can reach only what they were given | Being built, module by module |
| **Acceptance** | Checks the result against the goal; the owner has the last word | Not started as a tool; the instructions for [Anubis](method/acceptor.md) are in use |

The factory is five modules ([map](docs/agent-factory/modules.md), in Russian):

| Module | What it does | State |
|---|---|---|
| **Process** | Runs the steps in the order a replaceable strategy gives | Designed on paper |
| **Roles** | Puts together the prompt, tools and rights for one run | Designed on paper |
| **Container** | Walls, network, resources, time limit | In progress |
| **Agent programs** | One way to run Claude, Codex and others | Designed on paper |
| **Journal** | Append-only record of every run, with known secrets hidden | Code written, not connected yet |

A promise counts only if there is a test that tries to break it.

The prompt pipeline described [below](#entry-point-methodsddmd) came first and still works without any of this.

<img src="assets/bunting.svg" width="100%" alt="">

The core idea: a spec is intent that survives the conversation. The chat closes, the channel scrolls, the author forgets. The spec stays. Code answers *how*, git answers *when*, the spec answers *why* — and *why* decays the fastest.

This repo holds:

- **`method/`** — the prompt pipeline that turns a raw idea into an executable plan
- **`method/architect.md`** — how Daedalus designs the current story before it is cut into tasks
- **`method/analyst.md`** — how the Scarecrow cuts a spec into tasks; the way of cutting is a separate file in `method/methodologies/`, Scrum by default
- **`method/tester.md`**, **`method/coder.md`** — how Chronos writes the tests before the code, and how Byron writes the code under them
- **`method/acceptor.md`** — how Anubis decides whether finished work goes in or goes back
- **`templates/`** — spec shapes for the four cases that actually show up
- **`shapito/`** — the first working piece of the tool: document passports, the journal, the revision store and the factory's event log ([details](shapito/README.md))
- **`tools/`** — `sddlint.py`, a script that checks a `spec/` folder: IDs, coverage, cycles, stale evidence
- **`examples/`** — sanitized, real artifacts (private archive lives in `sdd-archive`)
- **`INDEX.md`** — index of archived specs

---

## When to use it

Not on every task. SDD is overhead, and overhead on a typo fix is how teams come to hate the method.

Rule of thumb: **if you'd be annoyed at the AI for misunderstanding, write a spec. Otherwise don't.**

You don't have to decide by hand: start every task with `method/sdd.md` and it picks the route.

<img src="assets/bunting.svg" width="100%" alt="">

## Entry point: `method/sdd.md`

```
/sdd <task in your own words>
```

Install once (Claude Code; other agents: point them at the same file):

```
git clone https://github.com/Tarasusrus/sdd ~/.sdd-method
mkdir -p ~/.claude/commands
echo 'Read ~/.sdd-method/method/sdd.md and follow it. Task: $ARGUMENTS' > ~/.claude/commands/sdd.md
```

1. **Project context.** First run in a project creates `.sdd/project-context.md` from the code (stack, layout, conventions, test commands, do-not-touch). Every later step reads it, so prompts stay project-agnostic.
2. **Triage.** Reads the code the task points at, scores it against a few signals (3+ files, schema / public API, >30 min, a "why" decision, vague requirements, state migration) and picks a route:

| Route | When | Path |
|-------|------|------|
| `direct` | no signals | implement → tests → done |
| `change` | 1–2 signals, modifies existing behaviour | clarify (≤5 questions) → `change-delta` → plan → implement → converge → archive. A risk signal (schema, public API, money, permissions, data move) adds verification before the plan |
| `feature` | 3+ signals or new capability | full pipeline below |
| `migration` / `architecture` | state move / module boundary | full pipeline with the matching template |

3. **Gates.** You confirm the route, and you say "go" after the plan. Checkpoints in the plan stop for review.
4. **Upgrades, not downgrades.** If a task turns out bigger mid-flight, the route is upgraded and the missing steps run. It is never cut back.
5. **Resume.** `spec/route.md` and statuses in `spec/plan.yaml` let a new session continue where the last one stopped.

---

## The pipeline (`method/`)

```
sdd → interview → requirements → acceptance → constraints → verification → plan → implement → converge → archive
```

| Step | Input | Output |
|------|-------|--------|
| `method/sdd.md` | the task | `spec/route.md`, `.sdd/project-context.md` (once) |
| `method/interview.md` | your answers | `proposal.md` |
| `method/00-prop-to-req.md` | `proposal.md` | `requirements.md` |
| `method/01-req-to-ac.md` | `requirements.md` | `acceptance_criteria.md` (with `AC-x.y` IDs) |
| `method/02-architect-constraints.md` | `requirements.md` + `acceptance_criteria.md` | `constraints.md` |
| `method/03-verification.md` | all of the above | `verification.md` |
| `method/04-task-list.md` | all of the above (or `change.md`) | `plan.yaml` — tasks with `covers` and `status` |
| `method/05-implement.md` | `plan.yaml` | code, one commit per task, statuses updated |
| `method/06-converge.md` | spec + diff | `converge.md` — every AC mapped to evidence; gaps become tasks |
| `method/07-archive.md` | shipped feature | `archive/<project>/<date>-<slug>/` + `retro.md` + INDEX row |

Run each step as a slash command in your agent. Each step reads what the previous step produced. All artifacts for the active task live in `spec/`.

If `03-verification.md` reports blockers — fix the upstream doc, re-run.
If `06-converge.md` reports gaps — they are appended to the plan as tasks, run `05` again.

<img src="assets/bunting.svg" width="100%" alt="">

## Templates (`templates/`)

Four spec shapes cover the common cases, plus the project context:

- **`project-context.md`** — per-project facts every step reads; lives at `.sdd/project-context.md` in the target project
- **`feature-spec.md`** — new capability, the long-lived doc
- **`change-delta.md`** — modification of an existing feature, references parent spec
- **`migration.md`** — moving between two states (storage, contract, infra)
- **`architecture.md`** — module boundary and contract

Every template has frontmatter for indexing and a mandatory **Decisions & Trade-offs** section. The decisions section is the part that earns its keep a year later.

---

## Archive

This repo's `examples/` and `INDEX.md` only hold sanitized, share-safe specs.

Real working specs — with business context, internal names, NDA material — live in the **private `sdd-archive` repo**, mirroring the same structure (`<project>/<YYYY-MM-DD>-<slug>/`).

Each archived feature must include `retro.md`: what worked, what didn't, what to add to the templates. This is the feedback loop that keeps the method itself from rotting.

<img src="assets/bunting.svg" width="100%" alt="">

## Model strategy

Use the strongest available model for `method/` (intent, plan, review in 05 and 06). Use a cheaper or local model for implementation — the plan removes ambiguity, so a weaker executor is fine. `05-implement.md` makes this concrete: each task goes to a fresh executor with only its slice of the spec, and the strong model reviews the result.

This unlocks:
- Cost — strong model for spec, cheap for code
- Privacy — local model for implementation, nothing leaves the machine
- Offline — same

---

## Stack compatibility

Pipeline is stack-agnostic. Project-specific context — tech stack, key entities, conventions to respect — goes into `.sdd/project-context.md`, never into the prompts.

Works with any agent that reads files and follows instructions: Claude Code, Cursor, Aider, Continue, raw API.

---

## Related work

This repo is a personal pipeline, not a framework. If you want a packaged tool: GitHub **Spec Kit**, Fission AI **OpenSpec**, **BMAD-METHOD**, **GSD**, AWS **Kiro**. They solve overlapping problems with more tooling. The methodology here predates and post-dates whatever tool is current.

<img src="assets/bunting.svg" width="100%" alt="">

## Contributing

Improvements to `method/` and `templates/` welcome. Sanitized examples for `examples/` welcome. The private archive is private.

<img src="assets/leaving.svg" width="100%" alt="Pixel art: at sunset the circus train rolls away with the folded tent. On the empty field a signed spec stays on its post, with a crow on top">

<p align="center"><em>The circus leaves town. The spec stays.</em></p>
