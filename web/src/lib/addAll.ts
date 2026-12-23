import { listSkills, loadSkillsPage, type ListDetail } from './api'
import { heldBy } from './lists'

/** What Add all asks before it sends: how many of the list's skills it adds, and on how many machines (null when that
 *  could not be read). A skill the server leaves out is not counted. */
export async function addAllQuestion(detail: ListDetail): Promise<{ count: number; machines: number | null }> {
  const [library, page] = await Promise.allSettled([listSkills({ tab: 'all', q: '', sort: 'name', library: true }), loadSkillsPage('active')])
  const held = heldBy(library.status === 'fulfilled' ? library.value.skills : [])
  return {
    count: detail.skills.filter((s) => !held(s)).length,
    machines: page.status === 'fulfilled' ? page.value.machines : null,
  }
}
