- **A verify stage checks a pipeline's acceptance criteria**: a pipeline with criteria now runs a **Verify** stage
  after its work and before its merge, in which a fresh agent checks each criterion and reports what it looked at,
  changing nothing. Its verdicts arrive in the delivery review as evidence by **Gaffer verify** (**Passed**, **Needs
  work** or **Could not check**), so the review no longer starts empty. A delivery is never sent back to it.
