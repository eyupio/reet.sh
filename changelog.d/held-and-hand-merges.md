- **Merges that wait no longer hold up new work**: an outcome whose merge waits for GitHub does not count towards the
  three that may be starting. After the first minute reet asks GitHub about a waiting merge about once a minute, so it can
  start up to a minute after its checks pass. A pull request you merge on GitHub yourself while its pipeline is at **Ready
  to merge** is now noticed, usually within about a minute. An MCP client that asks an approved merge to wait is told that
  this does not withdraw the approval.
