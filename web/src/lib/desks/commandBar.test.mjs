import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import ts from 'typescript'

const transpile = name => ts.transpileModule(readFileSync(new URL(name, import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText
const terminalApi = `data:text/javascript;base64,${Buffer.from(transpile('../terminal/api.ts')).toString('base64')}`
const source = transpile('./commandBar.ts').replace("'../terminal/api'", `'${terminalApi}'`)
const c = await import(`data:text/javascript;base64,${Buffer.from(source).toString('base64')}`)

const folders = [{ name: 'cmd' }, { name: '.git', hidden: true }, { name: 'my docs' }, { name: 'web' }, { name: 'Worktrees' }]
const from = { folders, parent: true, recent: ['git status', 'go test ./...', 'git status'], saved: ['df -h', 'echo a\necho b'] }
const texts = list => list.map(item => item.text)

test('an empty bar offers the next actions: folders to cd into, then recent and saved commands', () => {
  assert.deepEqual(texts(c.suggest('', from)), ['cd cmd/', "cd 'my docs'/", 'cd web/', 'cd Worktrees/', 'cd ..', 'git status', 'go test ./...', 'df -h'])
  assert.equal(c.suggest('', from)[1].label, 'cd my docs/')
  assert.deepEqual(texts(c.suggest('', { ...from, parent: false, folders: [] })), ['git status', 'go test ./...', 'df -h'])
})

test('a command word completes from the commands run or saved', () => {
  assert.deepEqual(texts(c.suggest('g', from)), ['git status', 'go test ./...'])
  assert.deepEqual(texts(c.suggest('git status', from)), [], 'what is already typed is not suggested')
})

test('the last word completes to a folder, whatever the letter case, and keeps what was typed before it', () => {
  assert.deepEqual(texts(c.suggest('cd w', from)), ['cd web/', 'cd Worktrees/'])
  assert.deepEqual(texts(c.suggest('ls -la src/w', from)), ['ls -la src/web/', 'ls -la src/Worktrees/'])
  assert.deepEqual(texts(c.suggest('cd ', from)), ['cd cmd/', "cd 'my docs'/", 'cd web/', 'cd Worktrees/'])
  assert.deepEqual(texts(c.suggest('cd .', from)), ['cd .git/'], 'a hidden folder only once a dot is typed')
})

test('a command with a hidden character is never suggested', () => {
  assert.ok(!texts(c.suggest('e', from)).some(text => text.includes('\n')))
  assert.deepEqual(texts(c.suggest('', { folders: [{ name: 'a\u202eb' }], recent: [], saved: [] })), [])
})

test('the row is capped', () => {
  const many = Array.from({ length: 40 }, (_, i) => ({ name: `d${i}` }))
  const list = c.suggest('', { ...from, folders: many })
  assert.deepEqual(list.map(item => item.kind), [...Array(7).fill('folder'), 'recent', 'recent', 'saved'], 'six folders and cd ..')
  assert.equal(c.suggest('cd d', { ...from, folders: many }).length, 12)
  assert.ok(texts(list).includes('git status'), 'commands keep a place beside many folders')
})

test('the path being typed', () => {
  assert.equal(c.pathToken(''), null)
  assert.equal(c.pathToken('cd'), null)
  assert.deepEqual(c.pathToken('cd '), { head: 'cd ', dir: '', prefix: '' })
  assert.deepEqual(c.pathToken('cd web/sr'), { head: 'cd ', dir: 'web/', prefix: 'sr' })
  assert.deepEqual(c.pathToken("cd 'my d"), { head: 'cd ', dir: '', prefix: 'my d' })
  assert.equal(c.pathToken('echo $HO'), null)
})

test('quotes and escapes are unwrapped, and quoted content is literal', () => {
  assert.deepEqual(c.pathToken("cd 'my docs'/w"), { head: 'cd ', dir: 'my docs/', prefix: 'w' })
  assert.deepEqual(c.pathToken('cd my\\ docs/w'), { head: 'cd ', dir: 'my docs/', prefix: 'w' })
  assert.deepEqual(c.pathToken('echo "hi" && cd w'), { head: 'echo "hi" && cd ', dir: '', prefix: 'w' })
  assert.deepEqual(c.pathToken('echo "$HOME" && cd w'), { head: 'echo "$HOME" && cd ', dir: '', prefix: 'w' }, 'an earlier expanded argument does not disable the last word')
  assert.deepEqual(c.pathToken('cd "my d'), { head: 'cd ', dir: '', prefix: 'my d' })
  assert.deepEqual(c.pathToken("echo '$HOME'"), { head: 'echo ', dir: '', prefix: '$HOME' }, 'single quotes are literal')
  assert.equal(c.pathToken('echo "$HOME"'), null, 'double quotes still expand $')
  assert.equal(c.pathToken('cd "$HO'), null)
  assert.equal(c.pathToken('cd "a`b'), null)
  assert.deepEqual(c.pathToken('cd "a\\ b'), { head: 'cd ', dir: '', prefix: 'a\\ b' }, 'a backslash before an ordinary character is kept')
  assert.equal(c.pathToken('cd "a\\"b'), null, 'an escaped double quote is not modelled')
  assert.equal(c.pathToken('cd "a\\$b'), null)
  assert.equal(c.pathToken('cd "a\\'), null, 'a dangling double-quoted backslash is not completed')
  assert.equal(c.pathToken('cd foo\\'), null, 'a dangling backslash is not completed')
  assert.equal(c.pathToken('cd $HO'), null)
  assert.equal(c.pathToken('cd *.t'), null)
})

test('the folder a typed path names', () => {
  assert.equal(c.resolveDir('/home/me/code', '/home/me', ''), '/home/me/code')
  assert.equal(c.resolveDir('/home/me/code', '/home/me', 'web/src/'), '/home/me/code/web/src')
  assert.equal(c.resolveDir('/home/me/code', '/home/me', '../'), '/home/me')
  assert.equal(c.resolveDir('/home/me/code', '/home/me', './a/../b/'), '/home/me/code/b')
  assert.equal(c.resolveDir('/home/me/code', '/home/me', '/etc/'), '/etc')
  assert.equal(c.resolveDir('/home/me/code', '/home/me', '~/x/'), '/home/me/x')
  assert.equal(c.resolveDir('/', '/root', '../../'), '/')
  assert.equal(c.resolveDir('~/code', '', 'web/'), '~/code/web')
})

test('a name as one shell word', () => {
  assert.equal(c.shellWord('web'), 'web')
  assert.equal(c.shellWord('my docs'), "'my docs'")
  assert.equal(c.shellWord("it's"), "'it'\\''s'")
})

test('a path as one shell word leaves ~ . .. and the slashes bare', () => {
  assert.equal(c.shellPath('my docs/work'), "'my docs'/work")
  assert.equal(c.shellPath('~/x y/'), "~/'x y'/")
  assert.equal(c.shellPath('~user/x'), '~user/x', 'a typed ~user stays bare for the shell to expand')
  assert.equal(c.shellPath('./a/../b'), './a/../b')
  assert.equal(c.shellPath("it's"), "'it'\\''s'")
})

test('a folder the shell would tilde-expand is completed as a literal name', () => {
  const named = { folders: [{ name: '~' }, { name: '~user' }, { name: 'web' }], parent: false, recent: [], saved: [] }
  assert.deepEqual(texts(c.suggest('', named)), ["cd '~'/", "cd '~user'/", 'cd web/'])
  assert.deepEqual(texts(c.suggest('cd ', named)), ["cd '~'/", "cd '~user'/", 'cd web/'])
  assert.deepEqual(texts(c.suggest('ls src/', named)), ["ls src/'~'/", "ls src/'~user'/", 'ls src/web/'])
})

test('a typed ~ stays bare but a completed folder name under it is literal', () => {
  const named = { folders: [{ name: '~' }, { name: 'web' }], parent: false, recent: [], saved: [] }
  assert.deepEqual(texts(c.suggest('cd ~/', named)), ["cd ~/'~'/", 'cd ~/web/'])
  assert.deepEqual(texts(c.suggest('cd ~user/', named)), ["cd ~user/'~'/", 'cd ~user/web/'])
})

test('a quoted leading tilde stays a literal folder when drilled into', () => {
  const named = { folders: [{ name: '~' }, { name: 'web' }], parent: false, recent: [], saved: [] }
  assert.deepEqual(c.pathToken("cd '~'/"), { head: 'cd ', dir: './~/', prefix: '' })
  assert.equal(c.resolveDir('/home/me/code', '/home/me', './~/'), '/home/me/code/~', 'not the home folder')
  assert.deepEqual(texts(c.suggest("cd '~'/", named)), ["cd ./'~'/'~'/", "cd ./'~'/web/"])
})

test('a quoted or escaped folder completes and drills in as one valid shell word', () => {
  assert.deepEqual(texts(c.suggest("cd 'my d", from)), ["cd 'my docs'/"])
  assert.deepEqual(texts(c.suggest('cd my\\ d', from)), ["cd 'my docs'/"])
  assert.deepEqual(texts(c.suggest('echo "hi" && cd w', from)), ['echo "hi" && cd web/', 'echo "hi" && cd Worktrees/'])
  assert.deepEqual(texts(c.suggest("cd 'my docs'/w", from)), ["cd 'my docs'/web/", "cd 'my docs'/Worktrees/"])
})

test('exact-case folders lead and generic arguments leave space for real commands', () => {
  assert.deepEqual(texts(c.suggest('cd W', from)), ['cd Worktrees/', 'cd web/'])
  const many = Array.from({ length: 20 }, (_, i) => ({ name: `s${i}` }))
  const result = c.suggest('git s', { ...from, folders: many })
  assert.equal(result[0].text, 'git status')
  assert.equal(result.filter(item => item.kind === 'folder').length, 11)
})

test('the typed line can be handed to Gaffer, and an empty bar offers nothing to hand over', () => {
  assert.equal(c.askGaffer(''), null)
  assert.equal(c.askGaffer('   '), null)
  assert.equal(c.askGaffer('clear\u0007space'), null, 'a hidden character is never handed over')
  assert.deepEqual(c.askGaffer('  clear some space in /var  '), { text: 'clear some space in /var', label: 'Ask Gaffer to do this', kind: 'gaffer' })
  assert.equal(c.askGaffer('df -h').kind, 'gaffer', 'a command-looking line can be handed over too')
})

test('commands from a Gaffer answer are one-line shell blocks, inline command code and proposed terminal actions', () => {
  const turn = {
    answer: [
      'Try this:',
      '```bash',
      '$ du -sh /var/log/* | sort -h',
      '# show the biggest first',
      'sudo journalctl --vacuum-time=7d',
      '```',
      'Then check `df -h` and the folder `logs/` or `du -sh` with a run.',
      '```json',
      '{"not": "a shell command"}',
      '```',
    ].join('\n'),
    tools: [{ state: 'pending', terminalAction: { kind: 'command', command: 'du -sh /var/log/* | sort -h' } }, { state: 'pending', terminalAction: { kind: 'command', command: 'ls -la' } }, { state: 'ran', terminalAction: { kind: 'command', command: 'rm -rf /tmp/already-ran' } }],
  }
  assert.deepEqual(c.gafferCommands(turn), ['du -sh /var/log/* | sort -h', 'ls -la', 'sudo journalctl --vacuum-time=7d', 'df -h', 'du -sh'])
})

test('a command with a control character is never offered to paste', () => {
  assert.deepEqual(c.gafferCommands({ answer: '```sh\necho ok\rrm -rf /\n```', tools: [{ state: 'pending', terminalAction: { kind: 'command', command: 'echo ok\nrm -rf /' } }] }), [])
})

test('an answer with no shell commands offers none', () => {
  assert.deepEqual(c.gafferCommands({ answer: 'Which logs, on which machine? ```text\ntruncate or delete?\n```' }), [])
})

test('multi-line shell control flow and continuations are never split into clickable commands', () => {
  const lines = ['if test -f backup.sql; then', 'rm production.sql', 'fi']
  assert.deepEqual(c.gafferCommands({ answer: '```sh\n' + lines.join('\n') + '\n```' }), [])
  assert.deepEqual(c.gafferCommands({ answer: '```sh\n' + ['cp a b &&\\', '  echo done'].join('\n') + '\n```' }), [])
  assert.deepEqual(c.gafferCommands({ answer: '```sh\ncat <<EOF > out\nsecret\nEOF\n```' }), [])
  assert.deepEqual(c.gafferCommands({ answer: '```sh\necho "unfinished\n```' }), [])
})
