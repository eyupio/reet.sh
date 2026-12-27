# Runner facts

Read from GitHub's documentation in December 2026. Sizes, limits and prices move: check the linked page before you
quote one to the user.

## GitHub-hosted

| Label | Public repository | Private repository | US$ a minute (private) |
| --- | --- | --- | --- |
| `ubuntu-latest`, `ubuntu-24.04` (x64) | 4 CPUs, 16 GB, free | 2 CPUs, 8 GB | 0.006 |
| `ubuntu-24.04-arm` | 4 CPUs, 16 GB, free | 2 CPUs, 8 GB | 0.005 |
| `ubuntu-slim` | 1 CPU, 5 GB, free | the same | 0.002 |
| `windows-latest` | 4 CPUs, 16 GB, free | 2 CPUs, 8 GB | 0.010 |
| `macos-latest` (arm64) | 3 CPUs, 7 GB, free | the same | 0.062 |

[Sizes](https://docs.github.com/en/actions/reference/runners/github-hosted-runners),
[prices](https://docs.github.com/en/billing/reference/actions-runner-pricing),
[limits](https://docs.github.com/en/actions/reference/limits).

- **The same Ubuntu or Windows label is half the size in a private repository.** Take worker counts from `nproc`, not
  from a guide.
- **Every job is rounded up to a whole minute.** Six 20-second jobs cost six minutes; one job with six steps costs two.
  Steps can run side by side inside a job with `parallel:`, on one checkout and one install. They share its CPUs, so this
  suits steps that use one core or wait on the network.
- **Jobs at a time, over the whole account**: Free 20, Pro 40, Team 60, Enterprise 500; macOS 5 (Enterprise 50). Shards
  beyond that queue, and hold up other repositories.
- `ubuntu-slim` suits `plan` and the gate, at a third of the price: it has git, jq and gh. It stops a job at 15 minutes
  and cannot run Docker.
- Move jobs off macOS and Windows runners unless they need that system. On a pull request run the system that the
  product ships on, and the full matrix on the default branch. Say that other faults now show after the merge.
- The x64 Ubuntu images already hold Chrome, Firefox, Node, Docker, Postgres and MySQL (arm64 has no Chrome, and
  `ubuntu-slim` has no browser or database). Look at the image's list before you install something. The databases are off:
  `sudo systemctl start postgresql.service` can beat pulling a service container.
- **Larger runners** (Team and Enterprise Cloud, 2 to 96 CPUs) are billed even in public repositories, at about the same
  price per CPU. Twice the CPUs costs the same if the step takes half the time, and more if it does not. They may start
  more slowly than standard ones.

**Cost of a split** in a private repository: `extra shards x set-up minutes x price x runs a month`. Six more shards
with two minutes of set-up, 400 runs a month: 6 x 2 x 0.006 x 400 = $28.80 a month. The plan's included usage pays
first (Free $12 a month, Pro and Team $18, Enterprise Cloud $300). Give the user that sum and the minutes saved, and
let them choose.

## Self-hosted

- **Waiting is usually the cost.** Count slots, and jobs per pull request. If one pull request wants more slots than
  there are, more shards make it slower. If you cannot find out the slots, split into two or three and tell the user
  which number to change. Remove work, merge short jobs, send short ones to hosted runners, or add capacity.
- **Look at the host.** Group a job's run time by `runner_name`. Four shards on one machine slow each other down, and
  fewer slots on each host can finish sooner.
- In a container with a CPU quota, Node, Python and `nproc` still report all the host's CPUs (the JVM, Rust, and Go
  from 1.25 read the quota). Set workers yourself: `--maxWorkers=2`, `-n 2`, `make -j2`, `GOMAXPROCS=2` for an older
  Go. Node takes its heap from the container's memory, so set `NODE_OPTIONS=--max-old-space-size` on the step that
  needs it.
- Memory-backed `/tmp` is fast but fills up. Point a compiler's temporary folder at the disk if a link step fails with
  "no space left on device".
- Runners are often missing what hosted images have (Docker, browsers, fonts). Check for a tool before installing it, or
  put it in the runner image.
- A runner with automatic updates off, common in container images, stops getting jobs 63 days after a newer version
  comes out, or at once for a critical security update. It looks like a slow queue.
- Anyone who can open a pull request from a fork can run code on the machine. A `runs-on` that sends forks elsewhere
  does not stop it, because the fork can edit that line. The controls are the setting that requires approval for
  outside contributors, and runner groups. Only the user can check them, so put it in the report.

## Fair comparison

Time on the same label varies with the host and the hour, so compare medians of at least 10 runs, first attempts only,
like with like: full runs with full runs, busy days with busy days. When the queue differs, compare running time alone.
