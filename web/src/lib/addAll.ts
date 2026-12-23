import { listSkills, loadSkillsPage, type ListDetail } from './api'

/** What Add all asks before it sends: how many of the list's skills it adds, and on how many machines (null when that
 *  could not be read). A skill the library has, or has another of the same name as, is not counted: the server leaves it. */
export async function addAllQuestion(detail: ListDetail): Promise<{ count: number; machines: number | null }> {
  const [library, page] = await Promise.allSettled([listSkills({ tab: 'all', q: '', sort: 'name' }), loadSkillsPage('active')])
  const mine = library.status === 'fulfilled' ? library.value.skills : []
  const ids = new Set(mine.map((s) => s.id))
  const names = new Set(mine.flatMap((s) => [s.name, s.slug].filter(Boolean).map((n) => n.toLowerCase())))
  return {
    count: detail.skills.filter((s) => !ids.has(s.id) && !names.has((s.slug || s.name).toLowerCase())).length,
    machines: page.status === 'fulfilled' ? page.value.machines : null,
  }
}
