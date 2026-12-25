- **A stopped pipeline's reet microVM is shut down and started again**: a Factory pipeline that stopped and can still be
  tried again keeps its microVM's disk, but not its memory or its place on the machine: about 30 minutes after it
  stopped, reet shuts the VM down. On **Machines** its row says **kept** with the disk's size and why, and **Start it
  again**, **Try again** or continuing its session boots it from that disk. A copied folder's VM is kept the same way
  when its work could not be brought back. Starting one again needs the machine's reet from this release. See
  [Sessions in reet microVMs](docs/reet-microvms.md#a-vm-that-is-kept).
