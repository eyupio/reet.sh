- **A connected AI client can see which skills a Factory stage was given**: each stage in `reet_get_factory_outcome`, and
  in the plan of `reet_check_work_order` when it is given an agent, now lists its `skills` by id, name and revision (the
  skill's own text is never shown). `reet_recommend_skills` now says that `usedDefault: true` means a Factory stage
  would be given none of what it returned.
