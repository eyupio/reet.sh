<script lang="ts">
  import { onMount } from 'svelte'
  import { listSkills, type Skill } from '../api'
  import { useSkillPrompt } from '../install'
  import SlotPicker, { type SlotOption } from '../launch/SlotPicker.svelte'

  // Search the person's Active skills and hand back one to put into the prompt. The prompt itself is inserted as ordinary
  // editable text by the composer; this dialog knows nothing about where the caret is. The prompt names the skill (as
  // Copy prompt does) and never fetches its original link. Archived skills are off the machines and are not offered.
  // A dialog that knows the machine and agent passes `missing`, the names the agent cannot load there: those rows are
  // listed last and cannot be picked, since the agent would not find the skill.
  let { opener = null, sheet = false, missing = [], where = '', oninsert, onclose }: {
    opener: HTMLElement | null
    sheet: boolean
    missing?: string[]
    where?: string
    oninsert: (skill: Skill) => void
    onclose: () => void
  } = $props()

  const live = { current: true }
  let skills = $state<Skill[]>([])
  let loading = $state(true)
  let error = $state('')
  let query = $state('')
  let sequence = 0
  let timer: ReturnType<typeof setTimeout> | undefined

  const NOT_HERE = 'Not on this machine'
  const rank = (group: string): number => ['In use', 'Saved', 'In your library', NOT_HERE].indexOf(group)
  const absent = $derived(new Set(missing.map(name => name.toLowerCase())))
  const options = $derived(skills.map(skill => {
    const prompt = useSkillPrompt(skill)
    const lacking = !!prompt && absent.has((skill.name || skill.slug || '').trim().toLowerCase())
    return {
      value: skill.id,
      label: skill.name || skill.slug || skill.id,
      description: skill.description || '',
      detail: 'reet',
      group: lacking ? NOT_HERE : skill.used ? 'In use' : skill.bookmarked ? 'Saved' : 'In your library',
      disabled: !prompt || lacking,
      reason: !prompt ? 'This skill has no name to use it by.' : lacking ? `Not on ${where || 'this machine'} yet.` : undefined,
    } satisfies SlotOption
  }).sort((a, b) => rank(a.group ?? '') - rank(b.group ?? '') || a.label.localeCompare(b.label)))

  const status = $derived.by(() => {
    if (loading) return query ? `Searching for “${query}”…` : 'Reading your skills…'
    if (error) return error
    if (!skills.length) return query ? `No skills match “${query}”.` : 'Your library is empty. Add skills on the Skills page.'
    const count = `${skills.length} ${skills.length === 1 ? 'skill' : 'skills'}`
    return query ? `${count} matching “${query}”.` : `${count} ready to use.`
  })

  async function load(text: string) {
    query = text
    const mine = ++sequence
    loading = true
    error = ''
    clearTimeout(timer)
    try {
      const answer = await Promise.race([
        listSkills({ tab: 'all', q: text, sort: 'recent', library: true }),
        new Promise<never>((_, no) => { timer = setTimeout(() => no(new Error('timeout')), 15_000) }),
      ])
      if (!live.current || mine !== sequence) return
      skills = (answer.skills ?? []).filter(skill => skill.status !== 'archived')
    } catch {
      if (!live.current || mine !== sequence) return
      skills = []
      error = 'Couldn’t read your skills just now. Try again in a moment.'
    } finally {
      clearTimeout(timer)
      if (live.current && mine === sequence) loading = false
    }
  }

  function pick(value: string) {
    const skill = skills.find(item => item.id === value)
    if (skill) oninsert(skill)
  }

  onMount(() => {
    void load('')
    return () => { live.current = false; sequence++; clearTimeout(timer) }
  })
</script>

<SlotPicker label="Skill" options={options} value="" sheet={sheet} opener={opener}
  filter="Search your skills" onfilter={(text) => { void load(text) }} status={status}
  onpick={pick} {onclose} />
