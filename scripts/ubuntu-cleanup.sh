#!/usr/bin/env bash
set -euo pipefail

# ==============================================================================
#  Ubuntu Cleanup — interactive edition
#
#    sudo ./ubuntu-cleanup.sh                 interactive menus (default)
#    sudo ./ubuntu-cleanup.sh --dry-run       show what would happen
#    sudo ./ubuntu-cleanup.sh --safe --yes    non-interactive, safe defaults
#    sudo ./ubuntu-cleanup.sh --aggressive --yes
#    sudo ./ubuntu-cleanup.sh --text          plain numbered menus, no whiptail
#    sudo ./ubuntu-cleanup.sh --safe --yes --with docker
#                                             also run steps that are off by default
#    sudo ./ubuntu-cleanup.sh --safe --with docker --install-cron
#                                             make sure cron runs that every week,
#                                             then carry on with this run
#    sudo ./ubuntu-cleanup.sh --install-cron --schedule '30 4 * * *'
#    sudo ./ubuntu-cleanup.sh --uninstall-cron
#
#  --with and --without take step ids, comma separated: apt rc journal
#  translations snap recommends logs usercache docker buildkit volumes gomod
#  bleachbit fstrim.
#
#  Menus use whiptail (preinstalled on Ubuntu). If it's missing the script
#  offers to install it, otherwise falls back to plain text menus.
#
#  v2.6: The cron job is now a line in the steps menu itself ("Schedule: ..."),
#        where it can be seen and ticked, instead of a question asked after
#        the menus. Ticking it asks how often and installs or updates the job.
#
#  v2.5: The menus now offer the cron job themselves: after you pick the steps,
#        the script asks whether to run that same selection on a schedule
#        (weekly, daily or monthly), so no option needs typing. It asks only
#        when the job is missing or differs; --install-cron still works.
#
#  v2.4: New steps, both off unless asked for. "buildkit" empties the build cache
#        of the default builder and of every running buildx builder container
#        (buildx_buildkit_*), which "docker system prune" never touches.
#        "volumes" removes unused anonymous volumes. The summary now shows
#        Docker's own space report and what is largest under /var/lib, so a
#        disk that stays full says why.
#
#  v2.3: --install-cron installs only when the cron job is missing or differs
#        from this script and these options, and then carries on with the run
#        instead of stopping. Without --schedule it keeps the schedule already
#        installed.
#
#  v2.2: --with/--without choose steps without the menus, and a step named with
#        --with runs unattended (snap removal still always asks). --install-cron
#        copies the script to /usr/local/sbin and schedules it in /etc/cron.d.
#
#  v2.1: BleachBit runs targeted cleaners only — it no longer wipes ~/.cache,
#        so the Go build cache (~/.cache/go-build) and other dev caches are
#        preserved. Docker prune no longer deletes volumes. Optional new step
#        trims the Go module cache (go clean -modcache). Log file self-truncates.
# ==============================================================================

export DEBIAN_FRONTEND=noninteractive
export NEWT_COLORS='
root=,black
window=white,black
border=cyan,black
title=cyan,black
textbox=white,black
button=black,cyan
actbutton=black,cyan
checkbox=white,black
actcheckbox=black,cyan
compactbutton=white,black
listbox=white,black
actlistbox=black,cyan
actsellistbox=black,cyan
'

# Adapted from https://gist.github.com/jnnngs/827a04427ea1199986b71dd1141015d2
VERSION="2.6-desk"
MODE=""            # safe | aggressive
ASSUME_YES=false
DRY_RUN=false
UI="whiptail"      # whiptail | text
LOGFILE="/var/log/ubuntu-cleanup.log"
WITH=""            # step ids to add, comma separated
WITHOUT=""         # step ids to drop, comma separated
CRON_ACTION=""     # install | uninstall
CRON_SCHEDULE="17 3 * * 0"   # Sundays at 03:17
SCHEDULE_GIVEN=false
CRON_FILE="/etc/cron.d/ubuntu-cleanup"
CRON_BIN="/usr/local/sbin/ubuntu-cleanup"
CRON_OUT="/var/log/ubuntu-cleanup-cron.log"
declare -A FORCED=()
declare -a CRON_MSGS=()   # what the cron install did, said after the banner clears the screen

# ------------------------------------------------------------------ colours --
has_cmd() { command -v "$1" >/dev/null 2>&1; }
if [[ -t 1 ]] && ncol=$(tput colors 2>/dev/null) && ((ncol >= 8)); then
  BOLD=$(tput bold); DIM=$(tput dim); RST=$(tput sgr0)
  RED=$(tput setaf 1); GRN=$(tput setaf 2); YLW=$(tput setaf 3)
  BLU=$(tput setaf 4); MAG=$(tput setaf 5); CYN=$(tput setaf 6); WHT=$(tput setaf 7)
else
  BOLD="" DIM="" RST="" RED="" GRN="" YLW="" BLU="" MAG="" CYN="" WHT=""
fi
OK="${GRN}✔${RST}"; FAIL="${RED}✘${RST}"; SKIP="${DIM}–${RST}"; ARROW="${CYN}➜${RST}"

hr()   { printf '%s────────────────────────────────────────────────────────────────────────%s\n' "$DIM" "$RST"; }
info() { printf '  %s %s\n' "$ARROW" "$*"; }
good() { printf '  %s %s\n' "$OK" "$*"; }
warn() { printf '  %s%s⚠ %s%s\n' "$BOLD" "$YLW" "$*" "$RST"; }
err()  { printf '  %s%s✘ %s%s\n' "$BOLD" "$RED" "$*" "$RST" >&2; }

banner() {
  clear 2>/dev/null || true
  printf '%s%s' "$BOLD" "$CYN"
  cat <<'EOF'
   _   _ _                 _            ____ _
  | | | | |__  _   _ _ __ | |_ _   _   / ___| | ___  __ _ _ __  _   _ _ __
  | | | | '_ \| | | | '_ \| __| | | | | |   | |/ _ \/ _` | '_ \| | | | '_ \
  | |_| | |_) | |_| | | | | |_| |_| | | |___| |  __/ (_| | | | | |_| | |_) |
   \___/|_.__/ \__,_|_| |_|\__|\__,_|  \____|_|\___|\__,_|_| |_|\__,_| .__/
                                                                    |_|
EOF
  printf '%s' "$RST"
  printf '  %sv%s%s  •  %s  •  %s\n\n' "$DIM" "$VERSION" "$RST" \
    "$(. /etc/os-release 2>/dev/null && echo "${PRETTY_NAME:-Ubuntu}")" \
    "$(df -h / | awk 'NR==2{print $3" used of "$2" ("$5")"}')"
}

# ------------------------------------------------------------- run helpers --
# run CMD...  — executes (or prints in dry-run), indents output, logs to file.
run() {
  if $DRY_RUN; then
    printf '      %s(dry-run)%s %s\n' "$DIM" "$RST" "$*"
    return 0
  fi
  printf '\n$ %s\n' "$*" >>"$LOGFILE"
  "$@" 2>&1 | tee -a "$LOGFILE" | sed "s/^/      ${DIM}/; s/\$/${RST}/" || return "${PIPESTATUS[0]}"
}

used_bytes() { df --output=used -B1 / | tail -1 | tr -d ' '; }
human() {
  local b=$1 s=("B" "KiB" "MiB" "GiB" "TiB") i=0 sign=""
  ((b < 0)) && { sign="-"; b=$((-b)); }
  while ((b >= 1024 && i < 4)); do b=$((b / 1024)); ((i++)); done
  printf '%s%d %s' "$sign" "$b" "${s[$i]}"
}

declare -a RESULT_NAMES=() RESULT_STATUS=() RESULT_FREED=()
TOTAL_BEFORE=0

# step "Title" function  — runs a task with timing, space delta and status.
# A task returning 99 means "skipped by user".
step() {
  local title="$1" fn="$2" before after t0 rc=0
  printf '\n%s%s▶ %s%s\n' "$BOLD" "$BLU" "$title" "$RST"
  before=$(used_bytes); t0=$SECONDS
  if "$fn"; then rc=0; else rc=$?; fi
  after=$(used_bytes)
  local freed=$((before - after))
  RESULT_NAMES+=("$title"); RESULT_FREED+=("$freed")
  if ((rc == 0)); then
    RESULT_STATUS+=("$OK");   good "done in $((SECONDS - t0))s, freed $(human "$freed")"
  elif ((rc == 99)); then
    RESULT_STATUS+=("$SKIP"); info "skipped"
  else
    RESULT_STATUS+=("$FAIL"); warn "finished with errors (exit $rc) — see $LOGFILE"
  fi
}

# ------------------------------------------------------------------- UI ---
parse_args() {
  while (($#)); do
    case "$1" in
      --safe)        MODE=safe ;;
      --aggressive)  MODE=aggressive ;;
      --yes|-y)      ASSUME_YES=true ;;
      --dry-run)     DRY_RUN=true ;;
      --text)        UI=text ;;
      --with)        [[ $# -ge 2 ]] || { err "--with needs step ids"; exit 2; }; WITH+="${WITH:+,}$2"; shift ;;
      --without)     [[ $# -ge 2 ]] || { err "--without needs step ids"; exit 2; }; WITHOUT+="${WITHOUT:+,}$2"; shift ;;
      --install-cron)   CRON_ACTION=install ;;
      --uninstall-cron) CRON_ACTION=uninstall ;;
      --schedule)    [[ $# -ge 2 ]] || { err "--schedule needs a cron expression"; exit 2; }; CRON_SCHEDULE="$2"; SCHEDULE_GIVEN=true; shift ;;
      -h|--help)     sed -n '4,24p' "$0" | sed 's/^# \{0,1\}//'; exit 0 ;;
      *) err "Unknown option: $1"; exit 2 ;;
    esac; shift
  done
}

require_root() {
  if [[ $EUID -ne 0 ]]; then
    err "Please run as root:  sudo $0 $*"
    exit 1
  fi
}

# Read the actual PTY after sudo and between menus (Desk panes can resize).
fit_menu() {
  [[ $UI == whiptail ]] || return 0
  local rows cols
  if ! read -r rows cols < <(stty size 2>/dev/null) || (( rows < 24 || cols < 78 )); then
    UI=text
    return 0
  fi
  menu_width=$((cols < 94 ? cols - 2 : 92))
  menu_height=$((rows < 28 ? rows - 2 : 26))
}

ensure_ui() {
  $ASSUME_YES && { UI=text; return; }
  [[ -t 0 ]] || { err "Use a terminal or explicitly pass --yes."; exit 1; }
  fit_menu
  [[ $UI == text ]] && return
  has_cmd whiptail && return
  $DRY_RUN && { UI=text; return; }
  warn "whiptail (menu library) not found."
  local a; read -r -p "  Install it now? [Y/n] " a; a=${a:-Y}
  if [[ $a =~ ^[Yy] ]]; then
    apt-get update -y >/dev/null 2>&1 || true
    apt-get install -y whiptail >/dev/null 2>&1 && has_cmd whiptail && return
    warn "Install failed."
  fi
  UI=text
  info "Falling back to plain text menus."
}

# yesno "Question" Y|N
yesno() {
  fit_menu
  local q="$1" def="${2:-N}"
  if $ASSUME_YES; then [[ $def == Y ]]; return; fi
  if [[ $UI == whiptail ]]; then
    local extra=(); [[ $def == N ]] && extra=(--defaultno)
    whiptail --title "Ubuntu Cleanup" "${extra[@]}" --yesno "$q" 18 74
    return
  fi
  local p ans; [[ $def == Y ]] && p="[Y/n]" || p="[y/N]"
  read -r -p "  $q $p " ans || return 1; ans=${ans:-$def}
  [[ $ans =~ ^[Yy] ]]
}

msgbox() {
  fit_menu
  $ASSUME_YES && { printf '%s\n' "$1"; return; }
  if [[ $UI == whiptail ]]; then
    whiptail --title "Ubuntu Cleanup" --scrolltext --msgbox "$1" 22 76
  else
    printf '\n%s\n' "$1"; read -r -p "  Press Enter to continue… " _ || true
  fi
}

choose_mode() {
  [[ -n $MODE ]] && return
  if [[ $UI == whiptail ]]; then
    MODE=$(whiptail --title "Ubuntu Cleanup — profile" --radiolist \
      "Choose a cleanup profile. You can fine-tune the steps on the next screen.\n\nSpace selects, Enter confirms." 15 74 2 \
      safe       "Dev machine — keep logs & caches, conservative"   ON \
      aggressive "Reclaim everything reasonable (logs, caches, tmp)" OFF \
      3>&1 1>&2 2>&3) || { info "Cancelled."; exit 0; }
  else
    printf '\n  %s1)%s Safe        keep logs & caches\n  %s2)%s Aggressive  reclaim everything reasonable\n' "$BOLD" "$RST" "$BOLD" "$RST"
    local a; read -r -p "  Profile [1]: " a; a=${a:-1}
    [[ $a == 2 ]] && MODE=aggressive || MODE=safe
  fi
}

# Task registry:  id | label | default(safe) | default(aggressive)
TASKS=(
  "apt|APT autoremove, clean, autoclean|ON|ON"
  "rc|Purge leftover kernel configs (rc state)|ON|ON"
  "journal|Journald vacuum (safe: keep 7 days / aggressive: wipe)|ON|ON"
  "translations|APT: stop downloading translations (persistent)|ON|ON"
  "snap|Remove snapd and all snaps (asks again before purging)|OFF|OFF"
  "recommends|APT: disable Recommends/Suggests (persistent, changes future installs)|OFF|OFF"
  "logs|Delete crash reports and rotated logs|OFF|ON"
  "usercache|Clear your user's ~/.cache (incl. dev build caches)|OFF|ON"
  "docker|Docker: prune unused images and stopped containers|OFF|OFF"
  "buildkit|Docker: empty build caches, incl. buildx builder containers|OFF|OFF"
  "volumes|Docker: remove unused anonymous volumes|OFF|OFF"
  "gomod|Go module cache trim (go clean -modcache)|OFF|OFF"
  "bleachbit|BleachBit targeted cleaners (installs it if missing)|OFF|ON"
  "fstrim|fstrim all mounted filesystems|OFF|ON"
  "cron|Schedule: run the ticked steps automatically from cron|OFF|OFF"
)
declare -A SELECTED=()

choose_tasks() {
  fit_menu
  local -A short=(
    [apt]="Autoremove packages and clean APT"
    [journal]="Vacuum logs (safe 7 days, aggressive wipe)"
    [translations]="Disable APT translations permanently"
    [snap]="Remove snapd and all snaps"
    [recommends]="Disable APT recommendations permanently"
    [usercache]="Clear user cache including build caches"
    [docker]="Prune images and stopped containers"
    [buildkit]="Empty Docker and buildx caches"
    [volumes]="Prune unused anonymous Docker volumes"
    [bleachbit]="Run cleaners (install if missing)"
    [cron]="Schedule selected steps automatically"
  )
  local t id label dsafe daggr def
  local -a items=()
  for t in "${TASKS[@]}"; do
    IFS='|' read -r id label dsafe daggr <<<"$t"
    [[ $MODE == safe ]] && def=$dsafe || def=$daggr
    if [[ $id == cron && -f $CRON_FILE ]]; then
      label="Schedule: update the installed cron job to the ticked steps"
    fi
    if [[ $UI == whiptail ]]; then
      label=${short[$id]:-$label}
      items+=("$id" "$label" "$def")
    elif $ASSUME_YES; then
      [[ $def == ON ]] && SELECTED[$id]=1
    else
      printf '  [%s] %-12s %s\n' "$([[ $def == ON ]] && echo x || echo ' ')" "$id" "$label"
      [[ $def == ON ]] && SELECTED[$id]=1
    fi
  done
  if [[ $UI == whiptail ]]; then
    local picked
    picked=$(whiptail --title "Ubuntu Cleanup — steps (${MODE^^} profile)" --separate-output --checklist \
      "Space toggles, Enter confirms. Defaults reflect the ${MODE} profile.\nThe last line schedules the ticked steps with cron." "$menu_height" "$menu_width" "$((menu_height - 11))" \
      "${items[@]}" 3>&1 1>&2 2>&3) || { info "Cancelled."; exit 0; }
    SELECTED=()
    while read -r id; do [[ -n $id ]] && SELECTED[$id]=1; done <<<"$picked"
  elif ! $ASSUME_YES; then
    local -a toggles=()
    read -r -a toggles -p "  Toggle ids (space separated), Enter to accept: " || exit 1
    for id in "${toggles[@]}"; do
      known_task "$id" || { err "Unknown step: $id"; exit 2; }
      if [[ -n ${SELECTED[$id]:-} ]]; then unset "SELECTED[$id]"; else SELECTED[$id]=1; fi
    done
  fi
  apply_overrides
  ((${#SELECTED[@]})) || { info "Nothing selected."; exit 0; }
}

known_task() {
  local t id
  for t in "${TASKS[@]}"; do id=${t%%|*}; [[ $id == "$1" ]] && return 0; done
  return 1
}

# check_ids "a,b"  — every id must be a step this script knows.
check_ids() {
  local id; local -a ids=()
  IFS=',' read -r -a ids <<<"$1"
  for id in "${ids[@]}"; do
    [[ -z $id ]] && continue
    known_task "$id" || { err "Unknown step: $id"; exit 2; }
  done
}

# --with adds steps and --without drops them, after the profile and the menu.
# A step named with --with was asked for by name, so it runs unattended.
apply_overrides() {
  local id; local -a ids=()
  IFS=',' read -r -a ids <<<"$WITH"
  for id in "${ids[@]}"; do [[ -n $id ]] && { SELECTED[$id]=1; FORCED[$id]=1; }; done
  IFS=',' read -r -a ids <<<"$WITHOUT"
  for id in "${ids[@]}"; do [[ -n $id ]] && { unset "SELECTED[$id]"; unset "FORCED[$id]"; }; done
  return 0
}

forced() { [[ -n ${FORCED[$1]:-} ]]; }

# ------------------------------------------------------------------ cron ---
note() { CRON_MSGS+=("$("$@")"); }

# cron_line  — sets CRON_ARGS and CRON_LINE from MODE, WITH, WITHOUT and the schedule.
cron_line() {
  CRON_ARGS="--${MODE:-safe} --yes"
  [[ -n $WITH ]]    && CRON_ARGS+=" --with $WITH"
  [[ -n $WITHOUT ]] && CRON_ARGS+=" --without $WITHOUT"
  CRON_LINE="$CRON_SCHEDULE root flock -n /run/ubuntu-cleanup.lock $CRON_BIN $CRON_ARGS >$CRON_OUT 2>&1"
}

# A schedule already installed is kept unless another was asked for.
keep_installed_schedule() {
  $SCHEDULE_GIVEN && return 0
  [[ -f $CRON_FILE ]] || return 0
  local old
  old=$(awk -v bin="$CRON_BIN" 'index($0, bin) && $6 == "root" {print $1, $2, $3, $4, $5; exit}' "$CRON_FILE" 2>/dev/null || true)
  [[ -n $old ]] && CRON_SCHEDULE="$old"
  return 0
}

# cron_state  — sets CRON_WHAT to why the job needs installing, or to nothing.
cron_state() {
  local self; self=$(readlink -f "$0" 2>/dev/null || true)
  CRON_WHAT=""
  if [[ ! -f $CRON_BIN || ! -f $CRON_FILE ]]; then
    CRON_WHAT="not installed yet"
  elif ! cmp -s "$self" "$CRON_BIN"; then
    CRON_WHAT="the script has changed since it was installed"
  elif ! grep -qxF -- "$CRON_LINE" "$CRON_FILE"; then
    CRON_WHAT="the steps or schedule differ from what is installed"
  fi
}

# Installs the cron job when it is missing, or when the installed script or its
# line differ from this script and these options. Otherwise it changes nothing.
install_cron() {
  local self
  self=$(readlink -f "$0" 2>/dev/null || true)
  [[ -f $self ]] || { err "Save the script to a file first; it cannot install itself from a pipe."; exit 1; }
  keep_installed_schedule
  [[ $CRON_SCHEDULE =~ ^[-0-9*/,]+([[:space:]]+[-0-9*/,A-Za-z]+){4}$ ]] \
    || { err "Not a five-field cron expression: $CRON_SCHEDULE"; exit 2; }
  cron_line
  cron_state
  if [[ -z $CRON_WHAT ]]; then
    note good "Cron job already installed and up to date:  $CRON_SCHEDULE  ($CRON_ARGS)"
    return 0
  fi
  if $DRY_RUN; then
    note info "(dry-run) cron job: $CRON_WHAT"
    note info "(dry-run) would copy $self to $CRON_BIN and write $CRON_FILE:"
    note printf '      %s' "$CRON_LINE"
    return 0
  fi
  note info "Cron job: $CRON_WHAT"
  [[ $self == "$CRON_BIN" ]] || install -m 0755 -o root -g root "$self" "$CRON_BIN"
  {
    printf '# Installed by ubuntu-cleanup %s on %s. Remove with: sudo %s --uninstall-cron\n' "$VERSION" "$(date -I)" "$CRON_BIN"
    printf 'SHELL=/bin/bash\n'
    printf 'PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin\n'
    printf '%s\n' "$CRON_LINE"
  } >"$CRON_FILE"
  chmod 0644 "$CRON_FILE"
  note good "Installed $CRON_BIN"
  note good "Scheduled in $CRON_FILE:  $CRON_SCHEDULE  ($CRON_ARGS)"
  note info "Each run's output is in $CRON_OUT; the commands it ran are in $LOGFILE."
  has_cmd crontab || note warn "cron does not seem to be installed (apt-get install cron)."
}

# The steps picked in the menus, written as the options a cron run needs:
# what differs from the profile's defaults. Two steps never go to cron: snap
# removal always asks a person, and the user cache needs the person's account.
selection_as_options() {
  local t id _ dsafe daggr def w="" wo=""
  for t in "${TASKS[@]}"; do
    IFS='|' read -r id _ dsafe daggr <<<"$t"
    [[ ${MODE:-safe} == safe ]] && def=$dsafe || def=$daggr
    [[ $id == cron ]] && continue
    if sel "$id"; then
      [[ $id == snap || $id == usercache ]] && continue
      [[ $def == OFF ]] && w+="${w:+,}$id"
    else
      [[ $def == ON ]] && wo+="${wo:+,}$id"
    fi
  done
  # The user cache is on in the aggressive profile and cannot run from cron.
  [[ ${MODE:-safe} == aggressive ]] && sel usercache && wo+="${wo:+,}usercache"
  WITH=$w; WITHOUT=$wo
}

choose_schedule() {
  local pick
  fit_menu
  if [[ $UI == whiptail ]]; then
    pick=$(whiptail --title "Ubuntu Cleanup — schedule" --radiolist \
      "How often should cron run this cleanup?\n\nSpace selects, Enter confirms." 14 74 3 \
      weekly  "Every Sunday at 03:17"          ON \
      daily   "Every day at 03:17"             OFF \
      monthly "The 1st of each month at 03:17" OFF \
      3>&1 1>&2 2>&3) || return 1
  else
    printf '\n  %s1)%s Weekly   Sundays at 03:17\n  %s2)%s Daily    every day at 03:17\n  %s3)%s Monthly  the 1st at 03:17\n' \
      "$BOLD" "$RST" "$BOLD" "$RST" "$BOLD" "$RST"
    local a; read -r -p "  Schedule [1]: " a || a=""; a=${a:-1}
    case "$a" in 2) pick=daily ;; 3) pick=monthly ;; *) pick=weekly ;; esac
  fi
  case "$pick" in
    daily)   CRON_SCHEDULE="17 3 * * *" ;;
    monthly) CRON_SCHEDULE="17 3 1 * *" ;;
    *)       CRON_SCHEDULE="17 3 * * 0" ;;
  esac
  SCHEDULE_GIVEN=true
}

# The "Schedule" line of the steps menu: when it is ticked, the other ticked
# steps are installed as a cron job. A new job asks how often; an update keeps
# the schedule it has.
offer_cron() {
  sel cron || return 0
  unset 'SELECTED[cron]'
  [[ -n $CRON_ACTION ]] && return 0
  [[ -f $(readlink -f "$0" 2>/dev/null || true) ]] || { note warn "Save the script to a file first; it cannot schedule itself from a pipe."; return 0; }
  ((${#SELECTED[@]})) || { note warn "No cleanup steps were ticked, so there is nothing to schedule."; return 0; }
  local keep_with=$WITH keep_without=$WITHOUT
  selection_as_options
  keep_installed_schedule
  cron_line
  cron_state
  if [[ -z $CRON_WHAT ]]; then
    note good "Cron job already installed and up to date:  $CRON_SCHEDULE  ($CRON_ARGS)"
  elif [[ -f $CRON_FILE ]] || $ASSUME_YES || choose_schedule; then
    install_cron
  else
    note info "Cron job not installed."
  fi
  WITH=$keep_with; WITHOUT=$keep_without
  return 0
}

uninstall_cron() {
  if $DRY_RUN; then info "(dry-run) would remove $CRON_FILE and $CRON_BIN"; return 0; fi
  rm -f "$CRON_FILE"
  [[ $(readlink -f "$0" 2>/dev/null) == "$CRON_BIN" ]] || rm -f "$CRON_BIN"
  good "Removed $CRON_FILE"
}

sel() { [[ -n ${SELECTED[$1]:-} ]]; }

confirm_plan() {
  local t id label _ plan=""
  for t in "${TASKS[@]}"; do
    IFS='|' read -r id label _ _ <<<"$t"
    sel "$id" && plan+="  •  $label"$'\n'
  done
  $DRY_RUN && plan+=$'\n(DRY RUN — nothing will be changed)'
  # Show every selected step in scrollback, even when the plan exceeds a dialog.
  local UI=text default=N
  $ASSUME_YES && default=Y
  yesno "Profile: ${MODE^^}

${plan}
Proceed?" "$default" || { info "Cancelled."; exit 0; }
}

# ---------------------------------------------------------------- tasks ---
task_apt() {
  info "Updating package lists (best effort)"
  run apt-get update -y || true
  info "Removing orphaned packages"
  run apt-get autoremove --purge -y
  info "Clearing downloaded package cache"
  run apt-get clean
  run apt-get autoclean
}

task_rc() {
  local -a pkgs=()
  mapfile -t pkgs < <(dpkg-query -W -f='${db:Status-Abbrev} ${Package}\n' 2>/dev/null \
    | awk '$1=="rc" && $2 ~ /^linux-(image|headers|modules)/ {print $2}')
  ((${#pkgs[@]})) || { info "No leftover kernel configs found."; return 0; }
  info "Purging: ${pkgs[*]}"
  run apt-get purge -y "${pkgs[@]}"
}

task_journal() {
  run journalctl --rotate || true
  if [[ $MODE == safe ]]; then
    info "Keeping the last 7 days"; run journalctl --vacuum-time=7d
  else
    info "Wiping archived journals"; run journalctl --vacuum-time=1s
  fi
}

task_translations() {
  if $DRY_RUN; then run echo "write /etc/apt/apt.conf.d/99notranslations"; return 0; fi
  install -d /etc/apt/apt.conf.d
  printf 'Acquire::Languages "none";\n' >/etc/apt/apt.conf.d/99notranslations
  info "Wrote /etc/apt/apt.conf.d/99notranslations"
}

task_recommends() {
  if $DRY_RUN; then run echo "write /etc/apt/apt.conf.d/99norecommends"; return 0; fi
  install -d /etc/apt/apt.conf.d
  printf 'APT::Install-Recommends "false";\nAPT::Install-Suggests "false";\n' >/etc/apt/apt.conf.d/99norecommends
  info "Wrote /etc/apt/apt.conf.d/99norecommends"
}

pin_snapd() {
  if $DRY_RUN; then run echo "write /etc/apt/preferences.d/nosnap.pref"; return 0; fi
  install -d /etc/apt/preferences.d
  printf 'Package: snapd\nPin: release a=*\nPin-Priority: -10\n' >/etc/apt/preferences.d/nosnap.pref
  info "snapd pinned out via /etc/apt/preferences.d/nosnap.pref"
}

task_snap() {
  if ! dpkg-query -W -f='${Status}' snapd 2>/dev/null | grep -q 'install ok installed'; then
    info "snapd is not installed; ensuring the APT pin is in place."
    pin_snapd; return 0
  fi
  local sim
  sim=$(apt-get -s purge snapd 2>/dev/null | grep -E '^(Remv|Purg)' | sed 's/^/  /' || true)
  msgbox "Purging snapd would remove:

${sim:-  (nothing else)}

On desktop releases this can include ubuntu-desktop metapackages and Firefox. All installed snaps will be deleted along with their data."
  yesno "Really remove snapd and every snap?" N || return 99

  if has_cmd snap; then
    local -a snaps=() ; local pass s
    for pass in 1 2 3 4 5; do
      mapfile -t snaps < <(snap list 2>/dev/null | awk 'NR>1 && $1!="snapd"{print $1}')
      ((${#snaps[@]})) || break
      info "Pass $pass: ${snaps[*]}"
      for s in "${snaps[@]}"; do run snap remove --purge "$s" || true; done
    done
    run snap remove --purge snapd || true
  fi
  run systemctl disable --now snapd.socket snapd.service snapd.seeded.service || true
  run apt-get purge -y snapd || true
  local m
  while read -r m; do run umount -l "$m" || true; done \
    < <(findmnt -rn -o TARGET | grep -E '^/snap/|^/var/snap/' || true)
  run rm -rf /snap /var/snap /var/lib/snapd /var/cache/snapd
  local h; for h in /root /home/*; do [[ -d "$h/snap" ]] && run rm -rf "$h/snap"; done
  pin_snapd
}

task_logs() {
  run rm -rf /var/crash/* || true
  run find /var/log -type f \( -name '*.gz' -o -name '*.[0-9]' -o -name '*.old' \) -delete
}

task_usercache() {
  local u="${SUDO_USER:-}" h
  [[ -n $u && $u != root ]] || { warn "No sudo user detected; skipping."; return 99; }
  h=$(getent passwd "$u" | cut -d: -f6)
  [[ -d $h/.cache ]] || { info "No $h/.cache to clear."; return 0; }
  info "$h/.cache is $(du -sh "$h/.cache" 2>/dev/null | cut -f1) (browser caches, thumbnails, pip/npm caches…)"
  warn "This also wipes developer build caches in there: ~/.cache/go-build,"
  warn "~/.cache/*-build, pip wheels etc. Builds and tests will recompile from scratch."
  yesno "Clear $h/.cache for $u? Apps rebuild it, but first launches will be slower." Y || return 99
  run find "$h/.cache" -mindepth 1 -maxdepth 1 -exec rm -rf {} +
}

task_docker() {
  has_cmd docker || { info "Docker not installed."; return 99; }
  forced docker || yesno "docker system prune -af removes unused images, stopped containers and networks. Data volumes are NOT touched. Continue?" N || return 99
  run docker system prune -af
}

# "docker system prune" clears only the default builder's cache. A buildx
# builder made with the docker-container driver keeps its cache in a volume of
# its own container, where it grows until somebody empties it.
task_buildkit() {
  has_cmd docker || { info "Docker not installed."; return 99; }
  forced buildkit || yesno "Empty every Docker build cache? Images, containers and data volumes are NOT touched; the next builds start cold." N || return 99
  info "Default builder"
  run docker builder prune -af || true
  local -a builders=()
  mapfile -t builders < <(docker ps --filter 'name=buildx_buildkit_' --format '{{.Names}}' 2>/dev/null)
  ((${#builders[@]})) || { info "No running buildx builder containers."; return 0; }
  local b
  for b in "${builders[@]}"; do
    info "Builder container $b"
    run docker exec "$b" buildctl prune --all || warn "could not empty $b"
  done
}

# Anonymous volumes only: a named volume is somebody's data and is never removed.
task_volumes() {
  has_cmd docker || { info "Docker not installed."; return 99; }
  forced volumes || yesno "Remove Docker volumes that have no name and no container? Named volumes are NOT touched." N || return 99
  run docker volume prune -f
}

task_gomod() {
  has_cmd go || { info "Go not installed."; return 99; }
  local m="${HOME}/go/pkg/mod"
  [[ -d $m ]] || { info "No module cache at $m."; return 0; }
  info "$(basename "$m") is $(du -sh "$m" 2>/dev/null | cut -f1). Go never trims it automatically."
  yesno "Run 'go clean -modcache'? Modules re-download on the next build." Y || return 99
  run go clean -modcache
}

# Targeted BleachBit cleaners only. NEVER use --all-but-warning / system.cache:
# they wipe ~/.cache wholesale, including ~/.cache/go-build — the Go build
# cache — which makes every next build recompile and refill it from scratch,
# and /root/.bash_history. system.tmp is fine: go-build temp dirs in /tmp
# are meant to be deleted when the disk is cleaned.
task_bleachbit() {
  if ! has_cmd bleachbit; then
    yesno "BleachBit isn't installed. Install it now?" Y || return 99
    run apt-get install -y bleachbit || return 1
  fi
  info "Cleaning targeted cleaners only (apt cache, rotated logs, tmp, trash)."
  info "User caches such as ~/.cache/go-build are NOT touched."
  local -a chosen=() want=(apt.clean apt.autoclean system.rotated_logs system.tmp system.trash)
  local -a available; mapfile -t available < <(bleachbit --list-cleaners 2>/dev/null)
  local c
  for c in "${want[@]}"; do
    if printf '%s\n' "${available[@]}" | grep -qx "$c"; then chosen+=("$c"); fi
  done
  ((${#chosen[@]})) || { info "No usable cleaners found."; return 99; }
  run bleachbit --clean "${chosen[@]}"
}

task_fstrim() { run fstrim -av; }

# --------------------------------------------------------------- summary ---
summary() {
  local after; after=$(used_bytes)
  printf '\n'; hr
  printf '  %sSummary%s   profile: %s%s%s%s\n' "$BOLD" "$RST" "$MAG" "${MODE^^}" "$RST" \
    "$($DRY_RUN && printf '   %s(dry run — nothing changed)%s' "$YLW" "$RST" || true)"
  hr
  local i
  for i in "${!RESULT_NAMES[@]}"; do
    printf '  %s  %-52s %s%12s%s\n' "${RESULT_STATUS[$i]}" "${RESULT_NAMES[$i]}" "$DIM" "$(human "${RESULT_FREED[$i]}")" "$RST"
  done
  hr
  printf '  %sTotal reclaimed on /:%s %s%s%s\n' "$BOLD" "$RST" "$GRN" "$(human $((TOTAL_BEFORE - after)))" "$RST"
  $DRY_RUN || printf '  %sLog:%s %s\n' "$DIM" "$RST" "$LOGFILE"
  printf '\n'
  df -h / | sed 's/^/  /'
  printf '\n  %sLargest top-level directories:%s\n' "$BOLD" "$RST"
  du -xh --max-depth=1 / 2>/dev/null | sort -hr | head -n 12 | sed 's/^/    /'
  # Where the rest went: on a Docker host most of a full disk is under /var/lib.
  printf '\n  %sLargest under /var/lib:%s\n' "$BOLD" "$RST"
  du -xh --max-depth=2 /var/lib 2>/dev/null | sort -hr | head -n 8 | sed 's/^/    /'
  if has_cmd docker; then
    printf '\n  %sDocker (reclaimable is what a prune could free; the rest is in use):%s\n' "$BOLD" "$RST"
    docker system df 2>/dev/null | sed 's/^/    /' || true
    local big
    big=$(docker system df -v 2>/dev/null | awk '/^Local Volumes space usage/{v=1;next} /^Build cache usage/{v=0} v && NF>=3 && $1!="VOLUME"{print $NF, $1, "(containers: "$2")"}' | sort -hr | head -n 6 || true)
    [[ -n $big ]] && { printf '\n  %sLargest Docker volumes:%s\n' "$BOLD" "$RST"; printf '%s\n' "$big" | sed 's/^/    /'; }
  fi
  printf '\n'
}

# ------------------------------------------------------------------ main ---
main() {
  parse_args "$@"
  require_root "$@"
  check_ids "$WITH"; check_ids "$WITHOUT"
  # "--with cron" is the menu's Schedule line asked for by name: the same as --install-cron.
  if [[ ",$WITH," == *,cron,* ]]; then
    WITH=$(printf '%s' ",$WITH," | sed 's/,cron,/,/g; s/^,//; s/,$//')
    CRON_ACTION=${CRON_ACTION:-install}
  fi
  case "$CRON_ACTION" in
    install)   install_cron ;;
    uninstall) uninstall_cron; exit 0 ;;
  esac
  banner
  ensure_ui
  choose_mode
  choose_tasks
  confirm_plan
  offer_cron

  if ! $DRY_RUN; then
    # Keep the log bounded: the tee below appends every deleted file path.
    if [[ -f $LOGFILE ]] && (( $(stat -c%s "$LOGFILE" 2>/dev/null || echo 0) > 10*1024*1024 )); then
      tail -n 2000 "$LOGFILE" > "${LOGFILE}.tmp" && mv "${LOGFILE}.tmp" "$LOGFILE"
    fi
    touch "$LOGFILE"
    printf '\n===== %s  profile=%s =====\n' "$(date)" "$MODE" >>"$LOGFILE"
  fi
  TOTAL_BEFORE=$(used_bytes)
  banner
  printf '  %sProfile:%s %s%s%s   %sSteps:%s %d%s\n' "$BOLD" "$RST" "$MAG" "${MODE^^}" "$RST" \
    "$BOLD" "$RST" "${#SELECTED[@]}" "$($DRY_RUN && printf '   %s[dry run]%s' "$YLW" "$RST" || true)"
  # Said here, after the banner has cleared the screen.
  if ((${#CRON_MSGS[@]})); then printf '\n'; printf '%s\n' "${CRON_MSGS[@]}"; fi

  sel apt          && step "APT cleanup"                  task_apt
  sel rc           && step "Leftover kernel configs"      task_rc
  sel snap         && step "Remove snapd"                 task_snap
  sel translations && step "APT: no translations"         task_translations
  sel recommends   && step "APT: no recommends"           task_recommends
  sel journal      && step "Journald vacuum"              task_journal
  sel logs         && step "Crash reports & rotated logs" task_logs
  sel usercache    && step "User cache"                   task_usercache
  sel docker       && step "Docker prune"                 task_docker
  sel buildkit     && step "Docker build caches"          task_buildkit
  sel volumes      && step "Docker unused volumes"        task_volumes
  sel gomod        && step "Go module cache"              task_gomod
  sel bleachbit    && step "BleachBit"                    task_bleachbit
  sel fstrim       && step "fstrim"                       task_fstrim

  summary
}

main "$@"
