- **The microVM template keeps up with the machine**: when the machine has an agent its template lacks, reet makes
  the template again by itself, in the background. Machines says which agents the template has and lacks, why a
  rebuild failed, and offers to add them now, with `reet agent vm prepare` to run on the machine instead.
