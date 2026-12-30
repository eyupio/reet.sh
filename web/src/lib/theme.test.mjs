import { readFileSync, readdirSync, existsSync, statSync } from 'node:fs'
import { execFileSync } from 'node:child_process'
import { fileURLToPath } from 'node:url'
import { join } from 'node:path'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'

const compile = name => ts.transpileModule(readFileSync(new URL(name, import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText
const { TOKENS, contrast } = await import(`data:text/javascript;base64,${Buffer.from(compile('./theme.ts')).toString('base64')}`)

const web = fileURLToPath(new URL('../../', import.meta.url))
const css = readFileSync(join(web, 'src/app.css'), 'utf8')
const PALETTES = ['dark', 'light']
const NAMES = ['--bg', '--card', '--card-raised', '--line-soft', '--line', '--line-strong', '--ink', '--muted', '--accent', '--accent-text', '--accent-ink', '--good', '--warn', '--info', '--repo', '--bad', '--status-working', '--status-waiting', '--status-starting', '--status-finished', '--status-failed', '--status-ended', '--status-quiet', '--bg-sunk', '--faint', '--ink-soft', '--repo-line', '--line-deep', '--line-mid', '--dock-bg']

test('contrast follows WCAG relative luminance', () => {
  assert.equal(Math.round(contrast('#000000', '#ffffff') * 100) / 100, 21)
  assert.equal(contrast('#fff', '#fff'), 1)
  assert.equal(Math.round(contrast('#b84216', '#ffffff') * 100) / 100, Math.round(contrast('#ffffff', '#b84216') * 100) / 100)
  assert.throws(() => contrast('red', '#fff'))
})

test('both palettes define every token, with the designed dark values', () => {
  for (const p of PALETTES) for (const name of NAMES) assert.match(TOKENS[p][name] ?? '', /^#[0-9a-f]{6}$/, `${p} ${name}`)
  const dark = { '--bg': '#1d201c', '--card': '#262a24', '--card-raised': '#2a2e26', '--line-soft': '#333a2f', '--line': '#3b4237', '--line-strong': '#535f4b', '--ink': '#efeee5', '--muted': '#adb5a6', '--accent': '#b84216', '--accent-text': '#ed976e', '--accent-ink': '#ffffff', '--good': '#7fc79a', '--warn': '#e9b44c', '--info': '#7fb3d9', '--repo': '#5fc2a8', '--bad': '#f87171', '--status-working': '#22c55e', '--status-waiting': '#fbbf24', '--status-starting': '#f59e0b', '--status-finished': '#38bdf8', '--status-failed': '#f26969', '--status-ended': '#adb5a6', '--status-quiet': '#adb5a6', '--bg-sunk': '#191c18', '--faint': '#9aa492', '--ink-soft': '#d4d9cc', '--repo-line': '#2a5f52', '--line-deep': '#849175', '--line-mid': '#424c3b', '--dock-bg': '#191c18' }
  for (const [k, v] of Object.entries(dark)) assert.equal(TOKENS.dark[k], v, k)
  const light = { '--bg': '#f6f5f0', '--card': '#fffefb', '--ink': '#292b25', '--muted': '#60675a', '--accent': '#b84216', '--accent-text': '#b84216', '--accent-ink': '#ffffff' }
  for (const [k, v] of Object.entries(light)) assert.equal(TOKENS.light[k], v, k)
})

test('avatar text stays legible on the designed account disc', () => {
  for (const p of PALETTES) {
    assert.ok(TOKENS[p]['--accent-wash'], `${p}: account disc surface exists`)
    assert.ok(contrast(TOKENS[p]['--accent-text'], TOKENS[p]['--accent-wash']) >= 4.5, `${p}: avatar initials meet AA`)
  }
})

test('every text pair passes AA', () => {
  for (const p of PALETTES) {
    const t = TOKENS[p]
    for (const fg of ['--ink', '--ink-soft', '--muted', '--faint', '--accent-text', '--good', '--warn', '--info', '--repo', '--bad', '--status-working', '--status-waiting', '--status-starting', '--status-finished', '--status-failed', '--status-ended', '--status-quiet'])
      for (const bg of ['--bg', '--card', '--card-raised'])
        assert.ok(contrast(t[fg], t[bg]) >= 4.5, `${p}: ${fg} ${t[fg]} on ${bg} ${t[bg]} is ${contrast(t[fg], t[bg]).toFixed(2)}`)
    assert.ok(contrast(t['--accent-ink'], t['--accent']) >= 4.5, `${p}: --accent-ink on --accent`)
    // The sunk surface (the phone sheet's pinned footer) carries plain text and the repository word.
    for (const fg of ['--ink', '--ink-soft', '--muted', '--faint', '--repo']) assert.ok(contrast(t[fg], t['--bg-sunk']) >= 4.5, `${p}: ${fg} ${t[fg]} on --bg-sunk ${t['--bg-sunk']} is ${contrast(t[fg], t['--bg-sunk']).toFixed(2)}`)
    // Selected and hover states put text on --tint; the pressed Liked filter puts --bg on --heart (App.svelte).
    for (const fg of ['--ink', '--accent-text']) assert.ok(contrast(t[fg], t['--tint']) >= 4.5, `${p}: ${fg} ${t[fg]} on --tint ${t['--tint']} is ${contrast(t[fg], t['--tint']).toFixed(2)}`)
    // The phone tab bar draws its current label in --accent-text on --dock-bg (BottomTabs.svelte).
    for (const fg of ['--ink', '--muted', '--accent-text']) assert.ok(contrast(t[fg], t['--dock-bg']) >= 4.5, `${p}: ${fg} ${t[fg]} on --dock-bg ${t['--dock-bg']} is ${contrast(t[fg], t['--dock-bg']).toFixed(2)}`)
    assert.ok(contrast(t['--bg'], t['--heart']) >= 4.5, `${p}: --bg on --heart is ${contrast(t['--bg'], t['--heart']).toFixed(2)}`)
  }
})

// Checkbox boundaries meet WCAG non-text contrast on both workspace palettes.
test('checkbox edges meet 3:1 in both palettes', () => {
  for (const p of PALETTES) for (const bg of ['--bg', '--card', '--card-raised', '--bg-sunk'])
    assert.ok(contrast(TOKENS[p]['--line-deep'], TOKENS[p][bg]) >= 3, p + ' checkbox boundary on ' + bg)
})

// The focus ring is the accent text tone (--focus in app.css): a focus indicator needs 3:1 against what it sits on.
test('the focus ring meets 3:1 on every surface in both palettes', () => {
  assert.match(css, /--focus:\s*var\(--accent-text\)/, '--focus is the accent text tone')
  assert.match(css, /:focus-visible\s*\{\s*outline:\s*2px solid var\(--focus\)/, 'the global ring uses --focus, not the plain accent')
  for (const p of Object.keys(TOKENS)) for (const bg of ['--bg', '--card', '--card-raised', '--bg-sunk', '--dock-bg'])
    assert.ok(contrast(TOKENS[p]['--accent-text'], TOKENS[p][bg]) >= 3, `${p}: focus ring on ${bg} is ${contrast(TOKENS[p]['--accent-text'], TOKENS[p][bg]).toFixed(2)}`)
})

// Every rule of the stylesheets and components, with its selector: what the checks below ask of all of them.
const rules = () => readdirSync(join(web, 'src'), { recursive: true }).filter(name => /\.(svelte|css)$/.test(name)).flatMap(name => {
  const source = readFileSync(join(web, 'src', name), 'utf8'), at = name.endsWith('.css') ? 0 : source.lastIndexOf('<style')
  return at < 0 ? [] : [...source.slice(at).replace(/\/\*[\s\S]*?\*\//g, '').matchAll(/([^{}]*)\{([^{}]*)\}/g)].map(([, selector, body]) => ({ name, selector: selector.trim(), body }))
})

// The plain accent is 2.7:1 on a dark card, so a ring drawn in it cannot be seen there.
test('no component draws its focus ring in the plain accent', () => {
  const wrong = rules().filter(r => r.selector.includes('focus') && /outline[^;]*var\(--accent\)/.test(r.body))
  assert.deepEqual(wrong.map(r => `${r.name}: ${r.selector}`), [])
})

// --ink is the light colour in the dark palette, so a backdrop mixed from it brightens the page behind a dialog.
test('every dialog backdrop dims with the scrim', () => {
  const wrong = rules().filter(r => /::backdrop$/.test(r.selector) && /var\(--ink\)|rgb\(|#/.test(r.body))
  assert.deepEqual(wrong.map(r => r.name), [])
})

// A colour taken from a name nobody sets is silently dropped by the browser.
test('every custom property a style reads is set somewhere', () => {
  const sources = readdirSync(join(web, 'src'), { recursive: true }).filter(name => /\.(svelte|css|ts)$/.test(name)).map(name => [name, readFileSync(join(web, 'src', name), 'utf8')])
  const set = new Set(sources.flatMap(([, text]) => [...text.matchAll(/(--[\w-]+)['"]?\s*[:=,]/g)].map(m => m[1])))
  const missing = sources.flatMap(([name, text]) => [...text.matchAll(/var\((--[\w-]+)\)/g)].filter(m => !set.has(m[1])).map(m => `${name}: ${m[1]}`))
  assert.deepEqual(missing, [])
})

test('the pressed Liked filter uses token contrast, not a literal white', () => {
  const page = readFileSync(join(web, 'src/lib/skills/SkillsPage.svelte'), 'utf8')
  assert.match(page, /\.liked\[aria-pressed='true'\] \{ background: var\(--tint\); color: var\(--ink\); border-color: var\(--heart\); \}/)
})

// Every block in app.css that sets the palette must set it exactly as TOKENS says, so the stylesheet and the checked values cannot drift.
const blocks = (source, selector) => {
  const out = []
  const re = /([^{}]+)\{([^{}]*)\}/g
  for (const m of source.replace(/\/\*[\s\S]*?\*\//g, '').matchAll(re)) if (m[1].trim() === selector) out.push(Object.fromEntries([...m[2].matchAll(/(--[\w-]+)\s*:\s*([^;]+);?/g)].map(d => [d[1], d[2].trim()])))
  return out
}

const COLOUR = /^(#[0-9a-f]{3,8}|(rgba?|hsla?|oklch|oklab|lab|lch|color|color-mix)\(.*\)|white|black|transparent|currentcolor)$/i

test('app.css matches TOKENS', () => {
  const want = { ":root": 'dark', ":root[data-theme='dark']": 'dark', ":root:not([data-theme='dark'])": 'light', ":root[data-theme='light']": 'light' }
  for (const [selector, palette] of Object.entries(want)) {
    const found = blocks(css, selector)
    assert.ok(found.length > 0, `app.css has a ${selector} block`)
    const merged = Object.assign({}, ...found)
    for (const [name, value] of Object.entries(TOKENS[palette])) assert.equal(merged[name], value, `${selector} ${name}`)
    // And the other way: a colour set in a palette block that TOKENS does not list is a stray token the checks never see.
    // :root also carries the fonts, sizes and easing, so only colour values count there; the other blocks set the palette alone.
    for (const [name, value] of Object.entries(merged)) {
      if (selector === ':root' && !COLOUR.test(value)) continue
      assert.ok(name in TOKENS[palette], `${selector} sets ${name}: ${value}, which TOKENS.${palette} does not list`)
    }
  }
  assert.match(css, /@media \(prefers-color-scheme: light\)\s*\{\s*:root:not\(\[data-theme='dark'\]\)/, 'a light system preference picks the light palette unless the account chose dark')
  assert.match(css, /(^|\n)a \{ color: var\(--accent-text\);/, 'links use the accent text colour')
})

test('fonts are self-hosted WOFF2 with swap, under their licence', () => {
  assert.match(css, /--serif: 'Fraunces', /)
  assert.match(css, /--sans: 'IBM Plex Sans', /)
  assert.match(css, /--mono: 'IBM Plex Mono', /)
  const every = [...css.matchAll(/@font-face\s*\{([^}]*)\}/g)].map(m => m[1])
  // The terminal's border characters come from the computer's own font: nothing to serve (terminal/appearance.ts).
  const faces = every.filter(f => !f.includes("font-family: 'reet box "))
  for (const face of every) if (!faces.includes(face)) assert.doesNotMatch(face, /url\(/)
  const want = [['Fraunces', 600], ['IBM Plex Sans', 400], ['IBM Plex Sans', 500], ['IBM Plex Sans', 600], ['IBM Plex Mono', 400]]
  assert.equal(faces.length, want.length)
  let total = 0
  for (const [family, weight] of want) {
    const face = faces.find(f => f.includes(`font-family: '${family}'`) && f.includes(`font-weight: ${weight};`))
    assert.ok(face, `${family} ${weight}`)
    assert.match(face, /font-display: swap;/)
    const url = face.match(/src: url\('(\/fonts\/[\w-]+\.woff2)'\) format\('woff2'\)/)?.[1]
    assert.ok(url, `${family} ${weight} is served from /fonts as WOFF2`)
    const file = join(web, 'public', url)
    assert.ok(existsSync(file), file)
    total += statSync(file).size
    assert.equal(readFileSync(file).subarray(0, 4).toString('latin1'), 'wOF2')
  }
  assert.ok(total < 160_000, `fonts total ${total} bytes`)
  const ofl = readFileSync(join(web, 'public/fonts/OFL.txt'), 'utf8')
  for (const who of ['The Fraunces Project Authors', 'IBM Corp.', 'SIL OPEN FONT LICENSE Version 1.1']) assert.ok(ofl.includes(who), who)
})

test('the logo draws the real logo.svg with the ink and accent tokens', () => {
  const logo = readFileSync(join(web, 'src/lib/Logo.svelte'), 'utf8')
  assert.match(logo, /from '\.\/logo\.svg\?raw'/)
  const svg = readFileSync(join(web, 'src/lib/logo.svg'), 'utf8')
  assert.match(svg, /var\(--ink[,)]/)
  assert.match(svg, /var\(--accent[,)]/)
})

test('the boot logo paints the same accent as the app logo', () => {
  const html = readFileSync(join(web, 'index.html'), 'utf8')
  const accents = [...css.matchAll(/--accent:\s*(#[0-9a-fA-F]{6})/g)].map(match => match[1].toLowerCase())
  assert.ok(accents.length >= 2, 'app.css declares --accent for each palette')
  assert.equal(new Set(accents).size, 1, `the app logo's accent is the same in every palette, got ${accents.join(', ')}`)
  const boot = html.slice(html.indexOf('<div id="boot"'), html.indexOf('<div id="boot-slow"'))
  const token = html.match(/--boot-logo-accent:\s*(#[0-9a-fA-F]{6})/)
  assert.ok(token, 'the boot shell declares its logo accent')
  assert.equal(token[1].toLowerCase(), accents[0], 'the boot logo accent matches the app logo accent')
  const brand = boot.slice(boot.indexOf('<span class="boot-brand">'))
  const svg = brand.slice(0, brand.indexOf('</span>'))
  assert.match(svg, /fill="var\(--boot-logo-accent\)"/, 'the boot wordmark uses the logo accent token')
  assert.doesNotMatch(svg, /var\(--boot-accent\)/, 'the boot wordmark does not use the skeleton accent')
})

// Components use tokens only. Files listed here are always checked whole; with a git base (REET_THEME_BASE, or the merge
// base with origin/main) every line this branch adds to a component is checked too.
const LITERAL = /(?<![\w/])#[0-9a-fA-F]{3,8}\b|\b(rgba?|hsla?|oklch|lab|lch)\(|\b(white|black)\b(?=\s*[;}"'])/
const ALWAYS = ['src/lib/Logo.svelte']
// Every component. In a git path `*` crosses folders, and `**/` would need one: it left out src/App.svelte.
const COMPONENTS = 'src/*.svelte'
const git = args => execFileSync('git', args, { cwd: web, encoding: 'utf8', stdio: ['ignore', 'pipe', 'ignore'] })
const base = () => { try { return process.env.REET_THEME_BASE || git(['merge-base', 'HEAD', 'origin/main']).trim() } catch { return '' } }
// Blanks <script> blocks (keeping line numbers) by scanning, not by pattern: no HTML is parsed with a regexp.
const strip = text => {
  const lower = text.toLowerCase()
  let out = '', at = 0
  for (;;) {
    const open = lower.indexOf('<script', at)
    if (open < 0) return out + text.slice(at)
    const close = lower.indexOf('</script', open)
    const end = close < 0 ? text.length : lower.indexOf('>', close) + 1 || text.length
    out += text.slice(at, open) + text.slice(open, end).replace(/[^\n]/g, '')
    at = end
  }
}

test('URL fragments are not CSS colour literals', () => {
  assert.equal(LITERAL.test("const connectHref = '/machines#add-machine'"), false)
  assert.equal(LITERAL.test('color: #add;'), true)
  assert.equal(LITERAL.test('background:#ffffff;'), true)
})

test('no literal colour in a component', () => {
  const offences = []
  for (const file of ALWAYS) strip(readFileSync(join(web, file), 'utf8')).split('\n').forEach((line, i) => { if (LITERAL.test(line)) offences.push(`${file}:${i + 1}: ${line.trim()}`) })
  const from = base()
  // A shallow checkout (or a fork with no origin/main) has no base: say so, so a passing run is not read as a full check.
  if (!from) console.log('# no literal colour: no git base (set REET_THEME_BASE or fetch origin/main), so only Logo.svelte was checked')
  if (from) {
    assert.deepEqual(git(['ls-files', '--', COMPONENTS]).split('\n').filter(Boolean), git(['ls-files', '--', 'src']).split('\n').filter(f => f.endsWith('.svelte')))
    // A line this branch rewrites may carry a literal it already had; only literals the branch adds count.
    const added = new Map(), removed = new Map()
    let current = ''
    for (const line of git(['diff', '-U0', from, '--', COMPONENTS]).split('\n')) {
      if (line.startsWith('+++ ')) { current = line.slice(6); continue }
      if (line.startsWith('--- ')) continue
      const into = line.startsWith('+') ? added : line.startsWith('-') ? removed : null
      if (!into) continue
      for (const m of line.slice(1).matchAll(new RegExp(LITERAL.source, 'g'))) into.set(`${current}\t${m[0]}`, (into.get(`${current}\t${m[0]}`) ?? 0) + 1)
    }
    for (const [key, n] of added) if (n > (removed.get(key) ?? 0)) offences.push(key.replaceAll('\t', ': adds '))
    for (const file of git(['ls-files', '--others', '--exclude-standard', '--', 'src']).split('\n').filter(f => f.endsWith('.svelte')))
      strip(readFileSync(join(web, file), 'utf8')).split('\n').forEach((line, i) => { if (LITERAL.test(line)) offences.push(`${file}:${i + 1}: ${line.trim()}`) })
  }
  assert.deepEqual(offences, [])
})

// applyTheme leaves the choice where index.html's pre-paint script can read it,
// so a dark preference is painted dark before the profile arrives.
const inflight = `data:text/javascript;base64,${Buffer.from(compile('./inflight.ts')).toString('base64')}`
const { applyTheme, rememberThemeChoice, takeThemeChoice, clearThemeChoice } = await import(`data:text/javascript;base64,${Buffer.from(compile('./api.ts').replace("from './inflight'", `from '${inflight}'`)).toString('base64')}`)

function page() {
  const store = new Map()
  const root = { dataset: {} }
  const metas = ['light', 'dark'].map(scheme => ({ media: `(prefers-color-scheme: ${scheme})`, dataset: { for: scheme } }))
  globalThis.document = { documentElement: root, querySelectorAll: () => metas }
  globalThis.window = { dispatchEvent: () => true }
  globalThis.CustomEvent = class { constructor(type, init) { this.type = type; this.detail = init?.detail } }
  globalThis.localStorage = { getItem: key => store.get(key) ?? null, setItem: (key, value) => store.set(key, value), removeItem: key => store.delete(key) }
  return { root, store, metas }
}

test('a chosen theme is cached for the next first paint', () => {
  const { root, store } = page()
  applyTheme('dark')
  assert.equal(root.dataset.theme, 'dark')
  assert.equal(store.get('reet-theme'), 'dark')
  applyTheme('light')
  assert.equal(root.dataset.theme, 'light')
  assert.equal(store.get('reet-theme'), 'light')
})

test('following the system clears the attribute and caches that choice', () => {
  const { root, store } = page()
  applyTheme('dark')
  applyTheme('system')
  assert.equal('theme' in root.dataset, false)
  assert.equal(store.get('reet-theme'), 'system')
})

test('the browser bar follows a chosen theme and goes back to the system', () => {
  const { metas } = page(), media = () => metas.map(meta => meta.media)
  applyTheme('dark')
  assert.deepEqual(media(), ['not all', 'all'])
  applyTheme('light')
  assert.deepEqual(media(), ['all', 'not all'])
  applyTheme('system')
  assert.deepEqual(media(), ['(prefers-color-scheme: light)', '(prefers-color-scheme: dark)'])
  const html = readFileSync(join(web, 'index.html'), 'utf8')
  for (const p of PALETTES) assert.ok(html.includes(`data-for="${p}" content="${TOKENS[p]['--bg']}"`), `${p} bar colour is --bg`)
})

test('a blocked store still applies the theme to this visit', () => {
  const { root } = page()
  globalThis.localStorage.setItem = () => { throw new Error('storage disabled') }
  applyTheme('dark')
  assert.equal(root.dataset.theme, 'dark')
})

test('a theme chosen while signed out waits for the next sign-in', () => {
  const { store } = page()
  rememberThemeChoice('dark')
  assert.equal(store.get('reet-theme-pending'), 'dark')
  assert.equal(takeThemeChoice(), 'dark')
  assert.equal(store.has('reet-theme-pending'), false)
  assert.equal(takeThemeChoice(), null)
})

test('an unknown pending theme is ignored and cleared', () => {
  const { store } = page()
  store.set('reet-theme-pending', 'sepia')
  assert.equal(takeThemeChoice(), null)
  assert.equal(store.has('reet-theme-pending'), false)
})

test('signing out clears a pending theme so it cannot follow a later sign-in', () => {
  const { store } = page()
  rememberThemeChoice('light')
  clearThemeChoice()
  assert.equal(store.has('reet-theme-pending'), false)
})

test('the boot script reads the key applyTheme writes', () => {
  const html = readFileSync(join(web, 'index.html'), 'utf8')
  assert.match(html, /localStorage\.getItem\('reet-theme'\)/)
})

// A status pill's text is its status colour with a fifth of ink mixed in (the recipe in app.css), on its own 13% wash over
// the page, a card or a raised card. Every status reaches AA in both palettes.
test('status pill text meets AA on its wash in both palettes', () => {
  const hex = c => [1, 3, 5].map(i => parseInt(c.slice(i, i + 2), 16))
  const mix = (a, b, share) => '#' + hex(a).map((v, i) => Math.round(v * share + hex(b)[i] * (1 - share)).toString(16).padStart(2, '0')).join('')
  assert.match(css, /--status-text: color-mix\(in srgb, var\(--status\) 80%, var\(--ink\)\)/)
  for (const p of PALETTES) {
    const t = TOKENS[p]
    for (const name of ['--status-working', '--status-waiting', '--status-starting', '--status-finished', '--status-failed', '--status-ended', '--status-quiet']) {
      const text = mix(t[name], t['--ink'], 0.8)
      for (const ground of ['--card', '--bg', '--card-raised']) {
        const wash = mix(t[name], t[ground], 0.13)
        assert.ok(contrast(text, wash) >= 4.5, `${p}: ${name} pill text ${text} on its wash ${wash} over ${ground} is ${contrast(text, wash).toFixed(2)}`)
      }
    }
  }
})

// A tinted Sessions row (5% of its status over the card) carries the status pill and, for held work, the hollow ring:
// the pill's text keeps AA on its wash over that tint, and the ring keeps 3:1 against the row.
test('a tinted row keeps its pill text at AA and its ring at 3:1', () => {
  const hex = c => [1, 3, 5].map(i => parseInt(c.slice(i, i + 2), 16))
  const mix = (a, b, share) => '#' + hex(a).map((v, i) => Math.round(v * share + hex(b)[i] * (1 - share)).toString(16).padStart(2, '0')).join('')
  for (const p of PALETTES) {
    const t = TOKENS[p]
    for (const name of ['--status-working', '--status-waiting', '--status-starting', '--status-failed']) {
      const row = mix(t[name], t['--card'], 0.05)
      const text = mix(t[name], t['--ink'], 0.8), wash = mix(t[name], row, 0.13)
      assert.ok(contrast(text, wash) >= 4.5, `${p}: ${name} pill text ${text} on ${wash} over the tinted row is ${contrast(text, wash).toFixed(2)}`)
      assert.ok(contrast(t[name], row) >= 3, `${p}: ${name} ring on the tinted row ${row} is ${contrast(t[name], row).toFixed(2)}`)
    }
  }
})

// A chat reet stopped waiting on (finished or quiet) draws the "!" mark in the warning colour, as every other "!" in the
// product is, in place of a dot; its word and the Home board's pill take the same tone. The mark keeps 3:1 against every
// ground a row sits on, a 5% warning tint included; the word keeps 4.5:1 as text, and the board pill's ink 4.5:1 on its
// wash, in both palettes. It is drawn from tokens alone and does not move.
test('the stopped-waiting mark and word take the warning tone and keep their contrast', () => {
  const hex = c => [1, 3, 5].map(i => parseInt(c.slice(i, i + 2), 16))
  const mix = (a, b, share) => '#' + hex(a).map((v, i) => Math.round(v * share + hex(b)[i] * (1 - share)).toString(16).padStart(2, '0')).join('')
  const rule = css.match(/\.status-mark \{[^}]*\}/)?.[0]
  assert.ok(rule, 'app.css draws .status-mark')
  assert.match(rule, /border: [\d.]+px solid var\(--status\)/)
  assert.match(rule, /color: var\(--status\)/)
  assert.doesNotMatch(rule, /#[0-9a-f]{3,8}\b|rgb|animation|transition/i)
  assert.match(css, /:where\(\[data-stopped\]\) \{ --status: var\(--warn\); \}/)
  for (const p of PALETTES) {
    const t = TOKENS[p]
    for (const ground of ['--card', '--bg', '--card-raised']) {
      const tinted = mix(t['--warn'], t[ground], 0.05)
      for (const g of [t[ground], tinted]) {
        assert.ok(contrast(t['--warn'], g) >= 3, `${p}: mark on ${g} is ${contrast(t['--warn'], g).toFixed(2)}`)
        assert.ok(contrast(t['--warn'], g) >= 4.5, `${p}: word on ${g} is ${contrast(t['--warn'], g).toFixed(2)}`)
      }
      const wash = mix(t['--warn'], t[ground], 0.13)
      const ink = p === 'light' ? mix(t['--warn'], '#000000', 0.85) : t['--warn']
      assert.ok(contrast(ink, wash) >= 4.5, `${p}: board pill ink ${ink} on its wash ${wash} over ${ground} is ${contrast(ink, wash).toFixed(2)}`)
      assert.ok(contrast(ink, wash) >= 3, `${p}: mark in the board pill on ${wash}`)
    }
  }
})

// The published skill page (web/public/skill-page.css) is written by the server without the app, so it repeats reet's
// tokens; each one must still be the value app.css gives it, in both palettes.
test('the published skill page repeats the app tokens exactly', () => {
  const page = readFileSync(join(web, 'public/skill-page.css'), 'utf8')
  const block = (start) => { const at = page.indexOf(start); assert.ok(at >= 0, start); return page.slice(at, page.indexOf('}', at)) }
  const read = (text) => Object.fromEntries([...text.matchAll(/(--[\w-]+):\s*(#[0-9a-f]{6})/g)].map((m) => [m[1], m[2]]))
  const palettes = { dark: read(block(':root {')), light: read(block(":root[data-theme='light']")) }
  for (const p of PALETTES) {
    assert.ok(Object.keys(palettes[p]).length >= 14, `${p} palette read`)
    for (const [name, value] of Object.entries(palettes[p])) assert.equal(value, TOKENS[p][name], `${p} ${name}`)
  }
  assert.deepEqual(read(block("@media (prefers-color-scheme: light)")), palettes.light)
})
