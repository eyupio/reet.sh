- **An agent that asks for a session is told when it did not start**: when an agent, Gaffer or the command on a machine
  asked for a session, and the machine refused it or lost it at once, reet could answer that the session had started,
  with nothing there to open. The start now fails and says why. When the machine never answered, reet no longer says
  that the session did not start: it says that the agent may have started, and to check your sessions before you ask again.
