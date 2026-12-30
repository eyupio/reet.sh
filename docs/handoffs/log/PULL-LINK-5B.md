## PULL-LINK-5B: a finished pipeline links its pull request where it says to check it (28 December 2026)

Found in the real issue run (ISSUES-REAL-5B). The page said "Every stage is done. Check the result", and the only link to the
result was in the **GitHub** block below the handover. That block is read from the pipeline's machine, so it is not there
once a microVM is destroyed.

- `pullLink` in `web/src/lib/factory/githubFacts.ts` gives the pull request GitHub named. Without one it takes the address in
  the stages' handovers. Those are an agent's words, so it takes only a github.com pull request, not one cut short, and none
  when they name two.
- The link says the repository and number, so an address in another repository is seen before it is opened.
- Only finished and stopped pipelines have it. Nothing new is stored or asked of a machine.

Known limit: a handover that names no address, or two, has no link once the machine is gone.

Tests: `githubFacts.test.mjs` and the browser suite `gaffer-factory`. No microVM code is changed.
