#!/usr/bin/env python3
"""Where a pull request's time goes in GitHub Actions: waiting for a runner, or running, and in which job and step.

    python3 ci-timings.py --repo OWNER/NAME [--heads 20] [--event pull_request] [--branch NAME]
                          [--created 2026-01-01..2026-01-14] [--save FILE]
    python3 ci-timings.py --from FILE        read what --save wrote, with no network

It only reads, through `gh api` (REST, so any signed-in gh will do). It takes the newest commits whose runs have all
finished, first attempts only, leaves out commits with a cancelled run, and counts every workflow that ran on the commit. A
run that began over five minutes after the commit's first is left out: closing or labelling a pull request starts those.
Run it before a change and again after, with --created, and compare like with like: the same event, and enough commits.
A merge queue's runs have an event of their own (merge_group), and so has the default branch (push).
"""

import argparse
import json
import re
import signal
import subprocess
import sys
from collections import defaultdict
from concurrent.futures import ThreadPoolExecutor
from datetime import datetime
from math import ceil
from statistics import median
from urllib.parse import urlencode


def api(path):
    done = subprocess.run(["gh", "api", path], capture_output=True, text=True)
    if done.returncode:
        sys.exit(f"gh api {path}: {done.stderr.strip() or done.stdout.strip()}")
    return json.loads(done.stdout)


def at(text):
    return datetime.fromisoformat(text.replace("Z", "+00:00")).timestamp()


def fetch(repo, heads, event, branch, created):
    """Finished runs, grouped by commit, newest first, each with its jobs."""
    query = urlencode({k: v for k, v in {"event": event, "per_page": 100, "branch": branch, "created": created}.items() if v})
    groups, page = {}, 1
    while page <= 10:  # GitHub answers a filtered listing with 1,000 runs at most
        runs = api(f"repos/{repo}/actions/runs?{query}&page={page}")["workflow_runs"]
        for run in runs:
            groups.setdefault(run["head_sha"], []).append(run)
        # One group more than asked for: the oldest may go on over the page.
        if len(runs) < 100 or sum(map(usable, groups.values())) > heads:
            break
        page += 1
    chosen = {}
    for sha, runs in groups.items():
        if len(chosen) < heads and usable(runs):
            chosen[sha] = opening(runs)

    def add_jobs(run):
        run["jobs"], number = [], 1
        while True:
            part = api(f"repos/{repo}/actions/runs/{run['id']}/attempts/1/jobs?per_page=100&page={number}")["jobs"]
            run["jobs"] += part
            if len(part) < 100:
                return
            number += 1

    with ThreadPoolExecutor(8) as pool:
        list(pool.map(add_jobs, (run for runs in chosen.values() for run in runs)))
    out = []
    for sha, runs in chosen.items():
        keep = ("id", "name", "path", "created_at", "conclusion", "run_attempt")
        fields = ("name", "conclusion", "created_at", "started_at", "completed_at", "labels", "steps")
        out.append({"sha": sha, "runs": [{**{k: r.get(k) for k in keep}, "jobs": [{k: j.get(k) for k in fields} for j in r["jobs"]]} for r in runs]})
    return out


def opening(runs):
    """The runs that the push itself started: within five minutes of its first."""
    first = min(at(run["created_at"]) for run in runs)
    return [run for run in runs if at(run["created_at"]) - first <= 300]


def usable(runs):
    runs = opening(runs)
    return all(r["status"] == "completed" for r in runs) and not any(r["conclusion"] in ("cancelled", "action_required", "startup_failure") for r in runs)


def spread(values):
    values = sorted(values)
    return median(values), values[-(-9 * len(values) // 10) - 1]


def clock(seconds):
    seconds = round(seconds)
    return f"{seconds // 60}m{seconds % 60:02d}s"


def short(cell):
    # Names come from whoever opened the pull request: one line, no control characters.
    text = " ".join("".join(c if c.isprintable() else " " for c in str(cell)).split()).replace("|", "\\|")
    return text if len(text) <= 80 else text[:79] + "…"


def table(title, head, rows):
    print(f"\n## {title}\n\n| " + " | ".join(head) + " |\n|" + " --- |" * len(head))
    for row in rows:
        print("| " + " | ".join(short(cell) for cell in row) + " |")


def report(commits):
    walls, waits, runs_of, last, steps = [], defaultdict(list), defaultdict(list), defaultdict(int), defaultdict(list)
    path_wait, path_run, rerun, busy, pools, minutes = [], [], 0, [], defaultdict(list), defaultdict(int)
    for commit in commits:
        ran = []
        for run in commit["runs"]:
            rerun += (run.get("run_attempt") or 1) > 1 and bool(run["jobs"])  # no jobs in the first: it waited for approval
            for job in run["jobs"]:
                # GitHub gives a job cancelled in the queue a start and an end, as if it had run.
                if job["conclusion"] in (None, "skipped", "cancelled") or not (job["created_at"] and job["started_at"] and job["completed_at"]):
                    continue
                made, began, ended = at(job["created_at"]), at(job["started_at"]), at(job["completed_at"])
                name = f"{run['name']} / {job['name']}"
                # A job made after it began is GitHub's clock, not a wait.
                ran.append((ended, max(began, made), made, name, run["id"]))
                waits[name].append(max(0, began - made))
                runs_of[name].append(max(0, ended - began))
                label = ", ".join(job["labels"] or ["?"])
                pools[label].append(max(0, began - made))
                minutes[label] += max(1, ceil((ended - began) / 60))
                for step in job["steps"] or []:
                    if step.get("started_at") and step.get("completed_at") and step.get("conclusion") != "skipped":
                        steps[(name, step["name"])].append(at(step["completed_at"]) - at(step["started_at"]))
        if not ran:
            continue
        start = min(at(run["created_at"]) for run in commit["runs"]) if all(r.get("created_at") for r in commit["runs"]) else min(j[2] for j in ran)
        walls.append(max(j[0] for j in ran) - start)
        busy.append(sum(j[0] - j[1] for j in ran))
        # Back from the job that ended last, through the job of its run that it was waiting for.
        job, waited, worked = max(ran), 0, 0
        last[job[3]] += 1
        run_made = next(r.get("created_at") for r in commit["runs"] if r["id"] == job[4])
        if run_made:  # a concurrency group or an approval can hold a whole run back before its first job is made
            waited = max(0, min(j[2] for j in ran if j[4] == job[4]) - at(run_made))
        while job:
            waited, worked = waited + job[1] - job[2], worked + job[0] - job[1]
            before = [j for j in ran if j[4] == job[4] and j[0] <= job[2] + 5 and j[1] < job[1] and j is not job]
            job = max(before) if before else None
        path_wait.append(waited)
        path_run.append(worked)
    if not walls:
        sys.exit("No finished commit to measure. Widen --created, or try another --event.")
    print(f"# CI timings: {len(walls)} commits, median and 90th percentile\n")
    print(f"- From the first run's start to the last job's end: {' / '.join(map(clock, spread(walls)))}")
    print(f"- On the longest chain of jobs, waiting for a runner or for an earlier run: {' / '.join(map(clock, spread(path_wait)))}")
    print(f"- On the longest chain of jobs, running: {' / '.join(map(clock, spread(path_run)))}")
    print(f"- Runner time over all jobs: {' / '.join(map(clock, spread(busy)))}")
    print(f"- Runs that somebody started again: {rerun} (a sign of unstable tests or runners)")
    if len(walls) < 10:
        print(f"- Only {len(walls)} commits: call this a sample, not a baseline.")
    table("Which job ended last", ["Job", "Commits"], sorted(last.items(), key=lambda x: -x[1])[:8])
    order = sorted(runs_of, key=lambda n: -(median(runs_of[n]) + median(waits[n])))
    table("Jobs", ["Job", "Times", "Wait", "Wait p90", "Run", "Run p90"],
          [(n, len(runs_of[n]), *map(clock, spread(waits[n])), *map(clock, spread(runs_of[n]))) for n in order[:25]])
    if len(order) > 25:
        print(f"\n{len(order) - 25} shorter jobs left out.")
    table("Runner labels", ["Label", "Jobs", "Wait", "Wait p90", "Minutes a commit, each job rounded up"],
          [(n, len(v), *map(clock, spread(v)), round(minutes[n] / len(walls), 1)) for n, v in sorted(pools.items(), key=lambda x: -median(x[1]))])
    slow = sorted(steps, key=lambda k: -median(steps[k]))[:20]
    table("Slowest steps", ["Job", "Step", "Times", "Run", "Run p90"], [(*k, len(steps[k]), *map(clock, spread(steps[k]))) for k in slow])


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--repo")
    parser.add_argument("--heads", type=int, default=20)
    parser.add_argument("--event", default="pull_request")
    parser.add_argument("--branch")
    parser.add_argument("--created")
    parser.add_argument("--save")
    parser.add_argument("--from", dest="source")
    options = parser.parse_args()
    if options.source:
        with open(options.source, encoding="utf-8") as handle:
            commits = json.load(handle)
        if not (isinstance(commits, list) and all(isinstance(c, dict) and "runs" in c for c in commits)):
            sys.exit(f"{options.source} is not a file that --save wrote")
    elif options.repo and re.fullmatch(r"[\w.-]+/[\w.-]+", options.repo):
        commits = fetch(options.repo, options.heads, options.event, options.branch, options.created)
    else:
        parser.error("give --repo OWNER/NAME, or --from FILE")
    if options.save:
        with open(options.save, "w", encoding="utf-8") as handle:
            json.dump(commits, handle)
    report(commits)


if __name__ == "__main__":
    if hasattr(signal, "SIGPIPE"):  # so that "| head" ends quietly
        signal.signal(signal.SIGPIPE, signal.SIG_DFL)
    main()
