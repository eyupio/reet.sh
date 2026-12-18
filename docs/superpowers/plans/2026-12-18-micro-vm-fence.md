# Fenced microVMs, part 1: the machine side, Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans
> to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A machine's owner can fence its VMs. A fenced VM has no network device, holds only fake keys, and reaches
only the hosts the machine allows, through a proxy on the host.

**Architecture:**
- A new package, `internal/vmegress`, holds the policy, fake keys, swapping, the certificate authority, the host proxy
  (HTTP/2 over a unix socket) and the guest bridge.
- `vmhost` boots a fenced VM with no NIC and a second serial port, `reet.1`. Before QEMU, it starts a detached
  `reet agent vm egress` process that listens on that port's socket.
- `scan` holds the machine's rules, the CLI, the start paths and the guest's first-boot steps.

**Tech Stack:** Go 1.27.1, standard library, `golang.org/x/net/http2` (already a direct dependency), QEMU and the
existing template.

**Spec:** `docs/superpowers/specs/2026-12-18-micro-vm-fence-design.md`, with the spike's record at
`docs/research/micro-vm-fence-spike.md`.

**Part 2, not in this plan:** the controller side.
- Per-repository hosts, and pushing them to running VMs.
- Refused-host reports, and the Waiting for you item with Allow and Ignore.
- The account's ignored list.
- The Machines card states, the Fenced and Unfenced marks on sessions, and the web pages' Start it unfenced once.

It gets its own plan once this one has landed, built on the interfaces below. Until then a refused host is recorded in
the VM's `egress.log` (`~/.reet/vms/NAME/egress.log` in the agent's home). There is no `reet agent vm status NAME`.

## Global Constraints

- No new Go dependency. Use `golang.org/x/net/http2`, `crypto/*`, `net/http` and `internal/netguard`.
- Nothing needs root on the host. QEMU keeps `-runas` where the agent is root (`vmhost.Host.RunAs`).
- No real key is ever written to the guest, to a log, to an error, or to anything sent to the controller.
- Real values stay in the agent config file (0600), the agent's memory and the egress process's memory. The egress
  process gets them over a pipe, never a file.
- British spelling, no em dashes in user-facing text, sentences as in `docs/voice-and-copy.md`.
- Code, docs and commits do not name the product whose design was studied.
- Error and refusal text is fixed by the spec:
  - `reet: <host> is not allowed for this VM. It is waiting for you in reet.`
  - `reet: the key <NAME> is not routed to <host>.`
- Fake keys keep the real value's prefix up to and including its last `-` or `_` within the first 16 characters. The
  rest is random in the real value's alphabet, at the real value's length. At least 64 random bits, and never 8 bytes
  of the real value after the prefix.
- Default routes:
  - `ANTHROPIC_API_KEY`: `api.anthropic.com`
  - `GH_TOKEN`: `github.com`, `api.github.com`, `uploads.github.com`
  - `ANTHROPIC_CUSTOM_HEADERS` is plain by default.
- Base list for a newly fenced machine, in this order:
  - `api.anthropic.com`, `github.com`, `api.github.com`, `uploads.github.com`, `codeload.github.com`
  - `objects.githubusercontent.com`, `raw.githubusercontent.com`
  - `registry.npmjs.org`, `pypi.org`, `files.pythonhosted.org`
  - `proxy.golang.org`, `sum.golang.org`, `crates.io`
- Project cap default: 20.
- The certificate authority is ECDSA P-256, valid one year. A new one is made 30 days before expiry, and both are
  handed until the old one expires. Leaf certificates last 24 hours.
- Names starting `REET_` are reserved for reet's own values and refused by `signin set`.
- The guest's bridge listens on `127.0.0.1:3128`.
- Every `REET_*` setting the server reads is in the backup checklist, `serverEnv` and compose (AGENTS.md). This plan
  adds none on the server.

## Review Focus

1. **A real key in output.** A real value could appear in an error, a log line or a refusal: a swapped URL logged
   after the swap, an upstream error quoting the request. Expected: never. The test is in Task 8.
2. **Host spelling.** `API.GitHub.COM.`, `api.github.com:443` and an IDN host should match their plain form. A
   project's `*.com` or `*` should be refused. The test is in Task 2.
3. **An allowed name that resolves to a private address, or to one of the host's own.** Expected: refused at dial
   time, with the message naming the host. The test is in Task 5.
4. **The channel coming back after a restart.** A restarted bridge on a live egress process should take requests
   again within seconds. Expected: no `502` after the `PING` is answered. The test is in Task 7.
5. **The egress process dying while QEMU runs.** Expected: the VM shows as not running, and the agent stops QEMU on
   its next report. The test is in Task 10.

---

### Task 1: Fake keys

**Files:**
- Create: `internal/vmegress/fake.go`
- Test: `internal/vmegress/fake_test.go`

**Interfaces:**
- Produces: `func Fake(real string) (string, error)` in package `vmegress`.

- [ ] **Step 1: Write the failing tests** in `fake_test.go`:
  - `TestAFakeKeepsThePrefixLengthAndAlphabet`: for each of `sk-ant-usr-` + 95 base64url characters,
    `gho_` + 36 alphanumeric characters, and `github_pat_` + 82 characters of `[A-Za-z0-9_]`:
    - the result has the same length and the same prefix (up to its last `-` or `_` within the first 16 characters);
    - every character after the prefix is in the real value's alphabet;
    - the result is not equal to the input.
  - `TestTwoFakesOfOneKeyDiffer`: 1000 calls on one value give 1000 different results.
  - `TestAFakeNeverCopiesEightBytesOfTheRealValue`: for 1000 calls, no 8-byte window of the result after the prefix
    occurs in the real value.
  - `TestAValueTooShortForSixtyFourBitsIsRefused`: `Fake("gho_abc")` returns an error, and the error does not contain
    `abc`.
- [ ] **Step 2: Run** `go test ./internal/vmegress/ -run Fake -count=1`. Expected: FAIL (package does not build).
- [ ] **Step 3: Implement `Fake`.**
  - The alphabet is the smallest of these that holds every character after the prefix: hex lower, alphanumeric,
    base64url (`A-Za-z0-9-_`), base64 (`A-Za-z0-9+/=`).
  - Random bits are `(len-prefix) * log2(len(alphabet))`. Below 64, refuse with `the value is too short to stand in
    for safely`.
  - Draw from `crypto/rand`, and redraw if an 8-byte window matches.
- [ ] **Step 4: Run the same command.** Expected: PASS.
- [ ] **Step 5: Commit:** `git commit -m "Make fake keys in the real key's shape"`

### Task 2: Rules and host matching

**Files:**
- Create: `internal/vmegress/rules.go`
- Test: `internal/vmegress/rules_test.go`

**Interfaces:**
- Produces:
  ```go
  type Route struct{ Host string; Port int; Path string } // Host may be "*.name"; Port 0 means 443
  type Key struct{ Name, Real, Fake string; Routes []Route }
  type Rules struct {
      Allow  []string // the machine's base list plus project hosts: names, "*.name", or IP literals
      Splice []string // "host:port" spliced unread outside Allow: the controller and its relays
      Keys   []Key
  }
  type Verdict int // Refuse, Splice, Open
  func ParseHost(s string, project bool) (string, error) // normalised: lower case, no trailing dot, IDN to ASCII
  func ParseRoute(s string) (Route, error)               // "host[:port][/path]"
  func (r Rules) Decide(host string, port int) (Verdict, string) // string: the refusal line
  var BaseList []string
  var DefaultRoutes map[string][]string
  ```

- [ ] **Step 1: Write the failing tests:**
  - `TestHostSpellingsMatchTheirPlainForm`: `Decide("API.GitHub.COM.", 443)` with `api.github.com` in Allow gives
    `Splice`.
  - `TestAProjectMayNotAddABroadWildcard`: `ParseHost("*.com", true)` and `ParseHost("*", true)` give errors, and
    `ParseHost("*.example.com", true)` gives `*.example.com`. `ParseHost("*", false)` gives `*`.
  - `TestAHostWithAKeyRoutedIsOpenedAndOthersSpliced`: with `GH_TOKEN` routed to `api.github.com`,
    `Decide("api.github.com", 443)` gives `Open`, and `Decide("pypi.org", 443)` gives `Splice` (pypi.org allowed).
  - `TestAnUnlistedHostIsRefusedWithTheSpecsLine`: `Decide("pypi.example.org", 443)` gives `Refuse` and
    `reet: pypi.example.org is not allowed for this VM. It is waiting for you in reet.`
  - `TestTheControllerIsSplicedWithoutTheAllowList`: Splice `reet.example:443`, empty Allow, gives `Splice` on 443
    and `Refuse` on 8443.
  - `TestAnIPLiteralIsRefusedUnlessListed`.
  - `TestRoutesParsePortAndPath`: `ParseRoute("api.github.com/repos/")` gives `{api.github.com 443 /repos/}`.
- [ ] **Step 2: Run** `go test ./internal/vmegress/ -run 'Host|Route|Decide|Wildcard|Controller|Literal' -count=1`.
  Expected: FAIL.
- [ ] **Step 3: Implement.**
  - Use `golang.org/x/net/idna` (`idna.Lookup.ToASCII`) for IDN.
  - A project wildcard needs at least two labels after `*.`.
  - `Allow` containing `*` allows everything.
  - `BaseList` and `DefaultRoutes` take the values in Global Constraints.
- [ ] **Step 4: Run the same command.** Expected: PASS.
- [ ] **Step 5: Commit:** `git commit -m "Decide where a fenced VM may connect"`

### Task 3: Swapping fake keys for real ones

**Files:**
- Create: `internal/vmegress/swap.go`
- Test: `internal/vmegress/swap_test.go`

**Interfaces:**
- Consumes: `Key`, `Route` (Task 2).
- Produces:
  - `func Swap(req *http.Request, host string, keys []Key) (swapped []Key, refusal string)`. A non-empty refusal
    means the request must not be sent.
  - `func Unswap(h http.Header, swapped []Key)`.

- [ ] **Step 1: Write the failing tests:**
  - `TestAFakeInAHeaderIsSwappedOnItsRoute`: `Authorization: Bearer <fake>` to `api.github.com` becomes the real value.
  - `TestGitsBasicLoginIsSwappedThroughBase64`: `Basic base64("x-access-token:"+fake)` becomes
    `Basic base64("x-access-token:"+real)`. The same holds for URL-safe base64 without padding: the encoding is kept.
  - `TestAFakeInAQueryValueIsSwapped`.
  - `TestAFakeOnAHostItIsNotRoutedToIsRefused`: the refusal is `reet: the key GH_TOKEN is not routed to
    api.anthropic.com.`, and the request is unchanged.
  - `TestAFakeInAQueryNameIsRefused`.
  - `TestConnectionAndUpgradeHeadersAreLeftAlone`.
  - `TestAPathPrefixLimitsARoute`: a route `api.github.com/repos/` swaps on `/repos/x` and refuses on `/user`.
  - `TestTheRealValueInAResponseHeaderIsPutBackToTheFake` (Unswap).
- [ ] **Step 2: Run** `go test ./internal/vmegress/ -run Swap -count=1`. Expected: FAIL.
- [ ] **Step 3: Implement.**
  - Match exact fake strings only.
  - Base64 tokens are maximal runs of `[A-Za-z0-9+/=_-]` of length 16 or more. Decode with whichever of the four
    standard encodings parses. Replace inside the decoded bytes, then re-encode with the same encoding.
- [ ] **Step 4: Run the same command.** Expected: PASS.
- [ ] **Step 5: Commit:** `git commit -m "Swap a fenced VM's fake keys only on their routes"`

### Task 4: The certificate authority

**Files:**
- Create: `internal/vmegress/ca.go`
- Test: `internal/vmegress/ca_test.go`

**Interfaces:**
- Produces:
  - `type CA struct{ CertPEM, KeyPEM []byte }` (JSON fields `cert` and `key`).
  - `func NewCA(now time.Time) (CA, error)`.
  - `func (c CA) Expires() time.Time`.
  - `func (c CA) Leaf(host string, now time.Time) (*tls.Certificate, error)`.
  - `func Anchors(cas []CA, now time.Time) []byte`: the PEM of every authority not yet expired.

- [ ] **Step 1: Write the failing tests:**
  - `TestALeafVerifiesAgainstItsAuthority`: `x509.Verify` with `DNSName: host` and roots from `CertPEM`.
  - `TestALeafLastsADay`.
  - `TestTheAuthorityLastsAYearAndIsP256`.
  - `TestAnchorsHoldBothDuringTheOverlap`.
- [ ] **Step 2: Run** `go test ./internal/vmegress/ -run 'Leaf|Authority|Anchors' -count=1`. Expected: FAIL.
- [ ] **Step 3: Implement.** Use `crypto/x509`, `crypto/ecdsa` and P-256. Name it `CN=reet VM proxy`. Set `IsCA` and
  `MaxPathLen 0`.
- [ ] **Step 4: Run the same command.** Expected: PASS.
- [ ] **Step 5: Commit:** `git commit -m "Give a machine's VM proxy its own certificate authority"`

### Task 5: Dialling only public addresses

**Files:**
- Create: `internal/vmegress/dial.go`
- Test: `internal/vmegress/dial_test.go`

**Interfaces:**
- Produces: `type Dialer struct{ Resolve func(ctx context.Context, host string) ([]netip.Addr, error); Own func()
  []netip.Addr; Listed []netip.Addr }` and `func (d Dialer) Dial(ctx context.Context, host string, port int) (net.Conn,
  string)`. A non-empty string is the refusal line. `Resolve` defaults to `net.DefaultResolver.LookupNetIP`, and `Own`
  defaults to the host's interface addresses.

- [ ] **Step 1: Write the failing tests:**
  - `TestANameResolvingToLoopbackIsRefused`: a stand-in `Resolve` returns `127.0.0.1`. The refusal is
    `reet: localhost resolves to 127.0.0.1, an address of the host or its network.`
  - `TestANameResolvingToTheHostsOwnAddressIsRefused`: `Own` returns `192.0.2.2`, and the name resolves to it.
  - `TestAListedPrivateAddressIsAllowed`.
- [ ] **Step 2: Run** `go test ./internal/vmegress/ -run Resolv -count=1`. Expected: FAIL.
- [ ] **Step 3: Implement** with `netguard.Public` plus the `Own` check. Dial the first permitted address with
  `net.Dialer.DialContext`.
- [ ] **Step 4: Run the same command.** Expected: PASS.
- [ ] **Step 5: Commit:** `git commit -m "Refuse a fenced VM's connections to private and host addresses"`

### Task 6: The host proxy

**Files:**
- Create: `internal/vmegress/proxy.go`
- Test: `internal/vmegress/proxy_test.go`

**Interfaces:**
- Consumes: Tasks 2 to 5.
- Produces:
  - `type Proxy struct{ Rules Rules; CAs []CA; Dial func(ctx, host string, port int) (net.Conn, string); Upstream
    *tls.Config; Log io.Writer; Now func() time.Time }`.
  - `func (p *Proxy) ServeConn(ctx context.Context, c net.Conn)`. It runs a fresh `http2.Server` on c.
  - Log lines are JSON, one per stream: `{"at","host","port","verdict","keys":[names],"refusal"}`. Never a value.

- [ ] **Step 1: Write the failing tests.** The guest end is an `http2.Transport` over `net.Pipe`, upstreams are
  `httptest` servers, and `Dial` is a stand-in.
  - `TestAConnectToAnAllowedHostIsSplicedUnread`: bytes round-trip, and the log verdict is `splice` with no keys.
  - `TestARefusedConnectGets403WithTheLine`.
  - `TestARequestToAHostWithAKeyIsOpenedAndSwapped`: an `httptest.NewTLSServer` upstream sees the real value. The
    guest's TLS client trusts `Anchors`.
  - `TestAPlainRequestIsRebuiltFromItsAuthority`: a plain `GET` with `:authority archive.example` and path `/x`
    reaches the policy as `http://archive.example/x`.
  - `TestAWebSocketUpgradeOnAKeyedHostIsSwappedAtTheHandshake`.
  - `TestLeafCertificatesAreCachedPerHost`.
- [ ] **Step 2: Run** `go test ./internal/vmegress/ -run 'Connect|Opened|Plain|WebSocket|Cached' -count=1`.
  Expected: FAIL.
- [ ] **Step 3: Implement.**
  - `CONNECT`: splice, or answer `200` then serve TLS with the leaf and handle the inner HTTP/1.1 and HTTP/2
    requests (ALPN `h2` and `http/1.1`). Each inner request is swapped and sent through an `http.Transport` whose
    `DialContext` is `p.Dial`.
  - A plain request is forwarded the same way, without TLS on the guest side.
  - The leaf cache is a map guarded by a mutex, and entries live for 24 hours.
- [ ] **Step 4: Run the same command.** Expected: PASS.
- [ ] **Step 5: Commit:** `git commit -m "Proxy a fenced VM's connections over HTTP/2 on the host"`

### Task 7: The guest bridge

**Files:**
- Create: `internal/vmegress/bridge.go`
- Test: `internal/vmegress/bridge_test.go`

**Interfaces:**
- Produces: `func Bridge(ctx context.Context, listen string, open func() (net.Conn, error)) error`. It serves
  HTTP/1.1 `CONNECT` and absolute-form requests on `listen`. Each one becomes one stream on an `http2.ClientConn`
  over the channel. The bridge opens the channel and does not take requests until a `PING` is answered. When the
  channel fails, it opens it again.

- [ ] **Step 1: Write the failing tests.** The host side is Task 6's `Proxy`.
  - `TestCurlLikeConnectsCrossTheBridge`: an `http.Client` with `Proxy` set to the bridge fetches from an allowed
    `httptest` upstream.
  - `TestManyConnectionsShareOneChannel`: 50 concurrent requests, one `open` call.
  - `TestARestartedBridgeIsTakenAgain`: stop the bridge, start a new one on the same live `Proxy`, and see a `200`
    within 5 seconds with no `502`.
  - `TestARefusalReachesTheTool`: a refused `CONNECT` gives the tool a `403`.
- [ ] **Step 2: Run** `go test ./internal/vmegress/ -run 'Bridge|Curl|Share|Restarted|ReachesTheTool' -count=1`.
  Expected: FAIL.
- [ ] **Step 3: Implement** with `http2.Transport.NewClientConn` and `ClientConn.Ping`. Retry `open` every 500 ms
  while `ctx` lives.
- [ ] **Step 4: Run the same command.** Expected: PASS.
- [ ] **Step 5: Commit:** `git commit -m "Carry a fenced VM's connections to its host over one channel"`

### Task 8: The egress process

**Files:**
- Create: `internal/vmegress/run.go`
- Test: `internal/vmegress/run_test.go`

**Interfaces:**
- Consumes: `Proxy` (Task 6).
- Produces:
  - `type Config struct{ Rules Rules; CAs []CA; Listed []string }` as JSON.
  - `func RunHost(ctx context.Context, socket string, config io.Reader, log io.Writer) error`. It reads the config,
    closes the reader, listens on the unix `socket` (0600), and calls `ServeConn` for each accepted connection.
  - The log is capped at 1 MiB, after which the oldest half is dropped.

- [ ] **Step 1: Write the failing tests:**
  - `TestTheEgressProcessServesEachConnectionAfresh`: connect, close, connect again, and both are served.
  - `TestNoRealValueReachesTheLogOrAnError`: run a swapped request, a refused key route, a refused host and an
    upstream that fails echoing the request. Then search the log and every returned error for each `Key.Real`.
    Expected: none.
  - `TestTheLogStaysUnderItsCap`.
- [ ] **Step 2: Run** `go test ./internal/vmegress/ -run 'Egress|NoRealValue|Cap' -count=1`. Expected: FAIL.
- [ ] **Step 3: Implement `RunHost`.** Make sure no error path formats a request URL after the swap.
- [ ] **Step 4: Run the same command, then `go vet ./internal/vmegress/`.** Expected: PASS, clean.
- [ ] **Step 5: Commit:** `git commit -m "Run a fenced VM's proxy as a process of its own"`

### Task 9: The machine's rules and the CLI

**Files:**
- Modify: `internal/scan/agent_vm.go` (`vmSettings`, the `signin` case, `agentVM` dispatch, `status`)
- Create: `internal/scan/agent_vm_fence.go` (fence, allow and migration)
- Test: `internal/scan/agent_vm_fence_test.go`

**Interfaces:**
- Consumes: `vmegress.ParseHost`, `ParseRoute`, `BaseList`, `DefaultRoutes`, `NewCA`.
- Produces, as new `vmSettings` fields:
  ```go
  Fence      bool                `json:"fence,omitempty"`
  Allow      []string            `json:"allow,omitempty"`
  ProjectCap int                 `json:"projectCap,omitempty"` // 0 means 20
  Routes     map[string][]string `json:"routes,omitempty"`
  Plain      map[string]bool     `json:"plain,omitempty"`
  CAs        []vmegress.CA       `json:"cas,omitempty"`
  TemplateFenceable bool         `json:"templateFenceable,omitempty"`
  ```
  - `func (s *vmSettings) egressConfig(controller string, relays []string, now time.Time) (vmegress.Config,
    map[string]string /*handed to the guest*/, error)`.
    - The handed map holds fakes, plain values, and `REET_EGRESS_CA` (the anchors' PEM, base64).
    - It mints the fakes, and rolls the CA when fewer than 30 days remain.
  - `func vmFenceOn(config string, out io.Writer) error` and `func vmFenceOff(config string) error`.

- [ ] **Step 1: Write the failing tests.** They drive `RunAgent([]string{"vm", ...})` the way `agent_vm_test.go`
  does.
  - `TestFenceOnFillsTheBaseListAndDefaultRoutes`.
  - `TestFenceOnStopsAndNamesAKeyWithNoRoute`: a sign-in `OTHER_KEY` with no `--to`. The output names `OTHER_KEY`,
    and `fence` stays off.
  - `TestSigninSetTakesRoutesAndPlain`: `signin set GH_TOKEN --to api.github.com/repos/` and
    `signin set ANTHROPIC_CUSTOM_HEADERS --plain`.
  - `TestANameStartingReetIsRefused`: `signin set REET_X` gives an error, and no value is asked for.
  - `TestAllowAddRemoveListAndCap`: `allow add pypi.example.org`, `allow remove pypi.org`, `allow --project-cap 5`.
  - `TestEgressConfigHandsOnlyFakesAndPlainValues`: no real value of a key appears in the handed map. The plain value
    appears as it is.
  - `TestTheAuthorityRollsThirtyDaysBeforeExpiry`.
  - `TestStatusSaysFencedUnfencedOrAllHosts`. The three lines are `VMs fenced.`, `VMs unfenced. Fence them with reet
    agent vm fence on.` and `VMs fenced, all hosts allowed.` A fenced status also prints the authority's SHA-256
    fingerprint and expiry date.
- [ ] **Step 2: Run** `go test ./internal/scan/ -run 'Fence|Signin|Reet|Allow|EgressConfig|Authority|Status'
  -count=1`. Expected: FAIL.
- [ ] **Step 3: Implement** the commands, using `editAgentConfig` as the `signin` case does. Usage lines go in the
  existing usage text.
- [ ] **Step 4: Run the same command.** Expected: PASS.
- [ ] **Step 5: Commit:** `git commit -m "Let a machine's owner fence its VMs and route each key"`

### Task 10: Booting a fenced VM

**Files:**
- Modify: `internal/vmhost/host.go`
  - `Host` gains `Reet string`, the path of the reet binary for the egress process; `New` sets it from
    `os.Executable`.
  - `VM` gains `Fenced bool`.
- Modify: `internal/vmhost/host_linux.go`
  - `Start`, `boot`, `record`, `stop` and `List`.
  - `record` gains `Fenced`, `Fenceable bool`, `EgressPid int` and `EgressStart uint64`.
- Test: `internal/vmhost/host_linux_test.go`

**Interfaces:**
- Consumes: the `reet agent vm egress --socket PATH` command (Task 11). It reads `vmegress.Config` from fd 3.
- Produces:
  - `type StartOptions struct{ Fence *vmegress.Config; Fenceable bool }`.
  - `func (h *Host) StartWith(name string, o StartOptions) (VM, error)`. `Start(name)` stays as
    `StartWith(name, StartOptions{})`.
  - `Fenceable` is recorded when the disk is made, and kept on later starts.
  - `var ErrNotFenceable = errors.New("This VM was made before its machine was fenced, and cannot run fenced.")`.

- [ ] **Step 1: Write the failing tests** with the file's QEMU stand-ins:
  - `TestAFencedVMHasNoNetworkDevice`: QEMU's recorded arguments contain `-nodefaults` and a chardev
    `socket,path=<dir>/egress.sock,reconnect=1` on port `reet.1`, and no `-netdev`, `-nic` or `-net`. No passt is
    started.
  - `TestTheEgressProcessStartsBeforeQEMUAndGetsItsConfigOnAPipe`: a stand-in `Reet` records fd 3's bytes. No file
    in the VM directory holds them.
  - `TestStoppingAFencedVMEndsItsEgressProcess`.
  - `TestAFencedVMWhoseEgressDiedIsNotRunning`: kill the egress stand-in, then `List` gives `Running: false` and
    `Stop` ends QEMU.
  - `TestAKeptDiskMadeUnfencedIsRefusedFenced`: made with `Fenceable: false`, then started with `Fence` set, gives
    `ErrNotFenceable` and starts nothing.
  - `TestAnUnfencedStartIsUnchanged`: the existing `TestStartMakesAnOverlayAndRunsBothPrograms` still passes.
- [ ] **Step 2: Run** `go test ./internal/vmhost/ -run 'Fenced|Egress|KeptDisk|Unfenced' -count=1`. Expected: FAIL.
- [ ] **Step 3: Implement.**
  - The egress process starts the way `boot`'s `start` helper starts passt, with `Setsid`. The config is written to an
    `os.Pipe` that is closed at once.
  - Wait until `egress.sock` exists, then start QEMU.
- [ ] **Step 4: Run** `go test ./internal/vmhost/ -count=1`. Expected: PASS, with the old tests too.
- [ ] **Step 5: Commit:** `git commit -m "Boot a fenced VM with no network device and its proxy beside it"`

### Task 11: Starting fenced VMs from the CLI and for the controller

**Files:**
- Modify: `internal/scan/agent_vm.go` (`start` case, `vmAgain`, `vmMake`, dispatch for `egress` and `bridge`)
- Create: `internal/scan/agent_vm_egress.go` (`runVMEgress`, `runVMBridge`)
- Test: `internal/scan/agent_vm_fence_test.go`

**Interfaces:**
- Consumes:
  - `vmSettings.egressConfig` (Task 9).
  - `Host.StartWith` and `ErrNotFenceable` (Task 10).
  - `vmegress.RunHost` and `vmegress.Bridge` (Tasks 7 and 8).
- Produces:
  - Two hidden commands:
    - `reet agent vm egress --socket PATH`, on the host, which reads the config from fd 3.
    - `reet agent vm bridge`, in the guest, on `127.0.0.1:3128` and `/dev/virtio-ports/reet.1`.
  - `reet agent vm start NAME --unfenced-once`.
  - The controller's address and its relays for `Splice` come from the agent config's server URL and the private
    connection's address (`tailcat.ParseAddr`), never from the guest.

- [ ] **Step 1: Write the failing tests:**
  - `TestAFencedStartHandsFakesAndTheAuthority`: on a stand-in host, the values served to the guest hold the fakes,
    `REET_EGRESS_CA` and no real value.
  - `TestAKeptVMFromBeforeTheFenceIsRefusedWithTheOneOffOffer`. The output is `<name> was made before this machine
    was fenced, so it cannot start fenced. To push its work, start it once unfenced: reet agent vm start <name>
    --unfenced-once`.
  - `TestUnfencedOnceStartsWithTheRealValuesAndSaysSo`: the output includes `Started <name> unfenced, this once.`
  - `TestTheControllersStartOfAnOldKeptVMIsRefusedWithAReason`: `vmAgain` returns `VMMakeFailed` with that sentence,
    trimmed to `MaxVMMakeDetail`.
- [ ] **Step 2: Run** `go test ./internal/scan/ -run 'FencedStart|KeptVM|UnfencedOnce|ControllersStart' -count=1`.
  Expected: FAIL.
- [ ] **Step 3: Implement.** A new VM is made with `Fenceable: c.VMs.TemplateFenceable`.
- [ ] **Step 4: Run the same command.** Expected: PASS.
- [ ] **Step 5: Commit:** `git commit -m "Start VMs fenced where their machine is fenced"`

### Task 12: The guest side and the template

**Files:**
- Modify: `internal/scan/agent_vm.go` (`runVMTakeSignIns`)
- Modify: `internal/vmhost/prepare.go` (`prepareUserData`: a `reet-bridge.service` unit). `prepare` then sets
  `TemplateFenceable`.
- Modify: `internal/terminalhost/handed_signins.go` (`HandedEnv`)
- Modify: `internal/privateconn/client.go`, `internal/scan/agent_update.go`
- Test: `internal/scan/agent_vm_test.go`, `internal/vmhost/prepare_test.go` (or the file holding `prepareUserData`'s
  tests), `internal/terminalhost/handed_signins_test.go`, `internal/privateconn/privateconn_test.go`

**Interfaces:**
- Consumes: `vmhost.FencePort = "/dev/virtio-ports/reet.1"`, a new constant in `signins.go`.
- Produces:
  - `func vmhost.InFencedGuest() bool`: whether `FencePort` exists.
  - The proxy environment, `var vmhost.FenceEnv []string`:
    - `HTTPS_PROXY`, `HTTP_PROXY` and `ALL_PROXY`, and their lower-case forms, at `http://127.0.0.1:3128`.
    - `NO_PROXY=localhost,127.0.0.1,::1`, and its lower-case form.
    - `NODE_USE_ENV_PROXY=1`.
    - `NODE_EXTRA_CA_CERTS`, `SSL_CERT_FILE`, `REQUESTS_CA_BUNDLE`, `PIP_CERT`, `CURL_CA_BUNDLE` and `GIT_SSL_CAINFO`,
      all at `/etc/ssl/certs/ca-certificates.crt`.

- [ ] **Step 1: Write the failing tests:**
  - `TestTakeSigninsInAFencedGuestWritesTheProxyEnvironmentBeforeEnrolling`: with a stand-in port path for
    `FencePort`:
    - `/etc/systemd/system.conf.d/reet-fence.conf` and `/etc/systemd/user.conf.d/reet-fence.conf` (under a test root)
      hold `DefaultEnvironment=` with `FenceEnv`, written before enrolment is asked for;
    - `/etc/hosts` holds the hostname.
  - `TestTheHandedAuthorityIsInstalledAndNotHandedOn`: with `REET_EGRESS_CA` handed, the PEM is written to
    `/usr/local/share/ca-certificates/reet-vm-proxy.crt`, the stand-in `update-ca-certificates` is run, and
    `REET_EGRESS_CA` is not in the sign-ins file.
  - `TestPrepareUserDataEnablesTheBridge`: the user data holds a `reet-bridge.service` with `ExecStart=
    /usr/local/bin/reet agent vm bridge` and `ConditionPathExists=/dev/virtio-ports/reet.1`.
  - `TestHandedEnvInAFencedGuestAddsTheProxyEnvironment`, and `TestHandedEnvNeverHandsAReetName`.
  - `TestTheRelayUsesTheProxyOnlyInAFencedGuest`: in a fenced guest, `feature.HookProxyFromEnvironment` is set after
    `NewClient`; elsewhere it is not.
  - `TestAFencedGuestDoesNotUpdateItself`: `updateAgentBinary` (`internal/scan/agent_update.go`) in a fenced guest
    returns `A fenced VM's reet follows its template and is not updated in place.` and downloads nothing (spec
    section 6).
- [ ] **Step 2: Run** `go test ./internal/scan/ ./internal/vmhost/ ./internal/terminalhost/ ./internal/privateconn/
  -run 'Fenced|Authority|Bridge|HandedEnv|Relay' -count=1`. Expected: FAIL.
- [ ] **Step 3: Implement.**
  - In `privateconn.NewClient`, call `feature.HookProxyFromEnvironment.Set(tshttpproxy.ProxyFromEnvironment)` once,
    when `vmhost.InFencedGuest()` is true. Do not import `tailscale.com/feature/useproxy`, which would change every
    machine (research note, question 1).
  - Run `daemon-reexec` after writing the systemd drop-ins.
- [ ] **Step 4: Run the same command, then `go vet ./...`.** Expected: PASS, clean.
- [ ] **Step 5: Commit:** `git commit -m "Set up a fenced guest's proxy, authority and bridge at first boot"`

### Task 13: Setup asks, docs, and the checks on a KVM machine

**Files:**
- Modify: `internal/scan/agent_vm_setup.go`. Add step 5, **Fence VMs**: yes by default on a new set-up, no on a
  machine with VMs already. Each sign-in without a route is asked for its hosts.
- Modify: `docs/reet-microvms.md` (a "Fenced VMs" section: the commands and "What this does not defend against",
  word for word from the spec), `SECURITY.md` (the same limits)
- Create: `changelog.d/fenced-vms.md`, `docs/handoffs/log/VM-FENCE-1.md`
- Test: `internal/scan/agent_vm_setup_test.go`

- [ ] **Step 1: Write the failing tests:**
  - `TestSetupOffersToFenceANewMachine`: Enter gives fence on.
  - `TestSetupAsksAMachineWithVMsAndDefaultsToNo`.
- [ ] **Step 2: Run** `go test ./internal/scan/ -run Setup -count=1`. Expected: FAIL. **Step 3:** implement.
  **Step 4:** PASS.
- [ ] **Step 5: Write the docs and the changelog fragment.** The fragment is one bullet, starting `- **Fenced VMs**:`.
- [ ] **Step 6: Run the whole suite:** `go vet ./...`, then `go test -race ./...`. Expected: PASS.
- [ ] **Step 7: Run the checks on a KVM machine, as an ordinary user in the `kvm` group** (spec section 10), and
  record them in `docs/research/micro-vm-fence-spike.md` under "On the built feature":
  1. `reet agent vm prepare`, `fence on`, then `start`. The guest enrols, its relay connects through the proxy, and
     Sessions opens a terminal in it.
  2. `claude -p` answers, and `git push` and `gh pr create` work with fakes.
  3. `systemctl --user restart` of the host agent leaves the session working.
  4. Killing the egress process stops the VM at the next report.
  5. An old kept VM is refused and then starts with `--unfenced-once`.
  6. The real values are searched for in the guest's disk, the console, `egress.log` and the agent's log. None is
     found.
- [ ] **Step 7b: Commit:** `git commit -m "Ask about fencing in VM set-up and document fenced VMs"`
