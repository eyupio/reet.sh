- **Forgetting a machine from an assistant says what it ends**: `reet_forget_machine` now says it deletes the machine's
  scan reports and ends its enrolment, can remove a machine that is enrolled but has never scanned, and shows how many
  sessions and projects the machine has. It refuses a machine with open sessions unless you pass `force=true`.
