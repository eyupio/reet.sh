## HARDEN-PPROF-LOOPBACK-1: refuse a REET_PPROF_ADDR bind past loopback (31 December 2026)

Why. `REET_PPROF_ADDR` has always been documented as "Optional local address (e.g. 127.0.0.1:6060)" but the value was
passed to `http.Server{Addr: addr}` unchecked. A server set to `:6060` or `0.0.0.0:6060` would publish `/debug/pprof` on
every interface, where a visitor can read process details and cause memory or CPU pressure by profiling.

What changed.

- `cmd/reet/main.go`: a new `pprofAddrLoopback` is checked before the pprof server starts; a non-loopback value is logged
  as "pprof refused" and pprof simply does not start. `localhost`, `127.0.0.1` and `[::1]` all pass; an empty host, any
  routable address and a malformed value are refused.
- `cmd/reet/main_test.go`: `TestPprofAddrRefusesABindPastLoopback` covers the loopback accepts and the non-loopback
  refusals.

Not done. The variable's description in the usage string already says "local address", so it was left as is. No other
`REET_*` variable takes a bind address today.
