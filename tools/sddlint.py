#!/usr/bin/env python3
"""sddlint — deterministic checks for an SDD spec/ folder.

Everything here used to be a promise in a prompt. A script cannot forget it.

    python3 tools/sddlint.py [--spec spec] [--repo .] [--stage plan|converge]

Exit code: 0 = clean, 1 = errors, 2 = cannot run. Needs PyYAML.
It checks the bookkeeping, not the meaning: a green run does not prove that
an acceptance criterion is right or that a test really exercises it.
"""
import argparse
import re
import subprocess
import sys
from pathlib import Path

try:
    import yaml
except ImportError:
    sys.exit("sddlint: PyYAML is required (pip install pyyaml)")

ROUTES = {"change", "feature", "migration", "architecture"}
STATUSES = {"todo", "doing", "done", "blocked"}
AC = r"AC-\d+(?:\.\d+)?"
# A definition is an ID that opens a list item, heading, table row or line.
AC_DEF = re.compile(rf"^\s*(?:[-*]\s+(?:\[[ xX]\]\s*)?|#+\s+|\|\s*)?[*`]*({AC})\b", re.M)


class StrictLoader(yaml.SafeLoader):
    """SafeLoader that refuses duplicate keys instead of keeping the last one."""


def _mapping(loader, node, deep=False):
    seen = set()
    for key_node, _ in node.value:
        key = loader.construct_object(key_node, deep=True)
        if key in seen:
            raise yaml.constructor.ConstructorError(
                None, None, f"duplicate key {key!r}", key_node.start_mark)
        seen.add(key)
    return yaml.SafeLoader.construct_mapping(loader, node, deep)


StrictLoader.add_constructor(
    yaml.resolver.BaseResolver.DEFAULT_MAPPING_TAG,
    lambda loader, node: _mapping(loader, node, deep=True))


def read(path):
    return path.read_text(encoding="utf-8") if path.is_file() else None


def section(text, title):
    m = re.search(rf"^##+\s+{re.escape(title)}\s*$(.*?)(?=^##+\s|\Z)", text, re.M | re.S)
    return m.group(1).strip() if m else ""


def strip_fences(text):
    return re.sub(r"^```.*?^```", "", text, flags=re.M | re.S)


def check_route(spec, err):
    text = read(spec / "route.md")
    if text is None:
        err("route.md is missing")
        return None
    m = re.search(r"^route:\s*(\S+)", text, re.M)
    route = m.group(1) if m else None
    if route not in ROUTES:
        err(f"route.md: route is {route!r}, expected one of {sorted(ROUTES)}")
        return None
    return route


def check_design_doc(spec, route, err):
    if route not in {"migration", "architecture"}:
        return
    text = read(spec / f"{route}.md")
    if text is None:
        err(f"{route}.md is missing: route `{route}` needs its design doc in spec/")
        return
    if route == "migration":
        body = section(text, "Rollback plan")
        if not body or body.startswith("{"):
            err("migration.md: 'Rollback plan' is empty or still a template stub")


def load_acs(spec, route, err):
    name = "change.md" if route == "change" else "acceptance_criteria.md"
    text = read(spec / name)
    if text is None:
        err(f"{name} is missing")
        return set()
    if route == "change":
        text = section(text, "Acceptance for the change")
        for line in text.splitlines():
            if re.match(r"\s*[-*]\s+\[[ xX]\]", line) and not AC_DEF.match(line):
                err(f"{name}: criterion without an ID: {line.strip()!r}")
    ids = AC_DEF.findall(strip_fences(text))
    for dup in sorted({i for i in ids if ids.count(i) > 1}):
        err(f"{name}: {dup} is defined more than once")
    if not ids:
        err(f"{name}: no acceptance criteria with IDs found")
    return set(ids)


def as_list(value):
    return value if isinstance(value, list) else []


def load_tasks(spec, err):
    text = read(spec / "plan.yaml")
    if text is None:
        err("plan.yaml is missing")
        return {}
    try:
        data = yaml.load(text, Loader=StrictLoader)
    except yaml.YAMLError as e:
        err(f"plan.yaml: {' '.join(str(e).split())}")
        return {}
    plan = data.get("plan") if isinstance(data, dict) else None
    phases = as_list(plan.get("phases")) if isinstance(plan, dict) else []
    if not phases:
        err("plan.yaml: no plan.phases")
        return {}

    regular = [p for p in phases if isinstance(p, dict)
               and not str(p.get("id", "")).startswith("convergence-")]
    if len(regular) > 5:
        err(f"plan.yaml: {len(regular)} phases, maximum is 5")
    tasks = {}
    for phase in phases:
        if not isinstance(phase, dict):
            err("plan.yaml: a phase is not a mapping")
            continue
        pid = phase.get("id", "?")
        if phase in regular and len(as_list(phase.get("tasks"))) > 7:
            err(f"{pid}: more than 7 tasks")
        if phase in regular and not phase.get("checkpoint"):
            err(f"{pid}: no checkpoint")
        for task in as_list(phase.get("tasks")):
            tid = task.get("id") if isinstance(task, dict) else None
            if not tid:
                err(f"{pid}: a task has no id")
                continue
            if tid in tasks:
                err(f"{tid}: duplicate task id")
            tasks[tid] = task
            if task.get("status") not in STATUSES:
                err(f"{tid}: status {task.get('status')!r} is not one of {sorted(STATUSES)}")
            if not str(task.get("validation") or "").strip():
                err(f"{tid}: no validation")
            if task.get("status") == "blocked" and not task.get("blocked_reason"):
                err(f"{tid}: blocked without blocked_reason")
    return tasks


def check_graph(tasks, err):
    for tid, task in tasks.items():
        for dep in as_list(task.get("depends_on")):
            if dep not in tasks:
                err(f"{tid}: depends on unknown task {dep}")
            elif task.get("status") == "done" and tasks[dep].get("status") != "done":
                err(f"{tid}: done, but its dependency {dep} is {tasks[dep].get('status')}")
    left = {t: {d for d in as_list(v.get("depends_on")) if d in tasks} for t, v in tasks.items()}
    while True:
        ready = [t for t, deps in left.items() if not deps]
        if not ready:
            break
        for t in ready:
            del left[t]
        for deps in left.values():
            deps.difference_update(ready)
    if left:
        err(f"dependency cycle among: {', '.join(sorted(left))}")


def check_coverage(tasks, acs, err):
    covered = set()
    for tid, task in tasks.items():
        for ac in as_list(task.get("covers")):
            covered.add(ac)
            if ac not in acs:
                err(f"{tid}: covers unknown criterion {ac}")
    for ac in sorted(acs - covered):
        err(f"{ac}: no task covers it")


def git(repo, *args):
    r = subprocess.run(["git", "-C", str(repo), *args], capture_output=True, text=True)
    return r.stdout.strip() if r.returncode == 0 else None


def check_converge(spec, repo, tasks, acs, err):
    text = read(spec / "converge.md")
    if text is None:
        err("converge.md is missing")
        return
    m = re.search(r"^status:\s*(\S+)", text, re.M)
    status = m.group(1) if m else None
    if status not in {"CONVERGED", "GAPS"}:
        err(f"converge.md: status is {status!r}, expected CONVERGED or GAPS")

    rows = {}
    for line in text.splitlines():
        m = re.match(rf"\s*\|\s*({AC})\s*\|(.*)\|([^|]*)\|\s*$", line)
        if m:
            rows[m.group(1)] = (m.group(2).strip(), m.group(3).strip())
    for ac in sorted(acs - rows.keys()):
        err(f"converge.md: {ac} has no evidence row")
    for ac, (evidence, verdict) in sorted(rows.items()):
        if ac not in acs:
            err(f"converge.md: {ac} is not in the spec")
        if status == "CONVERGED" and verdict != "ok":
            err(f"converge.md: CONVERGED, but {ac} is {verdict!r}")
        if verdict != "ok":
            continue
        if evidence.lower().startswith("manual:"):
            continue
        m = re.match(r"`?([^\s:`]+)`?\s*:\s*`?([^`]+?)`?$", evidence)
        if not m:
            err(f"converge.md: {ac}: evidence must be 'path: test name' or 'manual: ...'")
            continue
        body = read(repo / m.group(1))
        # TestFoo/subtest and TestFoo::case both start with the declared name.
        name = re.split(r"/|::", m.group(2).strip())[0]
        if body is None:
            err(f"converge.md: {ac}: {m.group(1)} does not exist")
        elif name not in body:
            err(f"converge.md: {ac}: {name} not found in {m.group(1)}")

    if status == "CONVERGED":
        for tid, task in tasks.items():
            if task.get("status") != "done":
                err(f"converge.md: CONVERGED, but {tid} is {task.get('status')}")

    m = re.search(r"^commit:\s*([0-9a-f]{7,40})\b", text, re.M)
    if not m:
        err("converge.md: no `commit:` — evidence is not tied to a code version")
        return
    rel = Path(spec).resolve()
    try:
        exclude = f":(exclude,top){rel.relative_to(Path(git(repo, 'rev-parse', '--show-toplevel') or repo).resolve())}"
    except ValueError:
        exclude = ":(exclude)spec"
    changed = git(repo, "diff", "--name-only", m.group(1), "--", ":/", exclude)
    if changed is None:
        err(f"converge.md: commit {m.group(1)} is not in this repository")
    elif changed:
        files = changed.splitlines()
        err(f"converge.md: evidence is stale, {len(files)} file(s) changed since "
            f"{m.group(1)[:7]}: {', '.join(files[:3])}")


def lint(spec, repo, stage):
    errors = []
    err = errors.append
    route = check_route(spec, err)
    if route is None:
        return errors
    check_design_doc(spec, route, err)
    acs = load_acs(spec, route, err)
    tasks = load_tasks(spec, err)
    if tasks:
        check_graph(tasks, err)
        check_coverage(tasks, acs, err)
    if stage == "converge":
        check_converge(spec, repo, tasks, acs, err)
    return errors


def main(argv=None):
    p = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    p.add_argument("--spec", type=Path, default=Path("spec"))
    p.add_argument("--repo", type=Path, default=Path("."))
    p.add_argument("--stage", choices=["plan", "converge"], default="plan")
    a = p.parse_args(argv)
    if not a.spec.is_dir():
        print(f"sddlint: no such folder: {a.spec}", file=sys.stderr)
        return 2
    errors = lint(a.spec, a.repo, a.stage)
    for e in errors:
        print(f"ERROR {e}")
    print(f"sddlint: {len(errors)} error(s), stage {a.stage}")
    return 1 if errors else 0


if __name__ == "__main__":
    sys.exit(main())
