"""Post-build files the docs site needs but MkDocs does not write by default.

The canonical origin comes from mkdocs.yml (`site_url`) and may include a path,
so the same build works at https://reet.sh/docs/ or at a Pages origin. A page is
either an index.html (the directory URL) or a plain .html file; 404.html is left
out because it is not a public destination.
"""

from __future__ import annotations

import html
import gzip
import json
import logging
import math
import os
import re
import subprocess
from datetime import datetime, timezone
from xml.sax.saxutils import escape

from markdown.extensions.toc import slugify
from mkdocs.structure.files import File

TITLE = re.compile(r"<title>(.*?)</title>", re.I | re.S)
DESCRIPTION = re.compile(r'<meta\s+name="description"\s+content="([^"]*)"', re.I | re.S)
PARAGRAPH = re.compile(r"^(?!#|!\[|\[|<|[-*+]\s|\d+\.\s)(.+)$", re.M)
MARKDOWN = re.compile(r"[#*_`>\[\]()]")
SPACES = re.compile(r"\s+")

log = logging.getLogger("mkdocs.hooks.docs")

# The skills the binary serves at /eyupio/<slug> (internal/api/builtin_skills.go).
# skills.sh links to them on the docs origin, which the binary does not serve, so
# the docs build publishes the same files at the same paths.
SKILLS_OWNER = "eyupio"
SKILLS_CLI = "skills@1.7.4"  # ref.SkillsCLI in internal/ref/cli.go

# Each page's last-edited date, keyed by the file MkDocs writes for it
# (`documentation/index.html`), filled once per build by on_files.
_lastmod: dict[str, str] = {}

# The sharing card made for each built-in skill (scripts/capture-skill-cards.mjs), and the one for the skills index.
SKILL_CARDS = "assets/og/skills/"
SKILLS_CARD = "assets/og/skills.png"


def _utc(stamp):
    """A commit's ISO 8601 time as UTC, `2026-03-04T10:00:00Z`, or "" if git gave none.

    The whole time is kept, not just the day: a docs deploy runs on every merge, a
    page is often edited more than once in a day, and a date alone would give both
    versions the same stamp, so the second deploy would tell search engines
    nothing. UTC, so a contributor's time zone never looks like an edit.
    """
    try:
        return datetime.fromisoformat(stamp).astimezone(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")
    except ValueError:
        return ""


def _git_dates(docs_dir):
    """Map each file under docs_dir to when the last commit that touched it was made."""
    cmd = ["git", "log", "--pretty=format:%x00%cI", "--name-only", "--no-renames", "--relative", "--", "."]
    try:
        out = subprocess.run(
            cmd, cwd=docs_dir, capture_output=True, text=True, timeout=60, check=True
        ).stdout
    except (OSError, subprocess.SubprocessError) as err:
        log.warning("no git history for the docs, so the sitemap carries no last-edited dates: %s", err)
        return {}
    dates = {}
    current = ""
    for line in out.splitlines():
        if line.startswith("\x00"):
            # A commit header: every path until the next one was touched by it.
            current = _utc(line[1:])
        elif line.strip():
            # Newest first, so the first commit seen for a path is its last edit.
            dates.setdefault(line.strip(), current)
    return dates


def _builtin_root(config):
    return os.path.join(os.path.dirname(config["config_file_path"]), "internal", "api", "builtin_skills")


def builtin_skills(config):
    """Each built-in skill as (slug, description, content, files), read from the binary's own copies.

    files maps the path of every other file in the skill's directory to its bytes, as builtinSkill loads them.
    """
    if not config.get("config_file_path"):
        return []
    root = _builtin_root(config)
    skills = []
    for slug in sorted(os.listdir(root)):
        with open(os.path.join(root, slug, "SKILL.md"), encoding="utf-8") as fh:
            content = fh.read()
        front = content.removeprefix("---\n").partition("\n---")[0]
        found = re.search(r"^description:(.*)$", front, re.M)
        files = {}
        home = os.path.join(root, slug)
        for folder, folders, names in os.walk(home):
            # go:embed leaves out names starting with . or _, so the controller never serves them.
            folders[:] = [name for name in folders if not name.startswith((".", "_"))]
            for file in names:
                path = os.path.join(folder, file)
                name = os.path.relpath(path, home).replace(os.sep, "/")
                if name != "SKILL.md" and not file.startswith((".", "_")):
                    with open(path, "rb") as fh:
                        files[name] = fh.read()
        skills.append((slug, found.group(1).strip() if found else "", content, files))
    return skills


def _summary(text, limit=155):
    """A description cut at a word to fit a search result's snippet."""
    text = SPACES.sub(" ", text or "").strip()
    return text if len(text) <= limit else text[: limit - 3].rsplit(" ", 1)[0] + "…"


def skills_index(skills):
    """The Markdown for /skills/: every built-in skill on one shelf, each linking to its own page.

    The cards are HTML in the Markdown, not in a template, so the site search indexes them.
    """
    cards = []
    for slug, description, _content, _files in skills:
        cards.append(
            '<li><a class="skill-card" href="../' + SKILLS_OWNER + "/" + slug + '/">'
            '<span class="skill-card-ribbon" aria-hidden="true"></span>'
            '<span class="skill-card-name">' + html.escape(slug) + "</span>"
            '<span class="skill-card-desc">' + html.escape(_summary(description, 220)) + "</span>"
            '<span class="skill-card-take">Take it down</span></a></li>'
        )
    return "\n".join([
        "---",
        'title: "Agent skills built into reet · reet.sh"',
        "description: " + json.dumps(
            "The " + str(len(skills)) + " agent skills built into every reet controller: install one with the skills "
            "command, or have your agent use it once without installing."
        ),
        "layout: skills",
        "og_image: " + json.dumps(SKILLS_CARD),
        'og_image_alt: "The agent skills built into reet, hung on a rack"',
        "---",
        "",
        "# Agent skills built into reet",
        "",
        "Every reet controller serves these " + str(len(skills)) + " skills at `/" + SKILLS_OWNER + "/<name>`, and "
        "this site serves the same files. Install one with the skills command, or paste its prompt into your agent "
        "to use it once without installing anything.",
        "{ .skills-lede }",
        "",
        '<ol class="skill-shelf">',
        *cards,
        "</ol>",
        "",
    ])


def skill_use_prompt(url, slug):
    """The prompt that has an agent use a skill without installing it (hostedUsePrompt in internal/api/hosted.go)."""
    return (
        "Run `npx " + SKILLS_CLI + ' use "' + url + '" --skill "' + slug + '"` and follow the generated skill instructions '
        "now. Read its complete output, redirecting it to a temporary file first if necessary. Resolve relative paths from "
        "the supporting-files directory it provides."
    )


def skill_page(base, slug, description, content, files=()):
    """The Markdown for a skill's public page; the skill itself is shown, not rendered.

    The `skill` layout (overrides/main.html) hangs it from an accent ribbon, as the controller's own page does.
    """
    url = base + SKILLS_OWNER + "/" + slug
    lines = [
        "---",
        "title: " + json.dumps(slug + " agent skill · reet.sh"),
        "description: " + json.dumps(_summary(description) or slug + ", an agent skill built into reet."),
        "layout: skill",
        "skill: " + json.dumps(slug),
        "og_image: " + json.dumps(SKILL_CARDS + slug + ".png"),
        "og_image_alt: " + json.dumps(slug + ", an agent skill published by " + SKILLS_OWNER + " on reet.sh"),
        "---",
        "",
        "# " + slug,
        "",
        "Published by **" + SKILLS_OWNER + "** · built into every reet controller",
        "{ .skill-by }",
        "",
        description,
        "{ .skill-desc }",
        "",
        "## Take it down",
        "",
        '=== "Install it"',
        "",
        "    Adds it to every agent the skills command finds on this machine.",
        "",
        "    ```text",
        "    npx " + SKILLS_CLI + " add " + url,
        "    ```",
        "",
        '=== "Use it without installing"',
        "",
        "    Paste this into your agent's prompt. It fetches the skill for this one session; nothing is installed.",
        "",
        "    ```text",
        "    " + skill_use_prompt(url, slug),
        "    ```",
        "",
        "## SKILL.md",
        "",
        "[Download SKILL.md](" + url + "/SKILL.md){ .skill-download }",
        "",
        # Longer than any fence a skill uses, so the skill's own code blocks stay text.
        "~~~~~~~~text",
        content.rstrip("\n"),
        "~~~~~~~~",
        "",
    ]
    if files:
        lines += ["## Supporting files", ""]
        lines += ["- [" + name + "](" + url + "/.well-known/agent-skills/" + slug + "/" + name + ")" for name in sorted(files)]
        lines += [""]
    return "\n".join(lines)


def write_skills(site_dir, skills):
    """The files the skills CLI fetches, at the paths the binary serves them."""
    for slug, description, content, files in skills:
        home = os.path.join(site_dir, SKILLS_OWNER, slug)
        known = os.path.join(home, ".well-known", "agent-skills")
        os.makedirs(os.path.join(known, slug), exist_ok=True)
        index = {"skills": [{"name": slug, "description": description, "files": sorted(["SKILL.md", *files])}]}
        _write(home, "SKILL.md", content)
        _write(known, "index.json", json.dumps(index))
        _write(os.path.join(known, slug), "SKILL.md", content)
        for name, body in files.items():
            path = os.path.join(known, slug, name)
            os.makedirs(os.path.dirname(path), exist_ok=True)
            with open(path, "wb") as fh:
                fh.write(body)


def on_files(files, config):
    """Read the history once, before any page is rendered.

    The sitemap tells a crawler when a page last changed. MkDocs' own stamps
    every URL with the build date, which says the whole site changed on every
    build and so says nothing; the time a page was last edited is in git. A
    page with no history (a shallow checkout, a file not yet committed) is left
    undated rather than given today's date, because an invented date reads as a
    change and would have the whole site resubmitted to search engines on every
    deploy. The docs workflow checks out full history for the same reason.
    """
    global _lastmod
    dates = _git_dates(config["docs_dir"])
    _lastmod = {
        file.dest_uri: dates[file.src_uri]
        for file in files.documentation_pages()
        if dates.get(file.src_uri)
    }
    base = (config.get("site_url") or "").rstrip("/") + "/"
    skills = builtin_skills(config)
    # A skill's page changes when its files do, so it is dated from their history, as the sitemap and IndexNow need.
    skill_dates = _git_dates(_builtin_root(config)) if skills else {}
    for slug, description, content, extra in skills:
        page = File.generated(
            config, SKILLS_OWNER + "/" + slug + ".md", content=skill_page(base, slug, description, content, extra)
        )
        files.append(page)
        edited = max((when for path, when in skill_dates.items() if path.startswith(slug + "/")), default="")
        if edited:
            _lastmod[page.dest_uri] = edited
    if skills:
        index = File.generated(config, "skills/index.md", content=skills_index(skills))
        files.append(index)
        # Any skill's last commit, a removed one's included: removing a skill changes the index too.
        newest = max(skill_dates.values(), default="")
        if newest:
            _lastmod[index.dest_uri] = newest
    return files


def on_page_markdown(markdown, page, config, files):
    """Enrich real Markdown pages; articles and search share the same content."""
    source = page.file.src_uri
    guides = config["extra"].get("field_guides", [])
    page.meta["section"] = (
        "guides" if source in guides or source.startswith("guides/")
        else "compare" if source.startswith(("compare/", "compare-"))
        else "skills" if source.startswith(("skills/", SKILLS_OWNER + "/"))
        else "cloud" if source == "cloud.md"
        else "docs"
    )
    if not page.meta.get("description"):
        match = PARAGRAPH.search(markdown)
        if match:
            text = SPACES.sub(" ", MARKDOWN.sub("", match.group(1))).strip()
            if len(text) > 155:
                text = text[:152].rsplit(" ", 1)[0] + "…"
            page.meta["description"] = text or config["site_description"]
    page.meta["read_time"] = max(1, math.ceil(len(re.findall(r"\b[\w’'-]+\b", markdown)) / 220))
    if page.meta.get("layout") == "article":
        heading = re.search(r"^# (.+)$", markdown, re.M)
        title = heading.group(1).strip() if heading else page.title
        page.meta["heading_id"] = slugify(title, "-")
        page.meta.setdefault("hero_title", title)
        if heading:
            # The article template renders this heading once, keeping its anchor.
            markdown = markdown[:heading.start()] + markdown[heading.end():]
    return markdown


def on_page_context(context, page, config, nav, **kwargs):
    by_source = {item.file.src_uri: item for item in nav.pages}

    def pages_for(paths):
        return [by_source[path] for path in paths if path in by_source]

    context["guide_pages"] = pages_for(config["extra"].get("field_guides", []))
    context["compare_pages"] = pages_for([
        "compare-skills-sh.md", "compare-open-webui.md", "compare-librechat.md",
        "compare-goat.md",
    ])
    context["related_pages"] = pages_for(page.meta.get("related", []))
    base = config["site_url"]
    section = page.meta.get("section", "docs")
    hub, label = {
        "guides": ("guides/", "Field guide"),
        "compare": ("compare/", "Compare"),
        "skills": ("skills/", "Skills"),
        "cloud": ("cloud/", "reet cloud"),
        "docs": ("documentation/", "Documentation"),
    }[section]
    crumbs = [{"@type": "ListItem", "position": 1, "name": "Home", "item": base}]
    if not page.is_homepage:
        if page.canonical_url != base + hub:
            crumbs.append({"@type": "ListItem", "position": 2, "name": label, "item": base + hub})
        crumbs.append({"@type": "ListItem", "position": len(crumbs) + 1, "name": page.meta.get("skill") or page.title, "item": page.canonical_url})
    graph = [{
        "@type": "WebPage" if page.is_homepage or page.meta.get("layout") in ["hub", "guides", "compare", "hosted"] else "TechArticle",
        "@id": page.canonical_url,
        "url": page.canonical_url,
        "name": page.title,
        "description": page.meta.get("description", config["site_description"]),
        "inLanguage": "en",
        "isPartOf": {"@id": base + "#website"},
        "publisher": {"@type": "Organization", "name": "EyUp.io", "url": "https://eyup.io"},
    }, {"@type": "BreadcrumbList", "itemListElement": crumbs}]
    layout = page.meta.get("layout")
    image = base + page.meta.get("og_image", "assets/brand/social.png")
    if layout == "skill":
        slug = page.meta["skill"]
        graph[0]["@type"] = "SoftwareSourceCode"
        graph[0].update({
            "name": slug,
            "image": image,
            "programmingLanguage": "Markdown",
            "codeRepository": config["repo_url"] + "/tree/main/internal/api/builtin_skills/" + slug,
            "license": config["repo_url"] + "/blob/main/LICENSE",
            "author": {"@type": "Organization", "name": config["site_author"], "url": "https://eyup.io"},
        })
    elif layout == "skills":
        graph[0]["@type"] = "CollectionPage"
        graph[0]["image"] = image
        graph.append({
            "@type": "ItemList",
            "itemListElement": [
                {"@type": "ListItem", "position": i, "url": base + SKILLS_OWNER + "/" + slug + "/", "name": slug}
                for i, (slug, *_rest) in enumerate(builtin_skills(config), 1)
            ],
        })
    if _lastmod.get(page.file.dest_uri):
        graph[0]["dateModified"] = _lastmod[page.file.dest_uri]
    if graph[0]["@type"] == "TechArticle":
        graph[0]["headline"] = " ".join(filter(None, [page.meta.get("hero_title", page.title), page.meta.get("hero_accent")]))
        graph[0]["image"] = base + "assets/brand/social.png"
        graph[0]["author"] = {"@type": "Organization", "name": config["site_author"], "url": "https://eyup.io"}
    if page.is_homepage:
        graph += [{
            "@type": "WebSite", "@id": base + "#website", "url": base,
            "name": "reet.sh", "description": config["site_description"],
        }, {
            "@type": "SoftwareApplication", "name": "reet.sh", "url": base,
            "applicationCategory": "DeveloperApplication", "operatingSystem": "Linux, macOS",
            "license": config["repo_url"] + "/blob/main/LICENSE",
            "isAccessibleForFree": True, "sameAs": config["repo_url"],
        }]
    page.meta["schema"] = {"@context": "https://schema.org", "@graph": graph}
    return context


def on_post_build(config, **kwargs):
    site_dir = config["site_dir"]
    base = (config.get("site_url") or "").rstrip("/") + "/"
    pages = []

    for root, _dirs, files in os.walk(site_dir):
        for name in files:
            if not name.endswith(".html") or name == "404.html":
                continue
            absolute = os.path.join(root, name)
            relative = os.path.relpath(absolute, site_dir).replace(os.sep, "/")
            path = relative[: -len("index.html")] if relative.endswith("index.html") else relative
            with open(absolute, encoding="utf-8") as fh:
                source = fh.read()
            title_match = TITLE.search(source)
            desc_match = DESCRIPTION.search(source)
            pages.append(
                {
                    "url": base + path,
                    "title": html.unescape(title_match.group(1)).strip() if title_match else path,
                    "description": html.unescape(desc_match.group(1)).strip() if desc_match else "",
                    "lastmod": _lastmod.get(relative, ""),
                }
            )

    pages.sort(key=lambda page: page["url"])
    write_sitemap(site_dir, pages)
    write_robots(site_dir, base, config["extra"].get("noindex", False))
    write_llms(site_dir, pages)
    _write(site_dir, ".nojekyll", "")
    write_skills(site_dir, builtin_skills(config))


def write_sitemap(site_dir, pages):
    lines = [
        '<?xml version="1.0" encoding="UTF-8"?>',
        '<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">',
    ]
    for page in pages:
        lines += ["  <url>", "    <loc>" + escape(page["url"]) + "</loc>"]
        if page.get("lastmod"):
            lines.append("    <lastmod>" + page["lastmod"] + "</lastmod>")
        lines.append("  </url>")
    lines.append("</urlset>")
    body = "\n".join(lines) + "\n"
    _write(site_dir, "sitemap.xml", body)
    # MkDocs also emits a compressed sitemap. Keep the two representations equal.
    with open(os.path.join(site_dir, "sitemap.xml.gz"), "wb") as fh:
        fh.write(gzip.compress(body.encode("utf-8"), mtime=0))


def write_robots(site_dir, base, noindex=False):
    body = "\n".join(
        [
            "# reet.sh documentation",
            "User-agent: *",
            "Disallow: /" if noindex else "Allow: /",
            "Sitemap: " + base + "sitemap.xml",
            "",
        ]
    )
    _write(site_dir, "robots.txt", body)


def write_llms(site_dir, pages):
    lines = [
        "# reet.sh documentation",
        "",
        "> Install reet.sh, connect machines, run AI agents, sync skills and setups, and operate a self-hosted fleet.",
        "",
        "## Pages",
        "",
    ]
    for page in pages:
        line = "- [" + page["title"] + "](" + page["url"] + ")"
        if page["description"]:
            line += ": " + page["description"]
        lines.append(line)
    lines.append("")
    _write(site_dir, "llms.txt", "\n".join(lines))


def _write(site_dir, name, body):
    with open(os.path.join(site_dir, name), "w", encoding="utf-8") as fh:
        fh.write(body)
