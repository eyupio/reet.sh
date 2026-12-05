- **Skill sync keeps going while a file request is open, and names match across accents**: a machine now follows its
  library even in a cycle that handled a request to read a skill's files, skill names that differ only in letter case
  or in how an accent is typed count as one name, and `reet agent status` says when the enrolling account has become
  read-only instead of suggesting a new enrolment.
