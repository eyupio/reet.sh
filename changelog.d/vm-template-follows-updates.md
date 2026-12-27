- **New microVMs get the machine's current reet**: after a machine is updated, reet makes its microVM template again by
  itself, in the background, so VMs started from then on have the same fixes as the machine. Before, they kept the reet
  the template was first made with until you ran `reet agent vm prepare`. VMs that already run keep theirs. If
  it fails, Machines says why and offers to try again. A template made with `--setup` or `--image` is left for you to
  make again.
