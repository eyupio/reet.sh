// The terminal's inline suggestions: what the person has typed here, commands they saved or ran before, and the
// controller reference. Pure, so it is tested without a browser. Nothing here sends anything.

// Common commands, offered with an empty history. The most used of each tool come first: only eight show.
// shortcut: whole lines that start with what is typed, no options or paths, so `cd d` offers nothing; upgrade to the
// shell's own completion if that is wanted.
export const REFERENCE_COMMANDS = [
  'reet terminal status', 'reet terminal start', 'reet terminal stop', 'reet terminal restart',
  'git status', 'git add .', 'git add -p', 'git commit --amend', 'git push', 'git push -u origin ', 'git pull', 'git pull --rebase',
  'git fetch --all --prune', 'git checkout ', 'git checkout -b ', 'git switch ', 'git switch -c ', 'git branch', 'git branch -d ', 'git merge ',
  'git rebase ', 'git log --oneline', 'git log --oneline --graph --all', 'git diff', 'git diff --staged', 'git stash', 'git stash pop', 'git reset --hard',
  'git clone ', 'git remote -v', 'git tag',
  'docker ps', 'docker ps -a', 'docker images', 'docker logs -f ', 'docker exec -it ', 'docker run -it --rm ', 'docker run -d ', 'docker stop ', 'docker start ',
  'docker restart ', 'docker rm ', 'docker rmi ', 'docker build -t ', 'docker pull ', 'docker stats', 'docker system prune', 'docker volume ls', 'docker network ls',
  'docker compose up -d', 'docker compose down', 'docker compose logs -f', 'docker compose ps', 'docker compose pull', 'docker compose restart', 'docker compose build',
  'docker compose exec ', 'docker inspect ',
  'systemctl status ', 'systemctl restart ', 'systemctl start ', 'systemctl stop ', 'systemctl enable ', 'systemctl disable ', 'systemctl daemon-reload',
  'systemctl list-units --failed', 'journalctl -u ', 'journalctl -f', 'journalctl -xe', 'journalctl -b',
  'apt update', 'apt upgrade', 'apt install ', 'apt remove ', 'apt autoremove', 'apt search ', 'apt-get update', 'apt-get install ',
  'npm install', 'npm run ', 'npm run build', 'npm run dev', 'npm test', 'npm ci', 'npx ', 'yarn install', 'pnpm install',
  'go build ./...', 'go test ./...', 'go run .', 'go mod tidy', 'go vet ./...',
  'python3 -m venv .venv', 'python3 -m pip install ', 'pip install ', 'pip install -r requirements.txt', 'python3 ', 'cargo build', 'cargo run', 'cargo test', 'make ', 'make install',
  'ls -la', 'ls -lah', 'ls -lt', 'cd ..', 'cd ~', 'cd -', 'pwd', 'mkdir -p ', 'rm -rf ', 'cp -r ', 'mv ', 'cat ', 'less ', 'tail -f ', 'tail -n 100 ', 'head -n 20 ', 'touch ',
  'grep -rn ', 'grep -ri ', 'find . -name ', 'chmod +x ', 'chmod 644 ', 'chown -R ', 'ln -s ', 'tar -xzf ', 'tar -czf ', 'unzip ', 'zip -r ', 'du -sh *', 'du -sh .', 'df -h', 'free -h',
  'ps aux', 'ps aux | grep ', 'top', 'htop', 'kill ', 'kill -9 ', 'pkill ', 'lsof -i :', 'ss -tulpn', 'netstat -tulpn', 'ip a', 'ping -c 4 ', 'ping ', 'curl -I ', 'curl -fsSL ', 'curl ', 'wget ',
  'ssh ', 'ssh-keygen -t ed25519', 'scp ', 'rsync -avz ', 'tmux ', 'tmux new -s ', 'tmux attach -t ', 'tmux ls', 'screen -ls', 'sudo ', 'sudo -i', 'sudo systemctl ',
  'uname -a', 'uptime', 'whoami', 'history', 'clear', 'exit', 'env', 'export ', 'which ', 'man ', 'nano ', 'vim ', 'vi ', 'crontab -e', 'crontab -l', 'tree', 'jq ', 'kubectl get pods', 'kubectl get ', 'kubectl logs -f ', 'kubectl describe ',
]

export type CommandSuggestion = { command: string; source: 'pane' | 'saved' | 'history' | 'reference' }
export type SuggestionSources = { pane: string[]; saved: string[]; history: string[]; reference?: string[] }

/** One line with control characters never completes: the shell would run more than the line shows. */
const usable = (command: string) => command.trim().length > 0 && !/[\r\n\t\x00-\x1f\x7f]/.test(command)

/** Up to `max` commands that begin with what is typed, in a fixed source order: this pane, saved, history, reference.
 *  The typed line itself and repeats are left out. */
export function suggestCommands(typed: string, sources: SuggestionSources, max = 8): CommandSuggestion[] {
  const line = typed.trimStart(), out: CommandSuggestion[] = [], seen = new Set<string>()
  if (!line) return out
  const lists: [CommandSuggestion['source'], string[]][] = [['pane', sources.pane], ['saved', sources.saved], ['history', sources.history], ['reference', sources.reference ?? []]]
  for (const [source, list] of lists) {
    for (const raw of list) {
      const command = raw.trim()
      if (!usable(command) || command === line || seen.has(command) || !command.startsWith(line)) continue
      seen.add(command); out.push({ command, source })
      if (out.length >= max) return out
    }
  }
  return out
}

/** What the line becomes after one chunk of terminal input, and the line submitted by Enter, if any.
 *  Tab stops tracking because completion rewrites the line behind us; other escape sequences leave it alone.
 *  shortcut: line editing beyond Backspace and Ctrl+U (Ctrl+W, Ctrl+K, shell history) is not followed, so the
 *  suggestions can be a keystroke behind until the next Enter. */
export function lineAfterInput(prevLine: string, value: string): { line: string; submitted: string | null } {
  if (value.startsWith('\x1b')) return { line: prevLine, submitted: null }
  let line = prevLine, submitted: string | null = null
  for (const ch of value) {
    if (ch === '\r' || ch === '\n') { if (line.trim()) submitted = line; line = '' }
    else if (ch === '\x7f' || ch === '\b') line = Array.from(line).slice(0, -1).join('')
    else if (ch === '\x15' || ch === '\x03') line = ''
    else if (ch === '\t') line = ''
    else if (ch >= ' ') line += ch
  }
  return { line, submitted }
}

type EchoBuffer = {
  type: string
  baseY: number
  cursorX: number
  cursorY: number
  getLine: (row: number) => { translateToString: (trim?: boolean) => string } | undefined
}
type EchoTerminal = { buffer: { active: EchoBuffer } }

/** Whether the shell has echoed the typed line to the screen, with the cursor still at its end. A password prompt,
 *  a program that hides input, or a cursor moved back into the line does not match and gets no suggestions.
 *  shortcut: a text editor in insert mode that echoes the same line at the cursor also matches; upgrade if it shows. */
export function echoMatches(term: EchoTerminal | null | undefined, line: string): boolean {
  if (!term || !line.trim()) return false
  const buffer = term.buffer.active
  // Not limited to the ordinary screen: tmux, which holds every real session, puts the whole client on the alternate one.
  // A full-screen program inside it still has to echo the typed line at the cursor to match.
  // getLine takes an absolute buffer row, so add the scrollback above the viewport to the on-screen cursor row.
  const cursorRow = buffer.baseY + buffer.cursorY
  // The row is read up to the cursor, not trimmed: a space typed after `cd` is part of the line, and only blank cells
  // may follow the cursor.
  const row = buffer.getLine(cursorRow)?.translateToString(false) ?? ''
  if (row.slice(buffer.cursorX).trim()) return false
  let text = row.slice(0, buffer.cursorX)
  for (let above = cursorRow - 1; above >= 0 && text.length <= line.length + 2; above--) text = (buffer.getLine(above)?.translateToString(true) ?? '') + text
  return text.endsWith(line)
}
