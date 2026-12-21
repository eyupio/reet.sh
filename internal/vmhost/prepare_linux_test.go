package vmhost

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// preparing gives the options for a prepare on stand-ins: an image and a
// reet that are plain files.
func preparing(t *testing.T, progress *bytes.Buffer) PrepareOptions {
	t.Helper()
	dir := t.TempDir()
	for name, content := range map[string]string{"stock.img": "stock", "reet": "reet's own binary"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return PrepareOptions{Image: filepath.Join(dir, "stock.img"), Reet: filepath.Join(dir, "reet"), Progress: progress}
}

const goodConsole = "[  1.0] kernel says things\nREET-PREPARE: installed reet dev\r\ncloud-init says things\nREET-PREPARE: done"

func TestPrepareMakesTheTemplate(t *testing.T) {
	h, bin := standIns(t)
	t.Setenv("STANDIN_CONSOLE", goodConsole)
	var progress bytes.Buffer
	o := preparing(t, &progress)
	o.Packages = []string{"tmux", "git"}
	o.Setup = [][]byte{[]byte("#!/bin/bash\necho one\n"), []byte("echo two\n")}
	build := filepath.Join(h.Dir, ".prepare")
	seed := filepath.Join(build, "seed.iso")
	if err := h.Prepare(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	// The disc is gone with the build directory; the QEMU stand-in kept a copy.
	_, names, files := readSeed(t, filepath.Join(bin, "seed.iso"))
	disk := filepath.Join(build, "disk.qcow2")
	if got, want := strings.TrimSpace(args(t, bin, "qemu-img")), "convert -O qcow2 "+o.Image+" "+disk+"\nresize -q "+disk+" 20G"; got != want {
		t.Errorf("qemu-img ran with\n%s\nwant\n%s", got, want)
	}
	if want := []string{"META-DATA.;1", "NETWORK-CONFIG.;1", "REET.;1", "SETUP-0.;1", "SETUP-1.;1", "USER-DATA.;1"}; strings.Join(names, " ") != strings.Join(want, " ") {
		t.Fatalf("the disc holds %q", names)
	}
	if string(files["REET.;1"]) != "reet's own binary" || string(files["SETUP-0.;1"]) != "#!/bin/bash\necho one\n" ||
		!bytes.HasPrefix(files["USER-DATA.;1"], []byte("#cloud-config\n")) {
		t.Errorf("the disc's files are not what was handed over")
	}
	qemu := args(t, bin, "qemu")
	for _, want := range []string{"file=" + disk + ",if=none,id=d0,format=qcow2",
		"-drive file=" + seed + ",if=none,id=s0,format=raw,readonly=on -device virtio-blk-pci,drive=s0", "-m 4096"} {
		if !strings.Contains(qemu, want) {
			t.Errorf("QEMU's arguments lack %q:\n%s", want, qemu)
		}
	}
	if got := progress.String(); got != "installed reet dev\ndone\n" {
		t.Errorf("progress was %q", got)
	}
	dated := bases(t, h)
	if info, err := os.Lstat(h.Template()); err != nil || info.Mode()&os.ModeSymlink == 0 || len(dated) != 1 {
		t.Fatalf("the template is not a link to one dated file: %v, %v", err, dated)
	}
	if _, err := os.Lstat(build); !os.IsNotExist(err) {
		t.Errorf("the build VM's directory was left: %v", err)
	}
	if vms, _ := h.List(); len(vms) != 0 {
		t.Errorf("the build VM is listed among the machine's VMs: %+v", vms)
	}
}

func TestPrepareFailsWhenTheGuestDoesNotSayDone(t *testing.T) {
	h, bin := standIns(t)
	for console, why := range map[string]string{
		"REET-PREPARE: installed reet dev\nREET-PREPARE: failed: installing tmux git": "the guest failed at installing tmux git",
		"the kernel panicked": "the guest shut down before it was done",
	} {
		t.Setenv("STANDIN_CONSOLE", console)
		err := h.Prepare(context.Background(), preparing(t, &bytes.Buffer{}))
		kept := filepath.Join(h.Dir, ".prepare", "console.log")
		if want := "The template was not made: " + why + ". The guest's console is at " + kept + "."; err == nil || err.Error() != want {
			t.Fatalf("Prepare: %v\nwant: %s", err, want)
		}
		if b, _ := os.ReadFile(h.Template()); string(b) != "template" {
			t.Fatalf("the earlier template now reads %q", b)
		}
		if b, _ := os.ReadFile(kept); !strings.Contains(string(b), strings.Split(console, "\n")[0]) {
			t.Fatalf("the console was not kept for the owner to read: %q", b)
		}
		// The disk is gigabytes on a real machine: only the console stays.
		if left := entries(t, filepath.Join(h.Dir, ".prepare")); len(left) != 1 {
			t.Fatalf("left in the build directory: %v", left)
		}
		standInsGone(t, bin, why)
	}
}

func TestPrepareStopsWhenItIsCutShort(t *testing.T) {
	h, bin := standIns(t)
	for name, cut := range map[string]func(*PrepareOptions) (context.Context, string){
		"cancelled": func(*PrepareOptions) (context.Context, string) {
			ctx, cancel := context.WithCancel(context.Background())
			time.AfterFunc(600*time.Millisecond, cancel)
			return ctx, "it was stopped"
		},
		"out of time": func(o *PrepareOptions) (context.Context, string) {
			o.Timeout = 600 * time.Millisecond
			return context.Background(), "the guest was not done after 600ms"
		},
	} {
		o := preparing(t, &bytes.Buffer{})
		ctx, why := cut(&o)
		began := time.Now()
		err := h.Prepare(ctx, o)
		if err == nil || !strings.HasPrefix(err.Error(), "The template was not made: "+why+". ") {
			t.Fatalf("%s: %v", name, err)
		}
		if took := time.Since(began); took > 3*time.Second {
			t.Errorf("%s: it took %s to stop", name, took)
		}
		standInsGone(t, bin, name)
		// The stand-in writes no console; a real QEMU's would be all that is left.
		if left := entries(t, filepath.Join(h.Dir, ".prepare")); len(left) != 0 {
			t.Fatalf("%s: left in the build directory: %v", name, left)
		}
		if b, _ := os.ReadFile(h.Template()); string(b) != "template" {
			t.Fatalf("%s: the earlier template now reads %q", name, b)
		}
	}
}

// A full disk on the machine pauses the build VM in QEMU, and nothing in the guest can say so: without asking QEMU,
// prepare sat silent until its timeout (seen on a real machine, after the last setup script, at 96% used).
func TestPrepareStopsWhenQEMUPausesTheBuildVM(t *testing.T) {
	h, bin := standIns(t)
	asked := ""
	was := qmpStatus
	qmpStatus = func(socket string) (string, error) { asked = socket; return "io-error", nil }
	t.Cleanup(func() { qmpStatus = was })
	o := preparing(t, &bytes.Buffer{})
	o.Timeout = time.Minute
	began := time.Now()
	err := h.Prepare(context.Background(), o)
	if err == nil || !strings.HasPrefix(err.Error(), "The template was not made: QEMU paused the build VM because it could not write the VM's disk. "+
		"This machine's disk is most likely full: free some room for "+h.Dir) {
		t.Fatalf("Prepare = %v", err)
	}
	if took := time.Since(began); took > 5*time.Second {
		t.Errorf("it took %s to see the pause", took)
	}
	if want := filepath.Join(h.Dir, ".prepare", "qmp.sock"); asked != want {
		t.Errorf("asked %q, want the build VM's socket %q", asked, want)
	}
	standInsGone(t, bin, "paused")
	if b, _ := os.ReadFile(h.Template()); string(b) != "template" {
		t.Fatalf("the earlier template now reads %q", b)
	}
}

func TestASecondPrepareIsRefusedWhileOneRuns(t *testing.T) {
	h, _ := standIns(t)
	ctx, cancel := context.WithCancel(context.Background())
	first := make(chan error, 1)
	go func() { first <- h.Prepare(ctx, preparing(t, &bytes.Buffer{})) }()
	build := filepath.Join(h.Dir, ".prepare", "vm.json")
	for range 200 {
		if _, err := os.Stat(build); err == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := h.Prepare(context.Background(), preparing(t, &bytes.Buffer{})); err == nil || err.Error() != "Another prepare is running on this machine." {
		t.Errorf("a second prepare: %v", err)
	}
	if _, err := os.Stat(build); err != nil {
		t.Errorf("the second prepare cleared the first one's build VM: %v", err)
	}
	cancel()
	if err := <-first; err == nil {
		t.Fatal("the first prepare, cancelled, made a template")
	}
}

func TestPrepareClearsWhatAnEarlierRunLeft(t *testing.T) {
	h, _ := standIns(t)
	// A prepare whose command was killed: its build VM still runs.
	left := exec.Command("sleep", "30")
	if err := left.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { left.Process.Kill() })
	go left.Wait()
	build := filepath.Join(h.Dir, ".prepare")
	if err := os.Mkdir(build, 0o700); err != nil {
		t.Fatal(err)
	}
	start, _ := processStart(left.Process.Pid)
	b, _ := json.Marshal(record{Name: ".prepare", QEMUPid: left.Process.Pid, QEMUStart: start})
	for name, content := range map[string][]byte{"vm.json": b, "disk.qcow2": []byte("half a disk")} {
		if err := os.WriteFile(filepath.Join(build, name), content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("STANDIN_CONSOLE", goodConsole)
	if err := h.Prepare(context.Background(), preparing(t, &bytes.Buffer{})); err != nil {
		t.Fatal(err)
	}
	if !gone(left.Process.Pid, start) {
		t.Fatal("the earlier build VM is still running")
	}
	if b, _ := os.ReadFile(h.Template()); string(b) == "half a disk" {
		t.Fatal("the earlier run's half-made disk became the template")
	}
}

func TestStopAllEndsAPrepareUnderWay(t *testing.T) {
	h, _ := standIns(t)
	done := make(chan error, 1)
	go func() { done <- h.Prepare(context.Background(), preparing(t, &bytes.Buffer{})) }()
	for range 200 {
		if _, err := os.Stat(filepath.Join(h.Dir, ".prepare", "vm.json")); err == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if n, err := h.StopAll(0); n != 1 || err != nil {
		t.Errorf("StopAll during a prepare = %d, %v", n, err)
	}
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("a prepare whose VM was stopped made a template")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the prepare went on after its VM was stopped")
	}
}

func TestPrepareRefusesWhatItCannotUse(t *testing.T) {
	h, bin := standIns(t)
	for name, edit := range map[string]func(*PrepareOptions){
		"no image":                    func(o *PrepareOptions) { o.Image = filepath.Join(t.TempDir(), "none") },
		"no reet":                     func(o *PrepareOptions) { o.Reet = filepath.Join(t.TempDir(), "none") },
		"a package that is a command": func(o *PrepareOptions) { o.Packages = []string{"tmux; reboot"} },
	} {
		o := preparing(t, &bytes.Buffer{})
		edit(&o)
		if err := h.Prepare(context.Background(), o); err == nil {
			t.Errorf("%s: prepared", name)
		}
	}
	if args(t, bin, "qemu") != "" {
		t.Error("a build VM was started all the same")
	}
}

func TestPrepareUserDataSaysWhatTheGuestDoes(t *testing.T) {
	full := string(prepareUserData([]string{"tmux", "git"}, 2))
	at := -1
	for _, step := range []string{"#cloud-config\n", "mount -o ro LABEL=CIDATA", `install -m 0755 "$d/reet" /usr/local/bin/reet`,
		"apt-get -q update", "apt-get -q -y install tmux git", "git config --system lfs.skipdownloaderrors true", "loginctl enable-linger ubuntu",
		`sudo -u ubuntu -H env XDG_RUNTIME_DIR=/run/user/1000 sh -c '"$0"' /run/reet-setup-0`, "/run/reet-setup-1",
		"systemctl enable reet-grow.service", "systemctl enable reet-clock.timer",
		`step="making each VM enrol and take its sign-ins when it starts"`,
		"      Wants=network-online.target",
		"      After=network-online.target user@1000.service",
		"      Environment=HOME=/root",
		`      ExecStartPre=/bin/sh -c 'timeout 30 sh -c "until [ -S /run/user/1000/bus ]; do sleep 1; done" || true'`,
		"      ExecStart=/usr/local/bin/reet agent vm take-signins\n",
		"      StandardOutput=journal+console",
		"      TimeoutStartSec=300",
		"systemctl enable reet-signins.service", ": > /etc/machine-id", `say done`, "- poweroff"} {
		next := strings.Index(full, step)
		if next < at || next < 0 {
			t.Fatalf("%q is missing or out of order in:\n%s", step, full)
		}
		at = next
	}
	bare := string(prepareUserData(nil, 0))
	if strings.Contains(bare, "apt-get") || strings.Contains(bare, "reet-setup") {
		t.Errorf("with no packages and no setup the guest still installs or runs something:\n%s", bare)
	}
	// Every line of the script sits inside the YAML block that carries it.
	for _, line := range strings.Split(full[strings.Index(full, "content: |\n")+11:strings.Index(full, "runcmd:")], "\n") {
		if line != "" && !strings.HasPrefix(line, "      ") {
			t.Fatalf("a line of the script would end its block: %q", line)
		}
	}
}

// A fenced VM's programs go out by its bridge. In an unfenced VM the bridge finds no port and stops cleanly, which
// is no failure to restart for.
func TestPrepareUserDataEnablesTheBridge(t *testing.T) {
	full := string(prepareUserData(nil, 0))
	unit := strings.Join([]string{"cat > /etc/systemd/system/reet-bridge.service <<'UNIT'", "[Unit]",
		"Description=Carry this VM's connections to its host's proxy",
		"[Service]", "Type=simple", "Environment=HOME=/root", "ExecStart=/usr/local/bin/reet agent vm bridge", "Restart=on-failure", "RestartSec=1",
		"[Install]", "WantedBy=multi-user.target", "UNIT", "systemctl enable reet-bridge.service"}, "\n      ")
	at := strings.Index(full, unit)
	if at < strings.Index(full, "systemctl enable reet-signins.service") || at > strings.Index(full, ": > /etc/machine-id") {
		t.Fatalf("the bridge's unit is missing or out of place in:\n%s", full)
	}
}

// A VM given a folder takes it at its start, before ubuntu's service manager, and gives its work back as it stops,
// within the time its host waits.
func TestTheTemplateInstallsReetWork(t *testing.T) {
	full := string(prepareUserData(nil, 0))
	unit := strings.Join([]string{"cat > /etc/systemd/system/reet-work.service <<'UNIT'", "[Unit]",
		"Description=Take the folder this VM was given, and give back its work",
		"Before=user@1000.service",
		"[Service]", "Type=oneshot", "RemainAfterExit=yes", "Environment=HOME=/root",
		"ExecStart=/usr/local/bin/reet agent vm take-work",
		"ExecStop=/usr/local/bin/reet agent vm give-work", "TimeoutStopSec=110",
		"[Install]", "WantedBy=multi-user.target", "UNIT", "systemctl enable reet-work.service"}, "\n      ")
	at := strings.Index(full, unit)
	if at < strings.Index(full, "systemctl enable reet-bridge.service") || at > strings.Index(full, ": > /etc/machine-id") {
		t.Fatalf("reet-work's unit is missing or out of place in:\n%s", full)
	}
}

// Every reet command applies the client's defaults first, which needs a HOME, and systemd gives a system unit none:
// without the line reet exits at once (take-work and give-work did, so a copied folder never reached its VM).
func TestEveryUnitThatRunsReetGivesItAHome(t *testing.T) {
	units := strings.Split(string(prepareUserData(nil, 0)), "cat > /etc/systemd/system/")[1:]
	if len(units) == 0 {
		t.Fatal("the template installs no units")
	}
	for _, unit := range units {
		unit = unit[:strings.Index(unit, "\n      UNIT\n")]
		if strings.Contains(unit, "/usr/local/bin/reet ") && !strings.Contains(unit, "\n      Environment=HOME=/root\n") {
			t.Errorf("this unit runs reet with no HOME:\n%s", unit)
		}
	}
}

// The refusal is known before anything is fetched or booted, so it comes then.
func TestPrepareOverAHandPlacedTemplateInUseIsRefusedBeforeItStarts(t *testing.T) {
	h, bin := standIns(t)
	if _, err := h.Start("a"); err != nil {
		t.Fatal(err)
	}
	before := args(t, bin, "qemu-img")
	t.Setenv("STANDIN_CONSOLE", goodConsole)
	err := h.Prepare(context.Background(), preparing(t, &bytes.Buffer{}))
	want := "These VMs were made from a template put there by hand and would lose it: a. Destroy them first."
	if err == nil || err.Error() != want {
		t.Fatalf("Prepare: %v", err)
	}
	if after := args(t, bin, "qemu-img"); after != before {
		t.Fatalf("a disk was made for a prepare that could not end well:\n%s", after)
	}
	if _, err := os.Lstat(filepath.Join(h.Dir, ".prepare")); !os.IsNotExist(err) {
		t.Fatalf("the refused prepare left a build directory: %v", err)
	}
}

// A template that cannot be put in place at the very end is a failed prepare
// like any other: the owner is told, and only the console stays.
func TestPrepareThatCannotPlaceItsTemplateLeavesOnlyTheConsole(t *testing.T) {
	h, bin := standIns(t)
	// Something in the way of the link's new name that cannot be moved aside.
	if err := os.MkdirAll(filepath.Join(h.Template()+".new", "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("STANDIN_CONSOLE", goodConsole)
	err := h.Prepare(context.Background(), preparing(t, &bytes.Buffer{}))
	kept := filepath.Join(h.Dir, ".prepare", "console.log")
	if err == nil || !strings.HasPrefix(err.Error(), "The template was not made: ") ||
		!strings.HasSuffix(err.Error(), ". The guest's console is at "+kept+".") || strings.Contains(err.Error(), "..") {
		t.Fatalf("Prepare: %v", err)
	}
	if left := entries(t, filepath.Join(h.Dir, ".prepare")); len(left) != 1 {
		t.Fatalf("left in the build directory: %v", left)
	}
	if b, _ := os.ReadFile(h.Template()); string(b) != "template" {
		t.Fatalf("the earlier template now reads %q", b)
	}
	standInsGone(t, bin, "a template that could not be placed")
}

// A machine locked while the image was copied must not boot a guest
// afterwards: the question is asked again at the boot, as a start asks it.
func TestPrepareAsksAgainJustBeforeItBoots(t *testing.T) {
	h, bin := standIns(t)
	asked := 0
	h.Refuse = func() error {
		asked++
		if !strings.Contains(args(t, bin, "qemu-img"), "resize") {
			t.Error("the lock was asked about before the disk was made, not at the boot")
		}
		return errors.New("This machine is locked. Run reet agent unlock first.")
	}
	t.Setenv("STANDIN_CONSOLE", goodConsole)
	err := h.Prepare(context.Background(), preparing(t, &bytes.Buffer{}))
	if err == nil || err.Error() != "This machine is locked. Run reet agent unlock first." || asked != 1 {
		t.Fatalf("Prepare: %v, asked %d times", err, asked)
	}
	if _, err := os.Stat(filepath.Join(bin, "qemu.pid")); err == nil {
		t.Fatal("a guest was booted on a machine that refused it")
	}
	if _, err := os.Lstat(filepath.Join(h.Dir, ".prepare")); !os.IsNotExist(err) {
		t.Fatalf("the refused prepare left a build directory: %v", err)
	}
	if b, _ := os.ReadFile(h.Template()); string(b) != "template" {
		t.Fatalf("the earlier template now reads %q", b)
	}
}
