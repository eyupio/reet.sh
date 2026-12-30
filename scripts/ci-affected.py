#!/usr/bin/env python3
"""Print the Go packages whose tests a change can affect, one a line, for a pull request's Go shards.

    scripts/ci-affected.py BASE        what differs between the commit BASE and HEAD

A package is affected when it, or anything it or its tests import, changed, or when its tests name the changed file (some
read the web client's sources, the docs or another package). A file that is none of Go's, the web client's or prose, such
as go.mod or the Dockerfile, affects every package. Pushes to main and releases do not use this: they run everything.
"""

import os
import re
import subprocess
import sys

# Only a test that names one of these can notice that it changed.
NAMED_ONLY = ("web/", "docs/", "changelog.d/", "brand/", "hooks/", "overrides/", ".github/", "mkdocs.yml", "LICENSE")
# These decide what runs, so a change to one runs everything.
RUNS_EVERYTHING = ("scripts/ci-affected.py", "scripts/ci-go-shard.sh", ".github/workflows/image.yml")
UPWARD = re.compile(r'"(\.\./[^"]+)"')
JOINED = re.compile(r'"\.\."(?:,\s*"[^"]+")+')


def run(*args):
    return subprocess.run(args, check=True, capture_output=True, text=True).stdout


def test_reads(directory):
    """The text of a package's tests, and the paths outside the package that they spell out."""
    text = ""
    for name in sorted(os.listdir(directory)):
        if name.endswith("_test.go"):
            with open(os.path.join(directory, name), encoding="utf-8") as handle:
                text += handle.read()
    spelled = UPWARD.findall(text)
    spelled += ["/".join(re.findall(r'"([^"]+)"', joined)) for joined in JOINED.findall(text)]
    # A pattern such as ../terminalagent/*.go stands for the directory it looks in.
    paths = {os.path.normpath(os.path.join(directory, path.split("*")[0])) for path in spelled}
    return text, {path for path in paths if not path.startswith("..") and path != "."}


def affected(changed, packages, reads):
    """packages: directory -> the directories it and its tests import. reads: directory -> test_reads."""
    hit = set()
    for path in changed:
        owner = os.path.dirname(path)
        while owner and owner not in packages:
            owner = os.path.dirname(owner)
        if path in RUNS_EVERYTHING:
            return set(packages)
        in_go = path.startswith(("cmd/", "internal/", "scripts/")) or path.endswith(".go")
        if in_go and owner:
            hit |= {directory for directory, imports in packages.items() if directory == owner or owner in imports}
        elif not path.startswith(NAMED_ONLY) and not path.endswith(".md"):
            return set(packages)
        name = os.path.basename(path)
        for directory, (text, paths) in reads.items():
            if name in text or any(path == read or path.startswith(read + "/") for read in paths):
                hit.add(directory)
    return hit


def main():
    if len(sys.argv) != 2:
        print("usage: ci-affected.py BASE", file=sys.stderr)
        return 2
    changed = run("git", "diff", "--name-only", "--no-renames", sys.argv[1], "HEAD").splitlines()
    module = run("go", "list", "-m").strip()
    deps, tests = {}, {}
    form = '{{.ImportPath}}|{{join .Deps " "}}|{{join .TestImports " "}} {{join .XTestImports " "}}'
    for line in run("go", "list", "-f", form, "./...").splitlines():
        name, imported, tested = line.split("|")
        deps[name], tests[name] = set(imported.split()), set(tested.split())

    def directory(name):
        return name[len(module) + 1:] or "."

    packages = {}
    for name in deps:
        needs = deps[name] | tests[name]
        for test in tests[name]:
            needs |= deps.get(test, set())
        packages[directory(name)] = {directory(need) for need in needs if need in deps}
    reads = {path: test_reads(path) for path in packages}
    for path in sorted(affected(changed, packages, reads)):
        print(f"{module}/{path}" if path != "." else module)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
