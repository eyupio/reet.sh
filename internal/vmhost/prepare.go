package vmhost

import (
	"fmt"
	"io"
	"strings"
	"time"
)

// PrepareOptions is what a template is made from.
type PrepareOptions struct {
	// Image is a stock cloud image on this machine, and Reet the reet binary
	// its guests get: the host's own, so that both are one version.
	Image, Reet string
	// Packages are installed in the guest with apt.
	Packages []string
	// Setup holds scripts run in the guest in order, as its user, each by
	// the interpreter its first line names.
	Setup [][]byte
	// Timeout is how long the guest has; zero means 30 minutes.
	Timeout time.Duration
	// Progress gets what the guest says it has done, a line each.
	Progress io.Writer
}

// buildVM is the directory a template is built in. It is no VM's name, so
// nothing a person names can be this directory.
const buildVM = ".prepare"

// prepareMark starts each line the guest writes for the owner.
const prepareMark = "REET-PREPARE: "

// prepareUserData is the build VM's first-boot instructions: one script,
// with its output on the console, that stops at the first step that fails
// and says which. Whatever happens, the guest then powers off.
func prepareUserData(packages []string, setups int) []byte {
	script := `#!/bin/sh
# Made by reet agent vm prepare. Its output is the build VM's console.
set -eu
step="starting"
say() { echo "REET-PREPARE: $*"; }
trap 'if [ $? -ne 0 ]; then say "failed: $step"; fi' EXIT

step="reading the first-boot disc"
d=$(mktemp -d)
mount -o ro LABEL=CIDATA "$d"

step="installing reet"
install -m 0755 "$d/reet" /usr/local/bin/reet
v=$(/usr/local/bin/reet version)
say "installed $(echo "$v" | head -n 1)"
`
	if len(packages) > 0 {
		list := strings.Join(packages, " ")
		script += fmt.Sprintf(`
step="installing %[1]s"
export DEBIAN_FRONTEND=noninteractive
apt-get -q update
apt-get -q -y install %[1]s
# A large file that cannot be fetched is left as its pointer: without this the whole checkout fails.
if command -v git-lfs > /dev/null; then
  git lfs install --system --skip-repo
  git config --system lfs.skipdownloaderrors true
fi
say "installed %[1]s"
`, list)
	}
	script += `
# reet installs user services, and nobody has logged in: give ubuntu a
# service manager that outlasts a login first.
step="giving ubuntu a service manager"
loginctl enable-linger ubuntu
timeout 30 sh -c 'until [ -S /run/user/1000/bus ]; do sleep 1; done'
`
	for i := range setups {
		// Run through a shell so that a script with no first line still runs.
		script += fmt.Sprintf(`
step="running setup script %[2]d of %[3]d"
install -m 0755 "$d/setup-%[1]d" /run/reet-setup-%[1]d
sudo -u ubuntu -H env XDG_RUNTIME_DIR=/run/user/1000 sh -c '"$0"' /run/reet-setup-%[1]d
say "ran setup script %[2]d of %[3]d"
`, i, i+1, setups)
	}
	script += `
# A VM's disk can be larger than the template's, and nothing else in a VM
# would take the room: it has no first boot of its own.
step="making each VM grow its disk when it starts"
cat > /usr/local/sbin/reet-grow <<'GROW'
#!/bin/sh
root=$(findmnt -n -o SOURCE /)
growpart "/dev/$(lsblk -n -o PKNAME "$root")" "$(cat "/sys/class/block/${root#/dev/}/partition")" || true
resize2fs "$root" || true
echo "REET-VM: root $(df -h --output=size / | tail -n 1 | tr -d ' ')" > /dev/ttyS0
GROW
chmod 0755 /usr/local/sbin/reet-grow
cat > /etc/systemd/system/reet-grow.service <<'UNIT'
[Unit]
Description=Grow the root filesystem to the VM's disk
[Service]
Type=oneshot
ExecStart=/usr/local/sbin/reet-grow
[Install]
WantedBy=multi-user.target
UNIT
systemctl enable reet-grow.service

# A fenced VM reaches no time server, and no VM is told that its host slept.
# Its hardware clock is its host's, so it is set by that.
step="making each VM keep its host's time"
cat > /usr/local/sbin/reet-clock <<'CLOCK'
#!/bin/sh
host=$(cat /sys/class/rtc/rtc0/since_epoch) || exit 0
off=$((host - $(date +%s)))
if [ "${off#-}" -gt 2 ]; then date -s "@$host"; fi
CLOCK
chmod 0755 /usr/local/sbin/reet-clock
cat > /etc/systemd/system/reet-clock.service <<'UNIT'
[Unit]
Description=Set this VM's clock by its host's
[Service]
Type=oneshot
ExecStart=/usr/local/sbin/reet-clock
UNIT
cat > /etc/systemd/system/reet-clock.timer <<'UNIT'
[Unit]
Description=Set this VM's clock by its host's
[Timer]
OnBootSec=30
OnUnitActiveSec=30
AccuracySec=5
[Install]
WantedBy=timers.target
UNIT
systemctl enable reet-clock.timer

# What its host lets a VM have comes over the VM's channel at each start, and
# is kept in memory only: nothing of it is in this disk.
# A unit has no HOME, and reet does not start without one (seen in a guest).
# Its output goes by the journal: the serial login hangs up whatever had the
# console open before it started, and what such a unit then writes is lost.
# At its first start a VM also enrols under its host, as ubuntu, which needs
# the network and ubuntu's service manager; its code comes the same way.
step="making each VM enrol and take its sign-ins when it starts"
cat > /etc/systemd/system/reet-signins.service <<'UNIT'
[Unit]
Description=Enrol this VM and take what its host hands it
Wants=network-online.target
After=network-online.target user@1000.service
[Service]
Type=oneshot
Environment=HOME=/root
ExecStartPre=/bin/sh -c 'timeout 30 sh -c "until [ -S /run/user/1000/bus ]; do sleep 1; done" || true'
ExecStart=/usr/local/bin/reet agent vm take-signins
StandardOutput=journal+console
TimeoutStartSec=300
[Install]
WantedBy=multi-user.target
UNIT
systemctl enable reet-signins.service

# A fenced VM has no network device: its programs go out by this bridge to
# the proxy on its host. Only a fenced VM has the port it needs: elsewhere
# the bridge waits for it a while, then stops without failing. It needs a
# HOME like the unit above: without one reet exits at once and systemd gives up.
step="making a fenced VM go out by its host's proxy"
cat > /etc/systemd/system/reet-bridge.service <<'UNIT'
[Unit]
Description=Carry this VM's connections to its host's proxy
[Service]
Type=simple
Environment=HOME=/root
ExecStart=/usr/local/bin/reet agent vm bridge
Restart=on-failure
RestartSec=1
[Install]
WantedBy=multi-user.target
UNIT
systemctl enable reet-bridge.service

# A VM given a folder finds it on a read-only disk, and writes its work to a
# second as it stops, which its host reads once the VM has gone. A VM given
# none has no such disk, and take-work and give-work do nothing. The disks
# are found by the serials the kernel lists, as udev may not have linked them.
# It needs a HOME like the units above, or take-work and give-work exit at once.
step="making a VM take the folder it was given, and give back its work"
cat > /etc/systemd/system/reet-work.service <<'UNIT'
[Unit]
Description=Take the folder this VM was given, and give back its work
Before=user@1000.service
[Service]
Type=oneshot
RemainAfterExit=yes
Environment=HOME=/root
ExecStart=/usr/local/bin/reet agent vm take-work
ExecStop=/usr/local/bin/reet agent vm give-work
TimeoutStopSec=110
[Install]
WantedBy=multi-user.target
UNIT
systemctl enable reet-work.service
# It gives the work back once everything of ubuntu's has stopped, and its host waits only so long for both.
mkdir -p /etc/systemd/system/user@1000.service.d
printf '[Service]\nTimeoutStopSec=20\n' > /etc/systemd/system/user@1000.service.d/reet.conf

# Each VM made from this disk gets an identity of its own at its first start.
step="finishing"
: > /etc/machine-id
sync
say done
`
	out := "#cloud-config\nwrite_files:\n  - path: /run/reet-prepare.sh\n    permissions: '0755'\n    content: |\n"
	for _, line := range strings.Split(strings.TrimRight(script, "\n"), "\n") {
		if line == "" {
			out += "\n"
			continue
		}
		out += "      " + line + "\n"
	}
	return []byte(out + `runcmd:
  - systemctl stop serial-getty@ttyS0
  - netplan apply || true
  - /run/reet-prepare.sh > /dev/ttyS0 2>&1 || true
  - sync
  - poweroff
`)
}
