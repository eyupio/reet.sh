- **A hosted AI provider cannot be pointed at an internal address in disguise**: the address check for a provider now
  sees an internal IPv4 address inside a NAT64, 6to4 or Teredo address, and the reserved ranges, as the skill fetcher
  and the backup destinations already did. One shared rule now serves all three.
