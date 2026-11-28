- **Work orders: one screen, live criteria and steering**: a clean work order now opens on a short sheet that fits a
  phone screen, with **Edit the plan** for the full review; the sheet steps aside by itself when the plan needs a choice
  it does not offer. A follow-up work order can tell a running pipeline's agent something (`## Tell:`) or send a stage
  back (`## Send back:`); each shows with its own tick, nothing applies until you approve, and an action whose pipeline
  has moved on since is not applied. Each outcome has a **Work with your agent** row with **Copy for your agent** and
  **Paste a work order**. A work report's criteria are read live from the branch when the machine answers, and the
  `factory-contract` skill is also served at `/skills/integrated-outcome`.
