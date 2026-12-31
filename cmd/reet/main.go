// Command reet is a self-hosted like/bookmark/used tracker for skills.sh.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	pprof "net/http/pprof"
	"net/url"
	"os"
	"os/signal"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/eyupio/reet.sh/internal/agentupdate"
	"github.com/eyupio/reet.sh/internal/api"
	"github.com/eyupio/reet.sh/internal/backup"
	"github.com/eyupio/reet.sh/internal/clientconfig"
	"github.com/eyupio/reet.sh/internal/cliui"
	"github.com/eyupio/reet.sh/internal/lifecycle"
	"github.com/eyupio/reet.sh/internal/mail"
	"github.com/eyupio/reet.sh/internal/meta"
	"github.com/eyupio/reet.sh/internal/notify"
	"github.com/eyupio/reet.sh/internal/oidc"
	"github.com/eyupio/reet.sh/internal/ollamacloud"
	"github.com/eyupio/reet.sh/internal/scan"
	"github.com/eyupio/reet.sh/internal/setup"
	"github.com/eyupio/reet.sh/internal/skillfetch"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalcontrol"
	"github.com/eyupio/reet.sh/internal/terminalhost"
	"github.com/eyupio/reet.sh/web"
)

var (
	version = "dev"
	commit  = "unknown"
)

// truthy reads an on/off environment value: on, 1, true or yes, in any case.
func truthy(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "on", "1", "true", "yes":
		return true
	}
	return false
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == terminalhost.SessionEnvCommand {
		// Not in the help: tmux runs it to start a program with the sign-ins a VM was handed and its project's
		// variables. It comes before anything below reads an argument as reet's own: the rest are the program's, and
		// Cline's hold --tui.
		fmt.Fprintln(os.Stderr, terminalhost.RunWithHandedEnv(os.Args[2:]))
		os.Exit(1)
	}
	rawArgs := os.Args[1:]
	resumed, err := takeHomeContinuation(rawArgs)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	tuiFlag := false
	filtered := make([]string, 0, len(rawArgs))
	for len(rawArgs) > 0 && (rawArgs[0] == "--no-animation" || rawArgs[0] == "--non-interactive") {
		if rawArgs[0] == "--no-animation" {
			_ = os.Setenv("REET_NO_ANIMATION", "1")
		} else {
			_ = os.Setenv("REET_NON_INTERACTIVE", "1")
			_ = os.Setenv("REET_NO_TUI", "1")
		}
		rawArgs = rawArgs[1:]
	}
	for _, arg := range rawArgs {
		if arg == "--tui" {
			tuiFlag = true
			continue
		}
		filtered = append(filtered, arg)
	}
	bare := len(filtered) == 0
	cmd := "serve"
	args := filtered
	if !bare {
		cmd, args = args[0], args[1:]
	}
	available := cliui.Interactive(os.Stdin, os.Stdout)
	unavailableTUI := tuiFlag && !available
	if unavailableTUI && !structuredArgs(args) {
		fmt.Fprintln(os.Stderr, "reet: the interactive home needs a terminal")
		os.Exit(1)
	}
	tui := tuiFlag && available && !structuredArgs(args)
	home := bare && os.Getenv("REET_NO_TUI") == "" && available
	automatic := tui || home
	if resumed != nil || automatic {
		if !available {
			return
		}
		var initial []string
		if !bare && resumed == nil {
			initial = filtered
		}
		code, err := runHome(initial, resumed)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if code != 0 {
			os.Exit(code)
		}
		return
	}
	if usesClientDefaults(cmd, args) {
		if err := clientconfig.Apply(); err != nil {
			fmt.Fprintln(os.Stderr, "Client defaults:", err)
			os.Exit(1)
		}
	}
	scan.SetBuildCommit(commit)
	bannerCmd := cmd == "configure" || cmd == "install" || cmd == "init" ||
		cmd == "upgrade" || cmd == "update" || cmd == "doctor"
	banner := cliui.Terminal(os.Stdout) && !structuredArgs(args)
	if banner && bannerCmd {
		cliui.Banner(os.Stderr)
	}
	switch cmd {
	case "version", "--version", "-v":
		printVersion(os.Stdout, version, commit)
	case "help", "--help", "-h":
		cliui.Help(os.Stdout)
	case "terminal":
		if err := runTerminal(args, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	case "configure":
		if err := runConfigure(args, os.Stdin, os.Stderr); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	case "install", "init", "upgrade", "update", "doctor":
		if err := lifecycle.New(version, commit, os.Stdin, os.Stdout).Run(cmd, args); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	case "serve":
		f := flag.NewFlagSet("reet serve", flag.ExitOnError)
		config := f.String("config", "", "managed deployment.json path")
		envFile := f.String("env-file", "", "configuration file (default REET_ENV_FILE or .env)")
		f.Usage = func() {
			fmt.Fprintln(f.Output(), "Usage: reet serve [--config PATH]\n\nRun the web app. Open the listening address in your browser to create the owner account.\n\nOptions:")
			f.PrintDefaults()
			fmt.Fprint(f.Output(), `
Configuration (environment variables):
  REET_ADDR       Listening HOST:PORT (default :8080, all interfaces)
  REET_DATA_DIR   SQLite data directory (default ./data)
  REET_AUTH       accounts (default), token or none
  REET_TOKEN      Optional owner-setup bootstrap / legacy access token
  REET_SIGNUP     open to allow self-serve accounts (default invite-only)
  REET_SUPPORT_DESK  on to offer support tickets answered by this instance's administrators (default off)
  REET_CONTACT_EMAIL  Optional admin address shown for account/reset requests
  REET_TRUSTED_PROXIES  Reverse proxies (IPs or CIDR ranges, comma-separated) whose
                      X-Forwarded-For names the visitor for sign-in limits (default none).
                      List only the proxy's own address, and only a proxy that overwrites
                      or appends that header.
  REET_MAIL_OUTBOX_DIR  Local dev only: write emails here instead of sending
  REET_TOPICS     off to disable topic seeding
  REET_REFRESH    off to disable background metadata refresh
  REET_EVENTS_KEEP_DAYS  Days of activity to keep (default 365; 0 keeps it for ever)
  REET_RELAY_MAP_URL  Optional HTTPS Tailcat relay map for private agent connections
  REET_OIDC_ISSUER    Turn on sign-in through an identity provider (see docs/single-sign-on.md;
                      also REET_OIDC_CLIENT_ID, REET_OIDC_CLIENT_SECRET[_FILE], REET_OIDC_*)
  REET_REMOTE_TERMINALS  Legacy initial default; use reet terminal start|stop|restart|status
  REET_PPROF_ADDR        Optional local address (e.g. 127.0.0.1:6060) for /debug/pprof

Local example:
  REET_ADDR=127.0.0.1:8080 REET_DATA_DIR=./data reet serve
  Open http://127.0.0.1:8080 and create the owner account.

For a managed background server, use reet install --mode native or --mode compose.
Keep the data directory when updating. Stop the server or use a consistent SQLite
backup to preserve accounts, lists, teams and sync references.
`)
		}
		f.Parse(args)
		if f.NArg() != 0 {
			log.Fatal("unexpected serve arguments")
		}
		if *config != "" {
			if err := lifecycle.LoadServerConfig(*config); err != nil {
				log.Fatal(err)
			}
		}
		if err := applyServerEnvFile(*envFile); err != nil {
			log.Fatal(err)
		}
		if err := serve(); err != nil {
			log.Fatal(err)
		}
	case "healthcheck":
		if err := runHealthcheck(args, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	case "agent":
		if err := scan.RunAgent(args, os.Stdout, version); errors.Is(err, scan.ErrLibraryImportRemoved) {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		} else if err != nil {
			if len(args) > 0 && args[0] == "run" {
				log.Fatal(err) // its log wants the time
			}
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	case "sync":
		// Machines follow the library now; there is no plan to apply.
		fmt.Fprintln(os.Stderr, syncRemoved)
		os.Exit(2)
	case "setup":
		if err := setup.Run(args, os.Stdout, setup.HTTPRemote{}); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	case "scan":
		if err := scan.RunVersion(args, os.Stdout, version); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	case "recover-skill":
		if err := runSkillRecovery(args, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	case "backup":
		// Like serve, backup reads REET_DATA_DIR and REET_BACKUP_* from .env.
		if err := applyServerEnvFile(""); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if err := runBackup(args, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	case "branches":
		if code := runBranches(args, os.Stdout); code != 0 {
			os.Exit(code)
		}
	case terminalhost.PaneLogCopyCommand:
		// Not in the help: a machine's tmux runs it to copy a pane's output to its log.
		if err := terminalhost.CopyPaneLog(args, os.Stdin); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	default:
		fmt.Fprintln(os.Stderr, "usage: reet serve | reet agent | reet terminal | reet configure | reet install | reet upgrade | reet doctor | reet healthcheck | reet scan | reet setup | reet backup | reet recover-skill | reet branches | reet version | reet help")
		os.Exit(2)
	}
}

// syncRemoved is what reet sync says now that machines follow the library.
const syncRemoved = "reet sync has been removed. Archive or restore skills on the Skills page, and machines that follow your library keep up."

// printVersion answers the agent update protocol probe before the ordinary
// version line. The probe lets a newer agent know whether a target build can
// read the pending-update marker it would otherwise leave behind.
func printVersion(out io.Writer, version, commit string) {
	if os.Getenv("REET_AGENT_UPDATE_PROTOCOL") == "1" {
		fmt.Fprintln(out, scan.AgentUpdateProtocol)
		return
	}
	fmt.Fprintf(out, "reet %s (%s)\n", version, commit)
}

func serve() error {
	// An import staged through the running controller is put in place here,
	// before anything opens the database it replaces.
	switch applied, err := backup.ApplyPendingImport(env("REET_DATA_DIR", "./data")); {
	case err != nil:
		log.Printf("import: %v", err)
	case applied != nil:
		log.Printf("import: restored %s; the database that was live is %s", applied.ID, applied.Previous)
		for _, l := range applied.Report.Lines() {
			log.Printf("import: %s", l)
		}
	}
	terminalControl, err := terminalcontrol.Open(env("REET_DATA_DIR", "./data"), os.Getenv("REET_REMOTE_TERMINALS") == "on")
	if err != nil {
		return err
	}
	defer terminalControl.Close()
	proxies, err := api.ParseTrustedProxies(os.Getenv("REET_TRUSTED_PROXIES"))
	if err != nil {
		return err
	}
	keepDays, err := eventsKeepDays(os.Getenv("REET_EVENTS_KEEP_DAYS"))
	if err != nil {
		return err
	}
	publicURL := os.Getenv("REET_PUBLIC_URL")
	if publicURL == "" {
		publicURL = terminalControl.PublicURL()
	}
	if publicURL != "" {
		u, err := url.Parse(publicURL)
		if err != nil {
			return fmt.Errorf("REET_PUBLIC_URL must be an HTTP(S) origin without credentials, path, query or fragment")
		}
		validScheme := u.Scheme == "http" || u.Scheme == "https"
		plainPath := u.Path == "" || u.Path == "/"
		noExtras := u.Host != "" && u.User == nil && u.RawQuery == "" && u.Fragment == ""
		valid := validScheme && plainPath && noExtras
		if !valid {
			return fmt.Errorf("REET_PUBLIC_URL must be an HTTP(S) origin without credentials, path, query or fragment")
		}
	}
	st, err := store.Open(env("REET_DATA_DIR", "./data"))
	if err != nil {
		return err
	}
	defer st.Close()
	// Saved Projects become folder projects once; a later start finds nothing
	// to do. A failure is logged and never stops the controller: the saved
	// Projects stay readable and the next start tries again.
	if rep, err := st.MigrateProjectsToFolders(); err != nil {
		log.Printf("projects migration: not finished, will try again at the next start: %v", err)
	} else if rep.Created > 0 || rep.Failed > 0 {
		log.Printf("projects migration: %d accounts, %d folder projects made, %d accounts to try again", rep.Users, rep.Created, rep.Failed)
	}
	pruneExpired(st, keepDays)
	_, _ = st.PruneMail()
	mode := api.AuthMode(os.Getenv("REET_AUTH"))
	if terminalControl.AuthMode() != "" {
		mode = api.AuthMode(terminalControl.AuthMode())
	}
	switch mode {
	case "":
		mode = api.AuthAccounts
	case api.AuthAccounts, api.AuthToken, api.AuthNone:
	default:
		return fmt.Errorf("REET_AUTH must be accounts, token or none")
	}
	if mode == api.AuthAccounts && os.Getenv("REET_TOKEN") != "" {
		log.Printf("accounts enabled; REET_TOKEN is the setup bootstrap and scan token")
	}
	// A half-set configuration stops the server here, with what to fix, rather
	// than starting with single sign-on quietly off.
	sso, err := oidc.FromEnv(func(k string) string {
		if k == "REET_PUBLIC_URL" {
			return publicURL
		}
		return os.Getenv(k)
	})
	if err != nil {
		return err
	}
	if sso != nil && mode != api.AuthAccounts {
		return fmt.Errorf("single sign-on needs REET_AUTH=accounts (it is %s)", mode)
	}
	if sso != nil {
		log.Printf("single sign-on: enabled for %s; callback %s", sso.Issuer(), sso.RedirectURL())
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	servePprof(ctx)
	bcfg, berr := backup.FromEnv(os.Getenv)
	if berr != nil {
		log.Printf("backups: %v", berr)
	}
	backups := backup.New(st, bcfg)
	backups.Start(ctx)
	mailSettings := &mail.Settings{Store: st, Sealer: bcfg.Sealer, Env: mail.Config{
		BaseURL: publicURL, OutboxDir: strings.TrimSpace(os.Getenv(mail.EnvOutboxDir)),
	}}
	queue := &mail.Queue{Store: st, Settings: mailSettings}
	mailer := &mail.Mailer{Store: st, Settings: mailSettings, Queue: queue}
	notifier := &notify.Service{Store: st, Mail: mailer}
	backups.OnScheduledFailure(func(ownerID int64, reason string) {
		if ownerID != 0 {
			return // a person's own shelf copy shows its failure on their Backups page
		}
		now := time.Now()
		// One notice a day while it keeps failing.
		if err := notifier.Emit(ctx, notify.Event{Type: "staff_backup_failed", Key: "backup-failed:" + now.UTC().Format("2006-01-02"),
			Title: "A scheduled backup failed", Body: reason, Link: "/admin/backups", Tone: "warning",
			Data: mail.Data{Actor: reason, When: now}}); err != nil {
			log.Printf("backups: telling the administrators failed: %v", err)
		}
	})
	go queue.Loop(ctx, time.Minute)
	go notifier.Loop(ctx, time.Hour)
	mailNow := mailSettings.Current()
	if warning := mail.OutboxWarning(mailNow, mailNow.BaseURL); warning != "" {
		log.Printf("email: %s", warning)
	}
	signup := strings.EqualFold(strings.TrimSpace(os.Getenv("REET_SIGNUP")), "open") ||
		strings.TrimSpace(os.Getenv("REET_SIGNUP")) == "1" ||
		strings.EqualFold(strings.TrimSpace(os.Getenv("REET_SIGNUP")), "true")
	releases := agentupdate.NewChecker()
	go releases.Info(context.Background())
	ollamaCloud := ollamacloud.New(os.Getenv("OLLAMA_API_KEY"))
	h := api.New(st, meta.Default(os.Getenv("SKILLS_SH_TOKEN")), os.Getenv("REET_TOKEN"),
		api.WithRemoteTerminals(terminalControl.Enabled()),
		api.WithAuthMode(mode), api.WithVersion(version, commit), api.WithDebug(os.Getenv("REET_LOG") == "debug"),
		api.WithTopics(os.Getenv("REET_TOPICS") != "off"), api.WithPublicURL(publicURL),
		api.WithRefresh(os.Getenv("REET_REFRESH") != "off"), api.WithMaintenance(os.Getenv("REET_MAINTENANCE") != "off"), api.WithBackups(backups),
		api.WithSignup(signup), api.WithSupportDesk(truthy(os.Getenv("REET_SUPPORT_DESK"))), api.WithContactEmail(os.Getenv("REET_CONTACT_EMAIL")), api.WithTrustedProxies(proxies), api.WithMail(mailer), api.WithNotify(notifier),
		api.WithPrivateConnection(bcfg.Sealer, os.Getenv("REET_RELAY_MAP_URL")),
		api.WithGafferProviders(bcfg.Sealer),
		api.WithSkillFetcher(skillfetch.Fetcher{}), // the guarded default client
		api.WithReleaseChecker(releases), api.WithOIDC(sso), api.WithOllamaCloud(ollamaCloud))
	defer func() { terminalControl.Close(); h.Close() }()
	if err := terminalControl.Serve(h.SetRemoteTerminals, h.RemoteTerminalsAvailable, terminalcontrol.Options{Configure: h.ConfigureTerminalOrigin, Reason: h.RemoteTerminalsReason, PublicURL: h.RemoteTerminalPublicURL, AuthMode: h.RemoteTerminalAuthMode}); err != nil {
		return err
	}
	// Project runs interrupted by the last stop continue their pending members.
	h.ResumeProjectRuns(ctx)
	// Software batches interrupted by the last stop continue their pending machines.
	h.ResumeSoftwareBatches(ctx)
	// Setup copies too; text past its 24 hours is deleted first.
	h.ResumeSetupBatches(ctx)
	// Skills still waiting for their files are copied again.
	h.ResumeSkillCopies()
	mux := http.NewServeMux()
	mux.Handle("/api/", h)
	mux.Handle("/quick", h)
	mux.Handle("/healthz", h)
	mux.Handle("/mcp", h)
	mux.Handle("/oauth/", h)
	mux.Handle("/.well-known/", h)
	mux.Handle("/", api.WithHostedPages(h, web.Handler(publicURL, web.WithSignedIn(h.SignedIn), web.WithPublicPage(publicPageFor(st)), web.WithSitemapURLs(publicURLsFor(st)))))
	srv := &http.Server{Addr: env("REET_ADDR", ":8080"), Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go reportServer(ctx, st)
	go pruneEvery(ctx, st, keepDays, time.Hour)
	drained := make(chan struct{})
	go func() {
		defer close(drained)
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(shutdown)
	}()
	log.Printf("reet %s (%s) listening on %s auth=%s", version, commit, srv.Addr, mode)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	// ListenAndServe returns as soon as Shutdown starts; the store must stay
	// open until the requests in flight have finished.
	<-drained
	return nil
}

// eventsKeepDays reads REET_EVENTS_KEEP_DAYS, how many days of activity are
// kept: 365 when it is not set, and 0 to keep activity for ever.
func eventsKeepDays(v string) (int, error) {
	if v == "" {
		return 365, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("REET_EVENTS_KEEP_DAYS must be a whole number of days, or 0 to keep activity for ever: got %q", v)
	}
	return n, nil
}

// pruneExpired drops events older than keepDays days (none when it is 0) and
// the sessions and invites that have run out.
func pruneExpired(st *store.Store, keepDays int) {
	if keepDays > 0 {
		_ = st.PruneEvents(time.Now().AddDate(0, 0, -keepDays).UnixMilli())
	}
	_ = st.PruneSessions(time.Now().UnixMilli())
	_ = st.PruneInvites(time.Now().UnixMilli())
}

// pruneEvery repeats the start-up prune while the controller runs, so one
// that is never restarted does not keep them for good.
func pruneEvery(ctx context.Context, st *store.Store, keepDays int, every time.Duration) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			pruneExpired(st, keepDays)
		}
	}
}

// pprofAddrLoopback refuses an address that would publish the profiles past
// this host. A visitor who reaches /debug/pprof can read process details and
// cause memory or CPU pressure by profiling, so the bind must stay local.
func pprofAddrLoopback(addr string) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("REET_PPROF_ADDR %q is not a host:port address", addr)
	}
	if host == "" {
		return fmt.Errorf("REET_PPROF_ADDR %q binds to every interface; use 127.0.0.1:port, [::1]:port or localhost:port", addr)
	}
	if host == "localhost" {
		return nil
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return nil
	}
	return fmt.Errorf("REET_PPROF_ADDR %q is not a loopback address; use 127.0.0.1:port, [::1]:port or localhost:port", addr)
}

// servePprof exposes Go's profiles on an opt-in local address. It is off by
// default because the profiles reveal process details and must not be public.
func servePprof(ctx context.Context) {
	addr := strings.TrimSpace(os.Getenv("REET_PPROF_ADDR"))
	if addr == "" {
		return
	}
	if err := pprofAddrLoopback(addr); err != nil {
		log.Printf("pprof refused: %v", err)
		return
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/debug/pprof/", pprof.Index)
	mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("/debug/pprof/trace", pprof.Trace)
	srv := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(shutdown)
	}()
	go func() {
		log.Printf("pprof listening on %s", addr)
		if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
			log.Printf("pprof: %v", err)
		}
	}()
}

// Server identity belongs to the configured controller account, or the local
// instance owner. A container reports only its own visible filesystem.
func reportServer(ctx context.Context, st *store.Store) {
	report := func() {
		host := env("REET_ENV", "")
		if host == "" {
			host, _ = os.Hostname()
		}
		if host == "" {
			return
		}
		if controller := os.Getenv("REET_CONTROLLER_URL"); controller != "" {
			if err := scan.RunVersion([]string{"--server", controller, "--token", os.Getenv("REET_CONTROLLER_TOKEN"), "--env", host, "--prune", "--server-host"}, io.Discard, version); err != nil {
				log.Printf("controller scan failed: %v", err)
			}
			return
		}
		owner, ok, err := st.OwnerUser()
		if err != nil || !ok {
			return
		}
		if err := st.RegisterMachineFor(owner.ID, store.MachineInfo{Host: host, OS: runtime.GOOS, Arch: runtime.GOARCH, Version: version, Server: true}); err != nil {
			log.Printf("server registration failed: %v", err)
		}
	}
	report()
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			report()
		}
	}
}
