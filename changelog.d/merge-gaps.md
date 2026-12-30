- **Merges made on GitHub are noticed in more cases**: a pull request you brought up to date with **Update branch** and then
  merged on GitHub now moves its pipeline on, or brings it to your delivery review when you had not accepted what merged.
  Pipelines that wait at Ready to merge on one machine no longer slow that down for another machine's. Approving a merge that
  was already made on GitHub starts no session.
- **Sending a pipeline back says more**: the agent is told of a conflict with the base branch and how to resolve it, and the
  plain **Send back…** also says what GitHub holds against the pull request. A pasted work order can send back a merge that
  has not started.
- **Waiting for room no longer blocks new outcomes**: a pipeline that waits for a microVM place, or for Gaffer to have room to
  follow it, does not count towards the three outcomes that may be starting.
- **Stop stands while a send-back or a delivery decision is being recorded**: pressing **Stop** in the seconds reet spends asking
  GitHub no longer has its effect undone. The send-back or the decision is refused instead, and says why.
- **Clearer words**: starting from GitHub's latest when GitHub does not have the branch says so, and what to do. **Check GitHub**
  no longer says that either choice starts when the branch is found on neither side, or when the machine could not compare them.
  A delivery that Gaffer was waiting on says when remote sessions are switched off, and that nobody can decide it until they are
  on, in the pipeline's status and in the work report too.
