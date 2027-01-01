- **Secret variables for a project**: save a project's tokens and passwords under **Edit**, **Variables**, and the agents
  and terminals reet opens for it have them, on the machine and in reet microVMs. The values are kept on the project's own
  machine; the controller keeps names, sites and dates, and never shows a value again. In a fenced microVM a variable
  limited to sites is only a stand-in, which the machine swaps for the real value on the way to those sites. Anywhere else
  the agent holds the real value, and on the machine itself it could read other projects' variables too. **Start an agent**
  says which variables a session should get, and what reet is not sure of in a microVM that runs. A session's details say
  what it started with, and a start that cannot be given one is refused with its name. Agents started over MCP, by Factory
  and by Gaffer get them as well. Update reet on your machines first. One that hosts microVMs then makes its template again
  by itself, unless it was made with `--setup` or `--image`: run `reet agent vm prepare` with the same options there. Use
  new microVMs for projects that have variables. `reet agent vars list` and `reet agent vars clear`, run on a machine, show the names it keeps and delete
  them all. See [A project's variables](docs/projects.md#a-projects-variables) for what this does not protect.

  Session details only shows variables after a confirmed start and refreshes them after a failed reconnect.
