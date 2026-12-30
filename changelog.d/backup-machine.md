- **A stage never moves to an agent its machine does not have**: when a plan runs low, and after a usage limit where Gaffer
  decides, a backup the machine cannot run is passed over and the next one is tried. With none left, the stopped session
  stays open and the stage waits for you. A stage sent back does not move up to such an agent, and changing or adding a
  stage on the Factory page says why it cannot use one. A machine that is away is not judged there, and a stopped stage is not
  moved until its machine is back.
