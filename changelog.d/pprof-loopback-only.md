- **Profiles stay local**: `REET_PPROF_ADDR` must now be a loopback bind
  (`127.0.0.1:6060`, `[::1]:6060` or `localhost:6060`). An empty host or any routable address is refused with a
  "pprof refused" line and the profiler simply does not start, so `/debug/pprof` is never published past this host
  by accident. The variable has always been documented as a local-only option; this enforces it.
