import { mount } from 'svelte'
import '../../src/app.css'
import MoreMenu, { type MenuItem } from '../../src/lib/MoreMenu.svelte'

// ?theme=light|dark picks the palette (dark, the designed one, by default).
document.documentElement.dataset.theme = new URLSearchParams(location.search).get('theme') === 'light' ? 'light' : 'dark'

// One menu near the top and one at the foot of the window; what a pressed item does is only recorded.
const ran: string[] = []
;(window as unknown as { __ran: string[] }).__ran = ran
const items: MenuItem[] = [
  { label: 'Rename', run: () => ran.push('Rename') },
  { label: 'Open the guide', href: '#guide' },
  { label: 'Export', disabled: true, run: () => ran.push('Export') },
  'line',
  { label: 'Delete', danger: true, run: () => ran.push('Delete') },
]
mount(MoreMenu, { target: document.getElementById('top')!, props: { label: 'Actions for Top', items } })
mount(MoreMenu, { target: document.getElementById('foot')!, props: { label: 'Actions for Foot', items } })
