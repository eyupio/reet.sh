## VM-LEAF-CAP-1: a fenced VM's proxy keeps at most 1024 host certificates (18 December 2026)

Why. A review of the fenced-VM change found that the proxy's cache of minted host certificates
(`Proxy.leaves`, `internal/vmegress/proxy.go`) never dropped an entry. With a key routed to a wildcard such as
`*.example.com`, a guest could CONNECT to endless made-up names under it: each mints and keeps a certificate before
any lookup or dial, and the in-flight limit does not cover the cache, so one VM could grow the host proxy's memory
without end.

What changed. `maxLeaves = 1024`. When the cache is full and a new host is asked for, one entry (whichever the map
gives first) is dropped before the new one is kept. A dropped host's next connection mints again.

Tests. `TestTheLeafCacheHoldsAFixedNumberOfHosts` mints 1034 leaves and checks no more than 1024 are kept and the
newest is; it fails with the cap removed.

Not checked. Minting cost under a guest that names a new host each time (one P-256 key and signature each, bounded by
the 256 in-flight places).

Also. `scripts/vm-fence-checks.sh` asks for the real `CLAUDE_CODE_OAUTH_TOKEN` too (hidden, like the others) and
searches for it in check 6: a machine that hands VMs only that token had no leak search for it.
