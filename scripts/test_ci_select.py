"""Regression tests for CI selection using a Git history and a stub GitHub API."""

import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest


SCRIPTS = Path(__file__).resolve().parent


class CISelectTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        temp = tempfile.TemporaryDirectory()
        cls.addClassCleanup(temp.cleanup)
        cls.root = Path(temp.name)
        (cls.root / "scripts").mkdir()
        for name in ("ci_select.sh", "ci_changed_paths.sh", "affected_packages.sh", "affected_packages.py"):
            shutil.copy2(SCRIPTS / name, cls.root / "scripts" / name)
        gh = cls.root / "gh"
        gh.write_text('#!/bin/bash\nprintf "%s\\n" "$TEST_SUCCESSFUL_HEADS"\nexit "$TEST_GH_EXIT"\n')
        gh.chmod(0o755)
        cls.git("init", "-q")
        cls.write("go.mod", "module example.com/deck\n\ngo 1.26\n")
        cls.write("cmd/json2pptx/main.go", "package main\nfunc main() {}\n")
        # The selector rejects an implausibly small inventory.
        for i in range(20):
            cls.write(f"pkg{i}/pkg.go", f"package pkg{i}\n")
        cls.write("svggen/go.mod", "module example.com/drawing\n\ngo 1.26\n")
        cls.write("svggen/draw.go", "package drawing\n")
        cls.write("beads/issues.jsonl", "")
        cls.green = cls.commit("green baseline")

        cls.write("cmd/json2pptx/main.go", "package main\nfunc main() { println(1) }\n")
        cls.write("svggen/draw.go", "package drawing\nfunc Draw() {}\n")
        cls.failed = cls.commit("failed code change")

        cls.write("beads/issues.jsonl", "{}\n")
        cls.head = cls.commit("beads-only follow-up")

        cls.git("checkout", "-qb", "divergent", cls.green)
        cls.write("divergent.txt", "from a force-pushed branch\n")
        cls.divergent = cls.commit("unrelated successful run")
        cls.git("checkout", "-q", "--detach", cls.head)

    @classmethod
    def git(cls, *args):
        return subprocess.check_output(
            ["git", "-c", "user.name=CI test", "-c", "user.email=ci@example.org",
             "-c", "commit.gpgsign=false", *args], cwd=cls.root, text=True,
        ).strip()

    @classmethod
    def write(cls, file, contents):
        path = cls.root / file
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(contents)

    @classmethod
    def commit(cls, message):
        cls.git("add", ".")
        cls.git("commit", "-qm", message)
        return cls.git("rev-parse", "HEAD")

    def select(self, *successful_heads, event="push", gh_exit=0, pr_base=""):
        env = dict(
            os.environ, PATH=f"{self.root}{os.pathsep}{os.environ['PATH']}",
            GITHUB_REPOSITORY="example/deck", GITHUB_SHA=self.head,
            EVENT=event, PR_BASE=pr_base, TEST_GH_EXIT=str(gh_exit),
            TEST_SUCCESSFUL_HEADS="\n".join(successful_heads), GOWORK="off",
        )
        result = subprocess.run(
            ["bash", "scripts/ci_select.sh"], cwd=self.root, env=env,
            check=True, capture_output=True, text=True,
        )
        return dict(line.split("=", 1) for line in result.stdout.splitlines())

    def test_failed_code_change_survives_beads_only_followup(self):
        out = self.select(self.head, self.divergent, self.green)
        for key in ("go", "svggen", "build", "cmd", "render"):
            self.assertEqual(out[key], "true", key)
        self.assertEqual(out["all"], "false")
        self.assertEqual(out["svggen_packages"], "example.com/drawing")

    def test_green_beads_only_range_stays_inert(self):
        out = self.select(self.failed)
        for key in ("go", "svggen", "build", "all", "cmd", "corpus", "render"):
            self.assertEqual(out[key], "false", key)
        self.assertEqual(out["svggen_packages"], "")

    def test_missing_base_and_api_failure_run_everything(self):
        for heads, exit_code in (((), 0), ((self.divergent,), 0), ((self.failed,), 1)):
            with self.subTest(heads=heads, exit_code=exit_code):
                out = self.select(*heads, gh_exit=exit_code)
                for key in ("go", "svggen", "build", "all", "cmd", "corpus", "render"):
                    self.assertEqual(out[key], "true", key)

    def test_pr_uses_base_tip_for_both_selectors(self):
        out = self.select(event="pull_request", pr_base=self.green)
        self.assertEqual(out["go"], "true")
        self.assertEqual(out["cmd"], "true")
        self.assertEqual(out["svggen_packages"], "example.com/drawing")


if __name__ == "__main__":
    unittest.main()
