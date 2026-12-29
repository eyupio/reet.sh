- **Your crew is checked before work starts**: Factory now refuses a start, added pipelines or a template launch when a
  stage would run on an agent the project's machine cannot run, and says which stage and agent, and what to change. Before,
  the pipeline stopped when it reached that stage, after the earlier ones had done their work. Work for a machine that is
  not connected still waits for it.
- **Add pipelines shows the Verify stage your criteria add**: it is named and counted with the others, and runs on the
  Heavy agent chosen in that dialog instead of always on your saved crew's.
