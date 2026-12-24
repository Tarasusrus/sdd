"""Each test plants one defect in a valid spec and expects sddlint to name it."""
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).parent))
import sddlint  # noqa: E402

CHANGE = """# Change: refuse late cancellation

## Acceptance for the change
- [ ] AC-1 — WHEN an order is due at 10:00 THEN cancel at 10:00 SHALL be refused
- [ ] AC-2 — WHEN refused THEN no refund command SHALL be sent

## Decisions & Trade-offs
- see AC-1
"""
PLAN = """plan:
  name: cancel
  phases:
  - id: phase-1
    tasks:
    - id: task-1.1
      depends_on: []
      covers: [AC-1]
      validation: go test ./...
      status: done
    - id: task-1.2
      depends_on: [task-1.1]
      covers: [AC-2]
      validation: go test ./...
      status: done
    checkpoint: {description: review}
"""
CONVERGE = """status: CONVERGED
commit: %s

| AC | Evidence | Status |
|----|----------|--------|
| AC-1 | cancel_test.go: TestAtShipTime | ok |
| AC-2 | cancel_test.go: TestNoRefund/refused | ok |
"""


class Lint(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.repo = Path(tmp.name)
        self.spec = self.repo / "spec"
        self.spec.mkdir()
        (self.repo / "cancel_test.go").write_text("func TestAtShipTime() {}\nfunc TestNoRefund() {}\n")
        (self.repo / "cancel.go").write_text("package x\n")
        self.write("route.md", "route: change\n")
        self.write("change.md", CHANGE)
        self.write("plan.yaml", PLAN)
        self.git("init", "-q")
        self.commit()
        self.write("converge.md", CONVERGE % self.git("rev-parse", "HEAD"))
        self.commit()

    def git(self, *a):
        return subprocess.run(
            ["git", "-C", str(self.repo), "-c", "user.name=t", "-c", "user.email=t@t",
             "-c", "commit.gpgsign=false", *a],
            check=True, capture_output=True, text=True).stdout.strip()

    def commit(self):
        self.git("add", "-A")
        self.git("commit", "-qm", "x")

    def write(self, name, text):
        (self.spec / name).write_text(text)

    def edit(self, name, old, new):
        text = (self.spec / name).read_text()
        self.assertIn(old, text)
        self.write(name, text.replace(old, new, 1))

    def expect(self, fragment, stage="converge"):
        errors = sddlint.lint(self.spec, self.repo, stage)
        self.assertTrue(any(fragment in e for e in errors), errors)

    def test_valid_spec_is_clean(self):
        self.assertEqual(sddlint.lint(self.spec, self.repo, "converge"), [])

    def test_criterion_without_id(self):
        self.edit("change.md", "AC-2 — ", "")
        self.expect("criterion without an ID", "plan")

    def test_duplicate_criterion(self):
        self.edit("change.md", "AC-2", "AC-1")
        self.expect("defined more than once", "plan")

    def test_uncovered_criterion(self):
        self.edit("plan.yaml", "covers: [AC-2]", "covers: []")
        self.expect("AC-2: no task covers it", "plan")

    def test_unknown_criterion(self):
        self.edit("plan.yaml", "covers: [AC-2]", "covers: [AC-2, AC-9]")
        self.expect("unknown criterion AC-9", "plan")

    def test_cycle(self):
        self.edit("plan.yaml", "depends_on: []", "depends_on: [task-1.2]")
        self.expect("dependency cycle", "plan")

    def test_duplicate_yaml_key(self):
        self.edit("plan.yaml", "status: done", "status: todo\n      status: done")
        self.expect("duplicate key", "plan")

    def test_no_validation(self):
        self.edit("plan.yaml", "validation: go test ./...", "validation: ''")
        self.expect("no validation", "plan")

    def test_migration_without_rollback(self):
        self.write("route.md", "route: migration\n")
        self.write("migration.md", "## Rollback plan\n{What we do if step N fails.}\n\n## Risks\n")
        self.expect("Rollback plan", "plan")

    def test_migration_without_design_doc(self):
        self.write("route.md", "route: migration\n")
        self.expect("migration.md is missing", "plan")

    def test_missing_evidence_row(self):
        self.edit("converge.md", "| AC-2 | cancel_test.go: TestNoRefund/refused | ok |\n", "")
        self.expect("AC-2 has no evidence row")

    def test_converged_with_gap(self):
        self.edit("converge.md", "TestNoRefund/refused | ok", "TestNoRefund/refused | missing")
        self.expect("CONVERGED, but AC-2")

    def test_invented_test_name(self):
        self.edit("converge.md", "TestAtShipTime", "TestInvented")
        self.expect("TestInvented not found")

    def test_stale_evidence_committed(self):
        (self.repo / "cancel.go").write_text("package x // changed\n")
        self.commit()
        self.expect("evidence is stale")

    def test_stale_evidence_uncommitted(self):
        (self.repo / "cancel.go").write_text("package x // changed\n")
        self.expect("evidence is stale")

    def test_converged_with_open_task(self):
        self.edit("plan.yaml", "covers: [AC-2]\n      validation: go test ./...\n      status: done",
                  "covers: [AC-2]\n      validation: go test ./...\n      status: todo")
        self.expect("CONVERGED, but task-1.2 is todo")


if __name__ == "__main__":
    unittest.main()
