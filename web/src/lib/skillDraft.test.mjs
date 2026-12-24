import assert from 'node:assert/strict'
import fs from 'node:fs'
import test from 'node:test'
import ts from 'typescript'

const compile = file => ts.transpileModule(fs.readFileSync(new URL(file, import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText
const url = code => `data:text/javascript;base64,${Buffer.from(code).toString('base64')}`
const skillImport = url(compile('./skillImport.ts'))
const { parseFrontmatter } = await import(skillImport)
const { TEMPLATES, missingFromDraft, readDraft, readyToPublish, saveBar, underName, writeDraft } = await import(url(compile('./skillDraft.ts').replace(`'./skillImport'`, `'${skillImport}'`)))

const md = '---\nname: tidy\nlicense: MIT\ndescription: Tidy things.\nmetadata:\n  owner: sam\n---\n\n# Tidy\n'

test('the fields are read from a simple header, and what else it sets is pointed out', () => {
  assert.deepEqual(readDraft(md), { name: 'tidy', description: 'Tidy things.', also: ['license', 'metadata'], body: '# Tidy\n' })
  assert.deepEqual(readDraft(md.replaceAll('\n', '\r\n')), readDraft(md))
  assert.equal(readDraft(md.replace('Tidy things.', "'it''s'")).description, "it's")
  // A field that is not there yet is empty, and writing it adds the line.
  assert.equal(readDraft('---\nname: tidy\n---\nBody').description, '')
  assert.equal(writeDraft('---\nname: tidy\n---\ndescription: in the text', { description: 'New.' }), '---\ndescription: New.\nname: tidy\n---\ndescription: in the text')
})

test('only the line that was asked for changes', () => {
  assert.equal(writeDraft(md, {}), md)
  assert.equal(writeDraft(md, { name: 'tidy', description: 'Tidy things.', body: '# Tidy\n' }), md)
  assert.ok(writeDraft(md, { description: 'Use when: "x"' }).includes('\nlicense: MIT\n'))
  assert.equal(writeDraft(md, { description: 'Costs $1 and $&.' }), md.replace('Tidy things.', () => 'Costs $1 and $&.'))
  assert.equal(writeDraft(md.replaceAll('\n', '\r\n'), { name: 'neat' }), md.replace('name: tidy', 'name: neat').replaceAll('\n', '\r\n'))
  assert.equal(writeDraft(md.replaceAll('\n', '\r\n'), { body: 'One\nTwo' }), md.replace('# Tidy\n', 'One\nTwo').replaceAll('\n', '\r\n'))
})

test('another name changes the line of the name only, whether or not the fields can show the header', () => {
  assert.equal(underName(md, 'neat'), md.replace('name: tidy', 'name: neat'))
  const plain = md.replace('Tidy things.', '>\n  Tidy\n  things.')
  for (const text of [plain, plain.replaceAll('\n', '\r\n')]) assert.equal(underName(text, 'neat'), text.replace('name: tidy', 'name: neat'))
})

test('every field reads back as it was typed', () => {
  for (const d of ['Use when: "x" # y', "it's", '- dash', 'back\\slash n', 'back\\new', 'ends in a colon:', 'a #tag', 'half typed ', '"quoted"', '[a]', 'true', '123', 'null', '~', 'Été', ''])
    assert.equal(readDraft(writeDraft(md, { description: d })).description, d)
  assert.equal(readDraft(writeDraft(md, { description: 'two\nlines' })).description, 'two lines')
  assert.equal(readDraft(writeDraft(md, { name: '123' })).name, '123')
  for (const body of ['', 'One', '\n\nOne', '---\nname: x\n---\n'])
    for (const file of [md, md.replace('---\n\n', '---\n')])
      assert.equal(readDraft(writeDraft(file, { body })).body, body)
  // YAML reads these values as something other than text, so they are quoted.
  for (const d of ['true', '123', 'null', 'a: b', 'a #b']) assert.ok(writeDraft(md, { description: d }).includes(`description: ${JSON.stringify(d)}\n`), d)
})

test('a header that cannot be read simply is edited as the plain file, and never rewritten', () => {
  for (const bad of [
    '# no header', '---\nname: tidy\ndescription: Not closed.\n',
    md.replace('Tidy things.', '>\n  Tidy\n  things.'), md.replace('Tidy things.', 'Tidy\n  things.'), md.replace('Tidy things.', '\n  Tidy things.'), md.replace('Tidy things.', 'Tidy\n\n  things.'),
    md.replace('Tidy things.', 'Tidy things. # a note'), md.replace('Tidy things.', '"Tidy" # a note'), md.replace('Tidy things.', '"\\x41"'), md.replace('Tidy things.', '*other'), md.replace('Tidy things.', 'Use when: tidying'),
    md.replace('license: MIT', 'name: twice'), md.replace('name: tidy', '"name": tidy'), md.replace('name: tidy', 'name:tidy'), '---\n  name: tidy\n  description: Tidy.\n---\n\nBody\n',
  ]) {
    assert.equal(readDraft(bad), null, bad)
    assert.equal(writeDraft(bad, { name: 'neat', description: 'New.', body: 'New.' }), bad)
  }
})

test('a header another line of which cannot be YAML is edited as the plain file', () => {
  const licence = value => md.replace('license: MIT', `license: ${value}`)
  for (const bad of ['a: b', 'a:', '"MIT', "'MIT", '"MIT" or later', "'it's'", '[a, b', '{a: b', '[a]]', '["a]', '[a # b]', '[filename] [format]', '[a] b', '{a: b} c', '- MIT', '@me', '% done', '`MIT`', '*.md']) {
    assert.equal(readDraft(licence(bad)), null, bad)
    assert.equal(writeDraft(licence(bad), { name: 'neat' }), licence(bad))
  }
  for (const good of ['', 'MIT # see: the file', '# see: the file', 'https://example.com', '12:30', "it's", '"a: b" # c', '"\\x41 \\" ["', "'it''s: ['", '[a, "]", b] # [', "[it's, that's]", '{a: [b, c]}', '[a, b]', '[a, [b, c]]', '{a: [b], c: d}', '[[a] , [b]]', '&x a', '!!str a',
    '\n  owner: sam', '\n- a\n- b', '|\n  a: b\n  "c', '>-\n  a: [', '"MIT\n  or later"', '[a,\n  b]'])
    assert.deepEqual(readDraft(licence(good))?.also, ['license', 'metadata'], good)
  assert.equal(readDraft(md.replace('license: MIT', 'argument-hint: [filename] [format]')), null)
})

test('a quoted value is read as it was written, here and on import', () => {
  assert.equal(parseFrontmatter(md.replace('Tidy things.', '"back\\\\new \\u00e9"')).fields.description, 'back\\new é')
  assert.equal(parseFrontmatter(md.replace('Tidy things.', '"\\x41 \\"b\\""')).fields.description, '\\x41 "b"')
})

test('a bare null is empty, as it is to the server', () => {
  for (const value of ['null', '~', 'NULL', 'null # later']) assert.equal(parseFrontmatter(md.replace('Tidy things.', value)).fields.description, '', value)
  for (const value of ['null', '~']) assert.equal(readDraft(md.replace('Tidy things.', value)).description, '', value)
  assert.equal(readDraft(md.replace('Tidy things.', '"null"')).description, 'null')
})

test('what is missing is said field by field, in the order of the page', () => {
  const whole = { slug: 'tidy', description: 'Tidy things.', body: 'x' }
  assert.equal(missingFromDraft(whole), null)
  assert.equal(missingFromDraft({ slug: 'tidy', description: '', body: 'x' }).says, 'Say when an agent should use it to save this')
  assert.deepEqual(missingFromDraft({ slug: '', description: '', body: '' }), { field: 'name', says: 'Give it a name to save this' })
  for (const slug of ['Tidy', 'a--b', '-a', 'a'.repeat(65)]) assert.equal(missingFromDraft({ ...whole, slug }).field, 'name', slug)
  assert.equal(missingFromDraft({ ...whole, description: ' ' }).field, 'description')
  // The server counts bytes.
  assert.equal(missingFromDraft({ ...whole, description: 'é'.repeat(512) }), null)
  assert.deepEqual(missingFromDraft({ ...whole, description: 'é'.repeat(513) }), { field: 'description', says: 'Shorten “When should an agent use it?” to save this' })
  assert.deepEqual(missingFromDraft({ ...whole, body: '\n ' }), { field: 'body', says: 'Write some instructions to save this' })
})

test('the save bar says where the text stands', () => {
  const draft = { published: false, saved: true, dirty: false, busy: false, failed: '', missing: '' }
  const row = (more, says, actions, tone = '') => assert.deepEqual(saveBar({ ...draft, ...more }), { says, actions, tone })
  row({ dirty: true }, 'Unsaved changes', ['save', 'publish'])
  row({ dirty: true, missing: 'Say when an agent should use it to save this' }, 'Say when an agent should use it to save this', ['save', 'publish'])
  row({}, 'Saved', ['publish'])
  row({ revived: true }, 'This skill had been deleted somewhere else, so it was saved again as a draft.', ['publish'])
  row({ revived: true, dirty: true }, 'Unsaved changes', ['save', 'publish'])
  row({ published: true, dirty: true }, 'Unsaved changes. The public page still shows the last version.', ['update'])
  row({ published: true }, 'Published', ['view'])
  row({ dirty: true, failed: 'No connection' }, 'No connection', ['save', 'publish'], 'bad')
  row({ published: true, dirty: true, failed: 'No connection' }, 'No connection', ['update'], 'bad')
  // Whether it is public is not known: neither is said.
  row({ published: true, doubt: true }, 'This may or may not be public', ['view'])
  row({ published: true, dirty: true, doubt: true }, 'Unsaved changes', ['update'])
  row({ dirty: true, doubt: true }, 'Unsaved changes', ['save', 'publish'])
  // A new skill nobody has saved is not saved, touched or not.
  row({ saved: false }, 'Unsaved changes', ['save', 'publish'])
  row({ published: true, dirty: true, missing: 'Write some instructions to save this' }, 'Write some instructions to save this', ['update'])
  row({ dirty: true, busy: true }, 'Saving…', ['save', 'publish'])
  // Changed somewhere else: the one thing to press is the save that replaces that version, and it says what goes with it.
  const over = does => `This skill was changed somewhere else since you opened it. ${does} To read that version first, open it in another tab.`
  const theirs = { dirty: true, news: 'theirs' }
  row(theirs, over('Saving replaces that version.'), ['save'], 'warn')
  row({ ...theirs, published: true }, over('Saving over it puts your words on the public page.'), ['update'], 'warn')
  row({ ...theirs, active: true }, over('Saving over it puts your words on your machines.'), ['save'], 'warn')
  row({ ...theirs, published: true, active: true }, over('Saving over it puts your words on the public page and your machines.'), ['update'], 'warn')
  row({ ...theirs, becomes: 'neat' }, over('Saving over it names it neat.'), ['save'], 'warn')
  row({ ...theirs, becomes: 'neat', active: true }, over('Saving over it names it neat and puts your words on your machines.'), ['save'], 'warn')
  row({ ...theirs, failed: 'No connection' }, 'No connection', ['save'], 'bad')
  row({ ...theirs, missing: 'Write some instructions to save this' }, 'Write some instructions to save this', ['save'])
  row({ news: 'theirs' }, 'Saved', ['publish'])
  // Its new name went through before the words were refused.
  row({ ...theirs, moved: true, active: true }, `The new name is saved, but not your other changes. ${over('Saving over it puts your words on your machines.')}`, ['save'], 'warn')
  row({ moved: true }, 'Saved', ['publish'])
  // It was taken off the machines for a publish that was then refused, whatever refused it.
  row({ ...theirs, off: true }, `This skill is off your machines now. ${over('Saving replaces that version.').replace('This skill', 'It')}`, ['save'], 'warn')
  row({ off: true, failed: 'This skill was not published: this skill is too big.' }, 'This skill is off your machines now. It was not published: this skill is too big.', ['publish'], 'bad')
  row({ off: true, failed: 'reet could not be reached, so this skill may or may not be published.' }, 'This skill is off your machines now. reet could not be reached, so it may or may not be published.', ['publish'], 'bad')
  row({ ...theirs, off: true, moved: true }, `This skill is off your machines now. The new name is saved, but not your other changes. ${over('Saving replaces that version.')}`, ['save'], 'warn')
  row({ dirty: true, off: true, failed: 'No connection' }, 'This skill is off your machines now. No connection', ['save', 'publish'], 'bad')
  row({ off: true }, 'Saved', ['publish'])
  // This page's own change, which it had been told had failed.
  row({ dirty: true, news: 'ours', published: true }, 'Your last change did reach reet. Saving now puts your words on the public page.', ['update'], 'warn')
  row({ dirty: true, news: 'ours', active: true }, 'Your last change did reach reet. Saving now puts your words on your machines.', ['save'], 'warn')
  // With nobody else getting the words there is nothing to say of it, and both buttons are back.
  row({ dirty: true, news: 'ours' }, 'Unsaved changes', ['save', 'publish'])
})

test('a template is ready to publish once its prompts are replaced', () => {
  assert.deepEqual(TEMPLATES.map(t => t.name), ['Blank', 'Checklist', 'Reviewer', 'Writer'])
  for (const template of TEMPLATES) {
    const draft = readDraft(writeDraft('---\nname: tidy\ndescription: Tidy things.\n---\n\n', { body: template.body }))
    assert.equal(draft.body, template.body)
    const ready = body => readyToPublish({ slug: draft.name, description: draft.description, body })
    assert.deepEqual(ready(template.body).map(r => r.ok), [true, true, false], template.id)
    // One prompt left is still one too many; a link of the person's own is not a prompt.
    const prompts = template.body.match(/\[[^\]\n]+\]/g) ?? []
    if (prompts.length) assert.equal(ready(`Done. ${prompts.at(-1)}`)[2].ok, false)
    assert.deepEqual(ready(prompts.reduce((text, p) => text.replace(p, '[A guide](https://example.com)'), template.body || 'Tidy up.')).map(r => r.ok), [true, true, true], template.id)
  }
  assert.deepEqual(readyToPublish({ slug: '', description: '', body: '' }).map(r => r.ok), [false, false, false])
})
