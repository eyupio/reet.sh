"""The dates the docs sitemap carries, and the sitemap it writes.

Run with: python -m unittest discover -s hooks -p '*_test.py'
"""

import json
import os
import shutil
import struct
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path
from types import SimpleNamespace

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

import docs  # noqa: E402
from mkdocs.config.defaults import MkDocsConfig  # noqa: E402
from mkdocs.structure.files import Files  # noqa: E402


def commit(repo: Path, date: str, message: str, files: dict[str, str]) -> None:
    for name, text in files.items():
        path = repo / name
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(text, encoding="utf-8")
    env = {
        **os.environ,
        "GIT_AUTHOR_NAME": "t",
        "GIT_AUTHOR_EMAIL": "t@example.com",
        "GIT_COMMITTER_NAME": "t",
        "GIT_COMMITTER_EMAIL": "t@example.com",
        "GIT_AUTHOR_DATE": date,
        "GIT_COMMITTER_DATE": date,
    }
    subprocess.run(["git", "add", "-A"], cwd=repo, check=True, env=env)
    subprocess.run(["git", "commit", "-q", "-m", message], cwd=repo, check=True, env=env)


class GitDates(unittest.TestCase):
    def setUp(self):
        self.repo = Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, self.repo, ignore_errors=True)
        subprocess.run(["git", "init", "-q", "-b", "main"], cwd=self.repo, check=True)
        commit(self.repo, "2026-01-02T10:00:00+00:00", "a", {"docs/a.md": "one"})
        commit(self.repo, "2026-02-03T10:00:00+00:00", "b", {"docs/guides/b.md": "one"})
        commit(self.repo, "2026-03-04T10:00:00+00:00", "a again", {"docs/a.md": "two"})
        commit(self.repo, "2026-05-05T10:00:00+00:00", "readme", {"README.md": "outside the docs"})

    def test_a_page_is_dated_by_its_last_edit_not_its_first(self):
        dates = docs._git_dates(str(self.repo / "docs"))
        self.assertEqual(dates["a.md"], "2026-03-04T10:00:00Z")

    def test_paths_are_relative_to_the_docs_directory(self):
        dates = docs._git_dates(str(self.repo / "docs"))
        self.assertEqual(dates["guides/b.md"], "2026-02-03T10:00:00Z")

    def test_a_change_outside_the_docs_does_not_date_anything(self):
        dates = docs._git_dates(str(self.repo / "docs"))
        self.assertNotIn("README.md", dates)
        self.assertEqual(set(dates), {"a.md", "guides/b.md"})

    def test_two_edits_on_the_same_day_get_different_stamps(self):
        # A docs deploy runs on every merge, and a page is often edited more than
        # once in a day. A date alone would give both versions the same lastmod and
        # the second deploy would tell engines nothing.
        commit(self.repo, "2026-06-01T09:00:00+00:00", "morning", {"docs/c.md": "one"})
        morning = docs._git_dates(str(self.repo / "docs"))["c.md"]
        commit(self.repo, "2026-06-01T10:00:00+00:00", "later", {"docs/c.md": "two"})
        later = docs._git_dates(str(self.repo / "docs"))["c.md"]
        self.assertNotEqual(morning, later)

    def test_a_stamp_is_in_utc_whatever_zone_the_commit_was_made_in(self):
        # The same moment must read the same, or a contributor's time zone would
        # look like an edit.
        commit(self.repo, "2026-06-02T12:00:00+02:00", "abroad", {"docs/d.md": "one"})
        self.assertEqual(docs._git_dates(str(self.repo / "docs"))["d.md"], "2026-06-02T10:00:00Z")

    def test_a_directory_with_no_history_gives_no_dates_rather_than_failing_the_build(self):
        with tempfile.TemporaryDirectory() as bare:
            self.assertEqual(docs._git_dates(bare), {})


class OnFiles(unittest.TestCase):
    def files(self, *pairs):
        pages = [SimpleNamespace(src_uri=src, dest_uri=dest) for src, dest in pairs]
        return SimpleNamespace(documentation_pages=lambda: pages)

    def test_a_page_is_dated_under_the_file_mkdocs_writes_for_it(self):
        repo = Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, repo, ignore_errors=True)
        subprocess.run(["git", "init", "-q", "-b", "main"], cwd=repo, check=True)
        commit(repo, "2026-03-04T10:00:00+00:00", "a", {"docs/documentation.md": "x", "docs/new.md": "x"})
        commit(repo, "2026-04-05T10:00:00+00:00", "b", {"docs/documentation.md": "y"})
        files = self.files(
            ("documentation.md", "documentation/index.html"),
            ("new.md", "new/index.html"),
            ("uncommitted.md", "uncommitted/index.html"),
        )
        docs.on_files(files, {"docs_dir": str(repo / "docs")})
        self.assertEqual(
            docs._lastmod,
            {"documentation/index.html": "2026-04-05T10:00:00Z", "new/index.html": "2026-03-04T10:00:00Z"},
        )

    def test_the_dates_of_one_build_do_not_leak_into_the_next(self):
        docs._lastmod = {"stale/index.html": "2020-01-01"}
        with tempfile.TemporaryDirectory() as bare:
            docs.on_files(self.files(), {"docs_dir": bare})
        self.assertEqual(docs._lastmod, {})


class Sitemap(unittest.TestCase):
    def written(self, pages):
        with tempfile.TemporaryDirectory() as site:
            docs.write_sitemap(site, pages)
            return Path(site, "sitemap.xml").read_text(encoding="utf-8")

    def test_a_dated_page_carries_its_last_edit(self):
        xml = self.written([{"url": "https://reet.sh/a/", "lastmod": "2026-03-04T10:00:00Z"}])
        self.assertIn("<loc>https://reet.sh/a/</loc>\n    <lastmod>2026-03-04T10:00:00Z</lastmod>", xml)

    def test_an_undated_page_is_listed_without_inventing_a_date(self):
        xml = self.written([{"url": "https://reet.sh/a/", "lastmod": ""}])
        self.assertIn("<loc>https://reet.sh/a/</loc>", xml)
        self.assertNotIn("lastmod", xml)



class SkillDates(unittest.TestCase):
    """Skill pages are dated from their files' history, so the sitemap and IndexNow see a skill change."""

    def test_skill_pages_and_the_index_are_dated_from_the_skills_history(self):
        repo = Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, repo, ignore_errors=True)
        subprocess.run(["git", "init", "-q", "-b", "main"], cwd=repo, check=True)
        skill = "---\nname: {0}\ndescription: The {0} skill.\n---\n"
        root = "internal/api/builtin_skills/"
        commit(repo, "2026-01-02T10:00:00+00:00", "a", {root + "a/SKILL.md": skill.format("a"), "docs/index.md": "# Home"})
        commit(repo, "2026-02-03T10:00:00+00:00", "b", {root + "b/SKILL.md": skill.format("b")})
        commit(repo, "2026-03-04T10:00:00+00:00", "b topic", {root + "b/work.md": "# Work"})
        commit(repo, "2026-04-05T10:00:00+00:00", "gone", {root + "gone/SKILL.md": skill.format("gone")})
        subprocess.run(["git", "rm", "-q", "-r", root + "gone"], cwd=repo, check=True)
        commit(repo, "2026-05-06T10:00:00+00:00", "remove gone", {})

        config = MkDocsConfig(config_file_path=str(repo / "mkdocs.yml"))
        config.load_dict({"site_name": "t", "site_url": "https://reet.sh/", "docs_dir": str(repo / "docs")})
        self.assertEqual(config.validate(), ([], []))
        config.plugins._current_plugin = None  # set by MkDocs while it runs a hook; File.generated reads it
        docs.on_files(Files([]), config)

        self.assertEqual(docs._lastmod["eyupio/a/index.html"], "2026-01-02T10:00:00Z")
        # A supporting file's edit dates its skill too.
        self.assertEqual(docs._lastmod["eyupio/b/index.html"], "2026-03-04T10:00:00Z")
        # Removing a skill changes the index, so the index takes that commit's date.
        self.assertEqual(docs._lastmod["skills/index.html"], "2026-05-06T10:00:00Z")


class BuiltinSkills(unittest.TestCase):
    def test_a_skill_is_published_where_the_skills_cli_looks_for_it(self):
        repo = Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, repo, ignore_errors=True)
        source = repo / "internal/api/builtin_skills/reet-demo/SKILL.md"
        source.parent.mkdir(parents=True)
        content = "---\nname: reet-demo\ndescription: Shows: a thing.\n---\n\n# Body\n"
        source.write_text(content, encoding="utf-8")
        skills = docs.builtin_skills({"config_file_path": str(repo / "mkdocs.yml")})
        topic = repo / "internal/api/builtin_skills/factory-demo/work.md"
        topic.parent.mkdir(parents=True)
        (topic.parent / "SKILL.md").write_text("---\nname: factory-demo\ndescription: Topics.\n---\n", encoding="utf-8")
        topic.write_text("# Work\n", encoding="utf-8")
        (topic.parent / "refs").mkdir()
        (topic.parent / "refs/shot.webp").write_bytes(b"\xff\x00")
        (topic.parent / "_drafts").mkdir()
        (topic.parent / "_drafts/a.md").write_text("not served\n", encoding="utf-8")
        (topic.parent / ".hidden.md").write_text("not served\n", encoding="utf-8")
        (topic.parent / "_draft.md").write_text("not served\n", encoding="utf-8")
        skills = docs.builtin_skills({"config_file_path": str(repo / "mkdocs.yml")})
        self.assertEqual(skills[1], ("reet-demo", "Shows: a thing.", content, {}))
        self.assertEqual(skills[0][3], {"refs/shot.webp": b"\xff\x00", "work.md": b"# Work\n"})

        site = repo / "site"
        docs.write_skills(str(site), skills)
        home = site / "eyupio/reet-demo"
        self.assertEqual((home / "SKILL.md").read_text(encoding="utf-8"), content)
        self.assertEqual((home / ".well-known/agent-skills/reet-demo/SKILL.md").read_text(encoding="utf-8"), content)
        self.assertEqual(
            json.loads((home / ".well-known/agent-skills/index.json").read_text(encoding="utf-8")),
            {"skills": [{"name": "reet-demo", "description": "Shows: a thing.", "files": ["SKILL.md"]}]},
        )
        # Topic files are served beside SKILL.md and listed, as the binary does (internal/api/hosted.go).
        known = site / "eyupio/factory-demo/.well-known/agent-skills"
        self.assertEqual((known / "factory-demo/work.md").read_text(encoding="utf-8"), "# Work\n")
        self.assertEqual(json.loads((known / "index.json").read_text(encoding="utf-8"))["skills"][0]["files"], ["SKILL.md", "refs/shot.webp", "work.md"])
        self.assertEqual((known / "factory-demo/refs/shot.webp").read_bytes(), b"\xff\x00")
        page = docs.skill_page("https://reet.sh/", *skills[1][:3])
        self.assertIn("add https://reet.sh/eyupio/reet-demo\n", page)
        # The skill's own headings stay inside the fence, so the page keeps one h1.
        self.assertIn("~~~~~~~~text\n" + content.rstrip("\n") + "\n~~~~~~~~\n", page)
        # It hangs from the skill layout, offers the prompt the controller's own page offers, and lists no files.
        self.assertIn("\nlayout: skill\n", page)
        self.assertIn('    Run `npx skills@1.7.4 use "https://reet.sh/eyupio/reet-demo" --skill "reet-demo"` and follow', page)
        self.assertNotIn("## Supporting files", page)
        topics = docs.skill_page("https://reet.sh/", *skills[0][:3], skills[0][3])
        self.assertIn(
            "## Supporting files\n\n- [refs/shot.webp](https://reet.sh/eyupio/factory-demo/.well-known/agent-skills/factory-demo/refs/shot.webp)\n- [work.md](https://reet.sh/eyupio/factory-demo/.well-known/agent-skills/factory-demo/work.md)\n",
            topics,
        )

    def test_the_skills_index_links_every_skill_and_shares_its_own_card(self):
        skills = [("reet-demo", "Shows: a thing.", "", {}), ("reet-other", "Does <b>another</b>.", "", {})]
        index = docs.skills_index(skills)
        self.assertIn("\nlayout: skills\n", index)
        self.assertIn('og_image: "assets/og/skills.png"', index)
        self.assertIn('href="../eyupio/reet-demo/"', index)
        # Descriptions are text, never markup.
        self.assertIn("Does &lt;b&gt;another&lt;/b&gt;.", index)
        self.assertEqual(index.count('class="skill-card"'), 2)

    def test_a_skill_page_shares_its_own_card_and_a_snippet_sized_description(self):
        page = docs.skill_page("https://reet.sh/", "reet-demo", "word " * 60, "body")
        self.assertIn('og_image: "assets/og/skills/reet-demo.png"', page)
        description = json.loads(next(line for line in page.splitlines() if line.startswith("description: "))[13:])
        self.assertLessEqual(len(description), 155)
        self.assertTrue(description.endswith("…"))

    def test_every_built_in_skill_has_a_sharing_card(self):
        # Run `node scripts/capture-skill-cards.mjs` after adding a built-in skill or changing its description.
        repo = Path(__file__).resolve().parent.parent
        cards = repo / "docs" / docs.SKILL_CARDS
        for slug in sorted(os.listdir(repo / "internal/api/builtin_skills")):
            with self.subTest(slug=slug):
                card = (cards / (slug + ".png")).read_bytes()
                self.assertEqual(struct.unpack(">II", card[16:24]), (1200, 630))
        self.assertTrue((repo / "docs" / docs.SKILLS_CARD).is_file())


if __name__ == "__main__":
    unittest.main()
