## NO-YOLO-2: a project's form offers "No YOLO in this project" (28 December 2026)

- The page for the server rule in [NO-YOLO-1](NO-YOLO-1.md). The checkbox is on Add and Edit, for any project. While it is
  ticked, Approvals reads Ask me and its YOLO option is off; unticking before a save brings the earlier choice back.
- `yoloRule` (`web/src/lib/vmHost.ts`), beside `isolationRule`, is the one sentence every place shows: the launch bar, Start
  an agent (its extra projects and a known GitHub repository too), the planning board and its composer, the session page,
  the hover card, New Factory outcome, and Factory's run, stage and approval controls. Turning YOLO off is never disabled.
- Start an agent stops at the press when a GitHub repository turns out to be such a project, and says the session now starts
  on Ask me. Without that it would have started in another mode than the one chosen.
- A stopped chat refused with `project_no_yolo` offers **Continue on Ask me** and no **Try again**. It is the existing
  Continue with history, which never carries YOLO.
- A refused Factory stage offers **Continue on Ask me** (`askMeInstead` in `factoryList.ts`): it sets the stage, or the run
  when there are no stages, to Ask me, then tries again. If the second step fails, the notice says the mode changed.
  The stage always gets an Ask me of its own, so a merge stage waits even on a run that merges by itself.
- Approving an agent's request for YOLO is held back by the project's rule only. The account's setting is read once as Factory
  opens, so the server answers for that.
- **Found on the way:** a chat's shared Terminal view took any 409 for "open elsewhere". `connection.ts` now shows the
  server's sentence for these two codes.

**MicroVM code touched:** none that makes, wakes or removes a VM. `vmHost.ts` has the one helper.

**Checked:** unit cases, and cases in ten existing browser suites, on fixtures, between them in light and dark, at 390 px and
desktop. The browser cases were run against the page without the change too, and failed; a long section stops at its first
failure, so its later assertions were not each shown to fail. Some unit assertions pass without it, as
guards: that continuations never carry YOLO, that a several-project refusal keeps the server's sentence, and those that the
unread code stays retryable.

**Not checked:** real agents, machines and microVMs, a physical phone, a screen reader. The notice after a machine restart
was confirmed by reading the code only.

**Known gaps**
- The page cannot see the rule for a session with no project, a folder inside the project or a project on a microVM. There
  the control stays on and the server's sentence is shown.
- The dialog that switches a YOLO session between chat and terminal still opens; the server refuses after the confirm.
- In a start in several projects, a member refused with `project_no_yolo` still shows Retry, which is refused again.
- **From GitHub** on Add a project has no settings, so the checkbox is set by editing the project afterwards.
- A refused later stage is listed under "Finished or stopped", so its button is only in the pipeline's detail.
- The gaps of the rule itself are in NO-YOLO-1, and in `docs/projects.md` for the person.
