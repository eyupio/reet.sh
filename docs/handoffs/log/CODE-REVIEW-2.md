## CODE-REVIEW-2: The report's findings checked, and the four that mattered fixed (24 December 2026)

**Why.** `CODE_REVIEW.md` came from reading the code. Each finding was tried against it with a throwaway test, except
the email validation and the test gaps, which were read again. Eight of the nine hold. The main claim of "Disabling an
account does not stop session starts already running" does not: `lockRemoteAgent` refuses a create for a disabled or
read-only account, so no session begins. Two problems were not in the report, and are the first two below.

**What.**

- Disabling an account calls `stopStarts` before `SetUserDisabled`, as deleting one does. Afterwards `machinePeer`
  refuses every request to the account's machines, so a microVM that a start had made could not be ended.
- `executeMCPStartSession` let a read-only browser start a session, since it took any in-app caller for the person.
  Gaffer's own access is always `write`, so it now asks `canWrite` alone.
- `profileSave` wrote the name before it had checked the other fields, and `adminSettings` wrote its switches before it
  had checked the number of days. Both check first now.
- `web/tests/start-page.e2e.mjs` waits for the page's fonts before it measures. It failed once here, on a page this does
  not change: its first measurement was in the fallback font, whose letters are 0.0014 px wider at 14 px, and the next in
  IBM Plex Mono. Holding the font back for 800 ms failed it with the same widths, and passes with the wait.

**Checked.** A test for each, failing before its change, and the whole `internal/api` suite, without the race detector.

**Left as they are**, each true and small: the software download route takes no token (it serves one public archive, and
asking for the token would refuse machines whose reet does not send it there yet); a read-only account can change
writer-only settings of its own; `objectstore.Get` cuts an object over 512 MiB short when it comes without a length;
email addresses are barely checked; a read-only account's browser is offered the setup tools that it is then refused;
settings that save several keys do so one at a time.

**Not checked.** On dev. A microVM whose session had begun before its account was disabled stays until the account is
enabled again, since its machine is asked nothing meanwhile: whether it should go is a decision nobody has made.
