- **A verify stage checks a pipeline's acceptance criteria**: a pipeline with criteria now runs a **Verify** stage
  after its work and before its merge, in which a fresh agent checks each criterion and reports what it looked at,
  changing nothing. A delivery is never sent back to it. Recording its verdicts as evidence comes next.
