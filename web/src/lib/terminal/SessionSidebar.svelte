<script lang="ts">
 import { factoryBadge, sessionAgent, type FactoryMember } from '../gafferOutcome'
 import SessionSignals from '../sessions/SessionSignals.svelte'
 import { sessionInsights } from '../sessions/insightStore'
 import { signalWords } from '../sessionInsights'
 import AgentControl from '../AgentControl.svelte'
 import InterfaceMark from '../sessions/InterfaceMark.svelte'
 import {onMount,tick,type Snippet} from 'svelte'
 import {terminalArchivable,terminalClosed,type FolderProject,type SessionStart,type TerminalMachine,type TerminalSession} from './api'
 import { projectName, standIn, startLine, startTone } from './starts'
 import TerminalIcon from './TerminalIcon.svelte'
 import { toolName } from '../agentLaunch'
 import { modelLabel } from '../models'
 import { PROJECT_COLOURS as palette, projectColour, projectColourHex, type ProjectColour } from '../projectColour'
 import { PROJECT_CAP, NO_PROJECT, orderProjectGroups, projectGroupKey, needCount, needLabel, needsInput, sanitiseCollapsed, sessionMark, statusLine, toggleCollapsed, visibleProjects } from './panelState'
 import { heldWork, interfaceWord, sessionStatus, statusLabel, stoppedWaiting } from '../sessionStatus'
 import { attentionRuleOf } from '../attention'
 import { monogram } from '../home'
 // layout: a docked column beside the terminal, a drawer over it (phones, an unpinned tablet), or the 64 px mini rail.
 // onclose is the chevron (collapseLabel names what it does); onexpand, onnewsession and the pin belong to the workspace.
 let {factory=new Map(),machines,known=machines,sessions:allSessions,starts=[],selectedAgent,selectedSession,selectedStart='',preferenceKey,onselect,onstart,onclose,onrefresh,onaction,ondisconnect,onnew,onagent,cancreate,busy=false,layout='docked',collapseLabel='Close session navigation',onexpand,onfind,onnewsession,pinnable=false,pinned=false,onpin,projects,projectRunning=new Map<string,number>(),currentProject='',onprojectstart,onprojectnew,onprojectadd,onprojectcolour,serverNow=Date.now(),reconnecting=new Set<string>(),machinesSection,ondismiss}:{factory?:Map<string,FactoryMember>;machines:TerminalMachine[];/** The machines and their VMs: where a session's own machine is looked up. Nothing is offered from it. */known?:TerminalMachine[];sessions:TerminalSession[];/** The starts that have a row of their own. */starts?:SessionStart[];selectedAgent:string;selectedSession:string;selectedStart?:string;preferenceKey:string;onselect:(item:TerminalSession)=>void;onstart?:(start:SessionStart)=>void;onclose:()=>void;onrefresh:()=>void;onaction:(kind:'rename'|'end'|'archive',item:TerminalSession)=>void;ondisconnect:()=>void;onnew:(id:string)=>void;onagent?:(id:string,opener:HTMLElement|null)=>void;cancreate:(id:string)=>boolean;busy?:boolean;layout?:'docked'|'drawer'|'mini';collapseLabel?:string;onexpand?:()=>void;onfind?:()=>void;onnewsession?:(opener?:HTMLElement)=>void;pinnable?:boolean;pinned?:boolean;onpin?:()=>void;projects?:FolderProject[];projectRunning?:Map<string,number>;currentProject?:string;onprojectstart?:(project:FolderProject,opener:HTMLElement)=>void;onprojectnew?:(project:FolderProject,opener:HTMLElement)=>void;onprojectadd?:(opener:HTMLElement)=>void;onprojectcolour?:(project:FolderProject,colour:ProjectColour)=>void;serverNow?:number;reconnecting?:ReadonlySet<string>;/** The machines, first in the panel; told whether it is the rail. */machinesSection:Snippet<[boolean]>;/** Closes a drawer, from Escape. */ondismiss?:()=>void}=$props()
 let query=$state(''),sort=$state('custom'),group=$state('project'),order=$state<string[]>([]),colors=$state<Record<string,string>>({}),notice=$state('')
 // Folded sections (Projects, Your sessions, and each group by key) are saved with the other layout choices. The toolbar's
 // View control holds Sort and Group; search lives behind its magnifier so the sessions start straight under the toolbar.
 let collapsed=$state<string[]>([]),projectsExpanded=$state(false),viewOpen=$state(false),searchOpen=$state(false)
 let searchInput=$state<HTMLInputElement>()
 // Plain shell sessions (no agent, no chat) are not listed: only agent sessions are, so the list is not mixed with the machine's own terminals.
 // A start is listed whatever it starts: nothing else in the panel shows it.
 const sessions=$derived([...starts.map(standIn),...allSessions.filter(item=>item.structured||!!item.tool)])
 const startOf=$derived(new Map(starts.map(start=>[standIn(start).id,start])))
 const selected=$derived(selectedStart?`start:${selectedStart}`:selectedSession)
 function choose(item:TerminalSession){const start=startOf.get(item.id);if(start)onstart?.(start);else onselect(item)}
 const isFolded=(key:string)=>collapsed.includes(key)
 function fold(key:string){collapsed=toggleCollapsed(collapsed,key);persist()}
 // The toolbar keeps search behind its magnifier: the list of sessions starts directly under it.
 function toggleFind(open=!searchOpen){searchOpen=open;if(open)void tick().then(()=>searchInput?.focus());else query=''}
 /** Opens the search field and puts the cursor in it; the workspace's mini rail calls this through the page. */
 export function openFind(){searchOpen=true;void tick().then(()=>{searchInput?.focus();searchInput?.select()})}
 let menu=$state<HTMLElement>(),context=$state<{item:TerminalSession;x:number;y:number}|null>(null),machineContext=$state<{item:TerminalMachine;x:number;y:number}|null>(null),returnFocus:HTMLElement|undefined,dragging=''
 let projectMenu=$state<{item:FolderProject;x:number;y:number}|null>(null),projectFocus:HTMLElement|undefined
 const machineName=(id:string)=>known.find(item=>item.agentId===id)?.host||'Unavailable machine'
 // A session on a machine that can inspect its workspace may report the branch's pull request to the navigation.
 const inspectable=$derived(new Set(known.filter(item=>item.capabilities?.inspect).map(item=>item.agentId)))
 const liveSession=(item:TerminalSession)=>startOf.get(item.id)?.state!=='failed'&&['creating','running','end_requested'].includes(item.state)
 const projectOf=(item:TerminalSession)=>projects?.find(project=>project.id===item.projectId)
 // A session keeps the colour chosen for it; with none, it carries its project's identity colour.
 const sessionColour=(item:TerminalSession)=>colors[item.id]||projectOf(item)?.colour||''
 // What a row marks: under its project's heading only a colour chosen for the session itself, as the heading has the project's.
 const ownColour=(item:TerminalSession)=>palette.find(c=>c.id&&c.id===(group==='project'?colors[item.id]:sessionColour(item)))?.name
 const sessionColourHex=(item:TerminalSession)=>projectColourHex(sessionColour(item))
 const projectSessions=(p:FolderProject)=>sessions.filter(item=>item.projectId===p.id)
 const newestProjectSession=(p:FolderProject)=>projectSessions(p).find(item=>['creating','running','end_requested'].includes(item.state))??projectSessions(p)[0]
 const matches=$derived(sessions.filter(item=>`${item.title} ${projectOf(item)?.name??''} ${machineName(item.agentId)} ${startOf.has(item.id)?rowWord(item):item.state.replaceAll('_',' ')}`.toLowerCase().includes(query.toLowerCase())))
 // The header names what it counts: live sessions (the Show sessions badge counts the same), then any finished ones listed too.
 const liveCount=$derived(matches.filter(liveSession).length)
 const finishedCount=$derived(matches.filter(item=>!liveSession(item)&&!startOf.has(item.id)).length)
 // Sessions waiting on the person, by project and overall: the badges that stay visible when a section is folded.
 const waitingProjects=$derived(new Set(sessions.filter(item=>item.projectId&&needsInput(item)).map(item=>item.projectId as string)))
 const projectNeeds=(p:FolderProject)=>needCount(projectSessions(p))
 // The lower half of the panel lists the projects not already shown above. Grouped by project, that is the ones with
 // nothing in flight (an active project's + and menu live on its group header, so none appears twice); in every other
 // grouping no project is shown above, so all of them are listed here and their actions stay within reach.
 const inactiveProjects=$derived((projects??[]).filter(p=>!sessions.some(item=>item.projectId===p.id)))
 const listedProjects=$derived(group==='project'?inactiveProjects:(projects??[]))
 const projectView=$derived(projects?visibleProjects(listedProjects,projectRunning,waitingProjects,currentProject,projectsExpanded):{shown:[],hidden:0})
 const projectsNeed=$derived(listedProjects.reduce((n,p)=>n+projectNeeds(p),0))
 const sessionsNeed=$derived(needCount(matches))
 function ordered(list:TerminalSession[]){const ranked=new Map(order.map((id,i)=>[id,i]));return [...list].sort((a,b)=>{if(sort==='name')return a.title.localeCompare(b.title)||a.id.localeCompare(b.id);if(sort==='recent')return b.updatedAt-a.updatedAt||a.id.localeCompare(b.id);if(sort==='created')return b.createdAt-a.createdAt||a.id.localeCompare(b.id);if(sort==='status')return a.state.localeCompare(b.state)||a.title.localeCompare(b.title)||a.id.localeCompare(b.id);return (ranked.get(a.id)??Number.MAX_SAFE_INTEGER)-(ranked.get(b.id)??Number.MAX_SAFE_INTEGER)||a.createdAt-b.createdAt||a.id.localeCompare(b.id)})}
 const sorted=$derived(ordered(matches))
 // The mini rail lists every session (no machine filter or search), in the panel's order.
 const railSessions=$derived(ordered(sessions))
 const sortNames:Record<string,string>={custom:'custom order',name:'by name',recent:'recently updated',created:'newest first',status:'by status'}
 const groupNames:Record<string,string>={none:'no grouping',project:'by project',machine:'by machine',status:'by status',colour:'by colour'}
 // The rail's dot tells the state by shape as well as colour: running a filled circle, starting a ring, ending a half circle, lost a diamond, finished a hollow square.
 // A lost chat being reconnected in place reads as starting again, not as lost.
 const isReconnecting=(item:TerminalSession)=>(item.state==='lost'||item.state==='exited')&&reconnecting.has(item.id)
 const rowWord=(item:TerminalSession)=>startOf.has(item.id)?startLine(startOf.get(item.id)!):isReconnecting(item)?'Reconnecting':heldWork(item)?statusLabel('working',true):stoppedWaiting(item)?statusLabel('finished',false,true):statusLine(item)
 const rowDot=(item:TerminalSession)=>{const start=startOf.get(item.id);return start?startTone(start)==='waiting'?'needs':startTone(start):isReconnecting(item)?'starting':sessionMark(item)}
 const rowStatus=(item:TerminalSession)=>startOf.has(item.id)?startTone(startOf.get(item.id)!):isReconnecting(item)?'starting':sessionStatus(item)
 // The same rule the project badge counts: waiting approvals and questions, plus an unseen finished or failed turn. A row
 // that the badge counts must look like it, or the number has nothing to point at.
 const needsPerson=(item:TerminalSession)=>attentionRuleOf(item,Date.now())!==null
 const rowNeed=(item:TerminalSession)=>needsInput(item)?`needs you, ${needsInput(item)}`:needsPerson(item)?'needs you':rowWord(item)
 // The marks for changed files and the pull request are inside the row's button, whose name replaces them, so it says them.
 const rowSignals=(item:TerminalSession)=>signalWords($sessionInsights[item.id]?.status,$sessionInsights[item.id]?.github?.pull,serverNow).map(words=>`, ${words}`).join('')
 // The row's native tooltip carries what the row has no space for: its project, branch and agent/model. It waits for the
 // pointer to rest, so it never covers the list the way a card that opened on every hover did.
 const rowTitle=(item:TerminalSession)=>`${item.title}\n${projectOf(item)?`${projectOf(item)!.name} · `:''}${machineName(item.agentId)} · ${rowNeed(item)}${item.tool?`\n${toolName(item.tool)}${item.model?` · ${modelLabel(item.model)}`:''}`:''}${item.worktreeBranch?`\n${item.worktreeBranch}`:''}`
 // Until its own project is listed a start is under the name that project will have.
 function projectKey(item:TerminalSession){const start=startOf.get(item.id);if(!start||projectOf(item))return projectGroupKey(item);const name=projectName(start,projects);return name?`name:${name}`:NO_PROJECT}
 function groupKey(item:TerminalSession){return group==='project'?projectKey(item):group==='machine'?item.agentId:group==='status'?(startOf.get(item.id)?.state==='failed'?'not_started':item.state):group==='colour'?(colors[item.id]||'none'):''}
 const groups=$derived.by(()=>{const out=new Map<string,{key:string;title:string;items:TerminalSession[]}>();for(const item of sorted){const key=groupKey(item);if(!out.has(key))out.set(key,{key,title:group==='project'?(key===NO_PROJECT?'No project':projects?.find(p=>p.id===key)?.name||(key.startsWith('name:')?key.slice(5):'Unknown project')):group==='machine'?machineName(key):group==='status'?key.replaceAll('_',' '):group==='colour'?(palette.find(c=>c.id===key)?.name||'No colour'):'',items:[]});out.get(key)!.items.push(item)}if(group==='machine')for(const machine of machines){if(!out.has(machine.agentId)&&(!query||machine.host.toLowerCase().includes(query.toLowerCase())))out.set(machine.agentId,{key:machine.agentId,title:machine.host,items:[]})}if(group==='project'){return orderProjectGroups([...out.values()],(projects??[]).map(p=>p.id))}return [...out.values()]})
 // A start's row is made anew when its project comes, and when it is its session's: the keyboard's place on it stays.
 const begun=new Map<string,string>()
 $effect.pre(()=>{
  for(const start of starts)if(start.session)begun.set(standIn(start).id,start.session.id)
  void groups;void railSessions
  const row=(document.activeElement as HTMLElement|null)?.dataset.row??''
  if(!row.startsWith('start:'))return
  void tick().then(()=>{
   if(document.activeElement!==document.body)return
   const rows=[...document.querySelectorAll<HTMLElement>('[data-row]')]
   ;(rows.find(item=>item.dataset.row===row)??rows.find(item=>item.dataset.row===begun.get(row)))?.focus({preventScroll:true})
  })
 })
 // A new agent session starts on the selected session's machine, else the current machine, else the first that can take one.
 // Only a session or machine the person already chose names the machine; the dialog never picks one for them.
 const agentForNew=$derived(allSessions.find(item=>item.id===selectedSession)?.agentId||selectedAgent||'')
 $effect(()=>{if(!selected||layout==='mini')return;void tick().then(()=>document.querySelector('#terminal-sessions li.selected')?.scrollIntoView({block:'nearest'}))})
 function persist(){try{localStorage.setItem(preferenceKey,JSON.stringify({sort,group,order,colors,collapsed}))}catch{/* browser storage is optional */}}
 onMount(()=>{try{const saved=JSON.parse(localStorage.getItem(preferenceKey)||'{}');if(['custom','name','recent','created','status'].includes(saved.sort))sort=saved.sort;if(['none','project','machine','status','colour'].includes(saved.group))group=saved.group;collapsed=sanitiseCollapsed(saved.collapsed);if(Array.isArray(saved.order))order=[...new Set(saved.order.filter((v:unknown)=>typeof v==='string'))].slice(0,2000) as string[];if(saved.colors&&typeof saved.colors==='object'&&!Array.isArray(saved.colors))colors=Object.fromEntries(Object.entries(saved.colors).filter((entry):entry is [string,string]=>typeof entry[1]==='string'&&palette.some(c=>c.id===entry[1])))}catch{/* ignore an invalid preference */}})
 // A menu is placed near its opener, then measured and pulled back inside the window: its height grows with the text
 // size, so a fixed allowance per menu cannot keep a long one (session actions on a phone) above the bottom edge.
 async function fitMenu(){await tick();const el=menu;if(!el)return;const rect=el.getBoundingClientRect();const left=Math.max(8,Math.min(parseFloat(el.style.left)||rect.left,innerWidth-rect.width-8));const top=Math.max(8,Math.min(parseFloat(el.style.top)||rect.top,innerHeight-rect.height-8));el.style.left=`${left}px`;el.style.top=`${top}px`;el.querySelector<HTMLButtonElement>('button:not(:disabled)')?.focus()}
 async function openMenu(event:MouseEvent|KeyboardEvent,item:TerminalSession){event.preventDefault();machineContext=null;newContext=null;returnFocus=event.currentTarget as HTMLElement;const box=returnFocus.getBoundingClientRect();context={item,x:Math.min(Math.max(8,'clientX'in event&&event.clientX?event.clientX:box.left),Math.max(8,innerWidth-240)),y:Math.max(8,Math.min('clientY'in event&&event.clientY?event.clientY:box.bottom,innerHeight-330))};await fitMenu()}
 async function openMachineMenu(event:MouseEvent|KeyboardEvent,id:string){const item=machines.find(m=>m.agentId===id);if(!item)return;event.preventDefault();context=null;newContext=null;returnFocus=event.currentTarget as HTMLElement;const box=returnFocus.getBoundingClientRect();machineContext={item,x:Math.min(Math.max(8,'clientX'in event&&event.clientX?event.clientX:box.left),Math.max(8,innerWidth-240)),y:Math.max(8,Math.min('clientY'in event&&event.clientY?event.clientY:box.bottom,innerHeight-190))};await fitMenu()}
 // The machine's + asks what to start: a plain terminal, an agent session, or an agent in one of the machine's projects.
 let newContext=$state<{item:TerminalMachine;x:number;y:number}|null>(null)
 async function openNewMenu(event:MouseEvent|KeyboardEvent,id:string){const item=machines.find(m=>m.agentId===id);if(!item)return;event.preventDefault();context=null;machineContext=null;projectMenu=null;returnFocus=event.currentTarget as HTMLElement;const box=returnFocus.getBoundingClientRect();newContext={item,x:Math.min(Math.max(8,box.left),Math.max(8,innerWidth-250)),y:Math.max(8,Math.min(box.bottom+4,innerHeight-300))};await fitMenu()}
 const projectsOn=(id:string)=>(projects??[]).filter(p=>p.host===id)
 function newTerminal(id:string){closeMenu(false);onnew(id)}
 function newAgent(id:string){const opener=returnFocus??null;closeMenu(false);onagent?.(id,opener)}
 function closeMenu(focus=true){context=null;machineContext=null;newContext=null;if(focus)returnFocus?.focus()}
 function menuKey(event:KeyboardEvent){if(event.key==='Escape'){event.preventDefault();closeMenu();return}if(event.key==='Tab'){closeMenu(false);return}if(!['ArrowDown','ArrowUp','Home','End'].includes(event.key))return;event.preventDefault();const buttons=[...menu!.querySelectorAll<HTMLElement>('button:not(:disabled),a[href]')],index=buttons.indexOf(document.activeElement as HTMLElement);buttons[event.key==='Home'?0:event.key==='End'?buttons.length-1:(index+(event.key==='ArrowDown'?1:-1)+buttons.length)%buttons.length]?.focus()}
 function action(kind:'rename'|'end'|'archive'){if(!context)return;const item=context.item;closeMenu(false);onaction(kind,item)}
 function colour(id:string){if(!context)return;colors={...colors,[context.item.id]:id};persist()}
 function move(id:string,target:string){if(id===target||sort!=='custom')return;const from=sessions.find(item=>item.id===id),to=sessions.find(item=>item.id===target);if(!from||!to)return;if(groupKey(from)!==groupKey(to)){notice='Move within a group, or choose No grouping to reorder across groups.';return}const ids=[...order,...sorted.map(item=>item.id)].filter((value,index,all)=>value!==id&&!startOf.has(value)&&all.indexOf(value)===index);ids.splice(Math.max(0,ids.indexOf(target)),0,id);order=ids;notice='Session order saved in this browser.';persist()}
 function moveBy(delta:number){if(!context)return;const rows=(groups.find(item=>item.key===groupKey(context!.item))?.items||[]).filter(item=>!startOf.has(item.id)),index=rows.findIndex(item=>item.id===context!.item.id),target=rows[index+delta];if(!target)return;if(delta<0)move(context.item.id,target.id);else move(target.id,context.item.id)}
 function startDrag(event:DragEvent,item:TerminalSession){if(sort!=='custom'){event.preventDefault();return}dragging=item.id;event.dataTransfer?.setData('application/x-reet-session',item.id);if(event.dataTransfer)event.dataTransfer.effectAllowed='move'}
 function drop(event:DragEvent,item:TerminalSession){event.preventDefault();if(dragging&&event.dataTransfer?.getData('application/x-reet-session')===dragging)move(dragging,item.id);dragging=''}
 // A project's menu opens from its row (right-click), its menu button or Shift+F10. Starting a session and the colour
 // both belong to the project, so the panel offers them without sending the person to Home.
 function menuPoint(event:MouseEvent|KeyboardEvent,el:HTMLElement,width=230,height=260){const box=el.getBoundingClientRect();return{x:Math.min(Math.max(8,'clientX'in event&&event.clientX?event.clientX:box.left),Math.max(8,innerWidth-width)),y:Math.max(8,Math.min('clientY'in event&&event.clientY?event.clientY:box.bottom,innerHeight-height))}}
 async function openProjectMenu(event:MouseEvent|KeyboardEvent,p:FolderProject){event.preventDefault();context=null;machineContext=null;newContext=null;projectFocus=event.currentTarget as HTMLElement;projectMenu={item:p,...menuPoint(event,projectFocus)};await fitMenu()}
 function closeProjectMenu(focus=true){projectMenu=null;if(focus)projectFocus?.focus()}
 // A project's + asks what to start in its folder (agent or terminal), the same choice the panel's + offers; when the host
 // has no chooser wired, it falls back to the agent start it has always done.
 function startProject(p:FolderProject,opener:HTMLElement){closeProjectMenu(false);(onprojectnew??onprojectstart)?.(p,opener)}
 function chooseProjectColour(p:FolderProject,id:ProjectColour){onprojectcolour?.(p,id)}
 function openProject(p:FolderProject){closeProjectMenu(false);const item=newestProjectSession(p);if(item)choose(item)}
</script>
<!-- The navigation capitalises a machine's name; what follows it ("· reet microVM") keeps its own letters. -->
{#snippet machineLabel(name: string)}<span class="asis">{name}</span>{/snippet}
<svelte:window onpointerdown={event=>{if((context||machineContext||projectMenu||newContext)&&!menu?.contains(event.target as Node)){closeMenu(false);closeProjectMenu(false)}}} onblur={()=>{closeMenu(false);closeProjectMenu(false)}} />
{#if layout==='mini'}
<aside id="terminal-sessions" class="session-rail" aria-label="Session rail">
 <button class="rail-control rail-expand" onclick={onexpand} aria-label="Expand sessions" title="Expand sessions"><TerminalIcon name="panel"/></button>
 <button class="rail-control" onclick={()=>onnewsession?.()} disabled={!machines.length} aria-label="New session" title="New session"><TerminalIcon name="plus"/></button>
 <button class="rail-control" onclick={onfind} aria-label="Find sessions" title="Find sessions"><TerminalIcon name="search"/></button>
 <div class="rail-machines">{@render machinesSection(true)}</div>
 <nav aria-label="Terminal sessions"><ul>{#each railSessions as item(item.id)}<li class:needs={needsPerson(item)}><button class="rail-session" data-row={item.id} data-status={rowStatus(item)} aria-current={item.id===selected?'true':undefined} aria-label={`${item.title} on ${machineName(item.agentId)}, ${needsInput(item)?`needs you, ${needsInput(item)}`:rowWord(item)}`} title={`${item.title}\n${machineName(item.agentId)} · ${needsInput(item)?`needs you, ${needsInput(item)}`:rowWord(item)}`} style={`--session-colour:${sessionColourHex(item)}`} onclick={()=>choose(item)} oncontextmenu={startOf.has(item.id)?undefined:event=>openMenu(event,item)} onkeydown={event=>{if(!startOf.has(item.id)&&(event.key==='ContextMenu'||event.shiftKey&&event.key==='F10'))void openMenu(event,item)}}>{#if !needsInput(item)&&rowDot(item)==='finished'&&!stoppedWaiting(item)}<span class="status-tick rail-tick" aria-hidden="true"></span>{:else}<span class="rail-dot {needsInput(item)?'needs':rowDot(item)}" aria-hidden="true"></span>{/if}<span aria-hidden="true">{monogram(item.title)}</span></button></li>{/each}</ul></nav>
 <button class="rail-control" onclick={onclose} aria-label="Close session navigation" title="Close sessions">‹</button>
</aside>
{:else}
<!-- What belongs to the whole panel stands at its top: whether it stays open, and folding it away. -->
{#snippet own()}<span class="own">{#if pinnable}<button type="button" class="pin" aria-pressed={pinned} aria-label="Keep open" onclick={onpin} title={pinned?'The panel stays open beside the terminal':'Keep the panel open beside the terminal'}><svg class="pin-glyph" aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M9 3h6l-1 6 3 3v2H7v-2l3-3z"/><path d="M12 14v7"/></svg><span class="pin-label">Keep open</span></button>{/if}<button class="collapse tool" onclick={onclose} aria-label={collapseLabel} title={collapseLabel}><TerminalIcon name="panel"/></button></span>{/snippet}
<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<aside id="terminal-sessions" class="session-sidebar" class:drawer={layout==='drawer'} aria-label="Session navigation" onkeydown={event=>{if(layout==='drawer'&&event.key==='Escape'&&!event.defaultPrevented){event.preventDefault();ondismiss?.()}}}>
 {#if layout==='drawer'}<div class="drawer-head"><strong>Sessions</strong>{@render own()}</div>{/if}
 <div class="machines" class:beside={layout!=='drawer'} class:pinnable>{@render machinesSection(false)}{#if layout!=='drawer'}{@render own()}{/if}</div>
 <!-- The panel's own toggle lives at the top, whether the panel is full, a drawer or a rail, so it is always in the
      same place; the workspace header's Sessions button is the same control and place when the panel is closed. -->
 <div class="panel-head"><span class="vh">Session navigation controls</span>
  <header><strong><button type="button" class="fold" aria-expanded={!isFolded('sessions')} aria-controls="panel-sessions-body" onclick={()=>fold('sessions')}><span class="chev" class:folded={isFolded('sessions')} aria-hidden="true"></span>Your sessions <small>{liveCount}</small>{#if finishedCount}{' '}<small class="finished">· {finishedCount} finished</small>{/if}{#if sessionsNeed}<span class="need-badge" title={needLabel(sessionsNeed)} aria-label={needLabel(sessionsNeed)}>{sessionsNeed}</span>{/if}</button></strong></header>
  <span class="header-actions"><button type="button" class="tool find-toggle" class:active={searchOpen} aria-expanded={searchOpen} aria-controls="panel-find" aria-label="Search sessions" title="Find a session or machine" onclick={()=>toggleFind()}><TerminalIcon name="search"/></button><button type="button" class="tool view-toggle" class:active={viewOpen} aria-expanded={viewOpen} aria-controls="panel-organise" aria-label={`View options: ${sortNames[sort]}, ${groupNames[group]}`} title="View options" onclick={()=>viewOpen=!viewOpen}><TerminalIcon name="appearance"/></button>{#if onnewsession||onagent}<button type="button" class="tool new-agent" aria-label="Start a new session" title="Start an agent or terminal session" disabled={!machines.length||(!onnewsession&&!agentForNew)} onclick={event=>onnewsession?onnewsession(event.currentTarget):onagent?.(agentForNew,event.currentTarget)}><TerminalIcon name="plus"/></button>{/if}</span>
 </div>
 {#if searchOpen}<label class="find-row" id="panel-find"><span class="vh">Find sessions</span><input bind:this={searchInput} type="search" bind:value={query} placeholder="Find a session or machine…" aria-label="Find sessions" onkeydown={event=>{if(event.key==='Escape'){event.preventDefault();toggleFind(false)}}} /></label>{/if}
 <div class="panel-scroll">
 {#if viewOpen}<div class="organise" id="panel-organise"><label>Sort<select aria-label="Sort sessions" value={sort} onchange={event=>{sort=event.currentTarget.value;persist()}}><option value="custom">Custom order</option><option value="name">Name</option><option value="recent">Recently updated</option><option value="created">Newest first</option><option value="status">Status</option></select></label><label>Group<select aria-label="Group sessions" value={group} onchange={event=>{group=event.currentTarget.value;persist()}}><option value="none">No grouping</option><option value="project">Project</option><option value="machine">Machine</option><option value="status">Status</option><option value="colour">Colour</option></select></label></div>{/if}
 {#if !isFolded('sessions')||query}<div id="panel-sessions-body" class="sessions-body">
 <nav aria-label="Terminal sessions">{#each groups as section(section.key)}<section class="session-group" class:tree={group==='project'}>{#if section.title}{#if group==='machine'}<div class="machine-group-header"><h2><button type="button" class="fold" aria-expanded={!isFolded(`group:${section.key}`)} onclick={()=>fold(`group:${section.key}`)}><span class="chev" class:folded={isFolded(`group:${section.key}`)} aria-hidden="true"></span>{@render machineLabel(section.title)}</button>{#if isFolded(`group:${section.key}`)&&needCount(section.items)}<span class="need-badge" title={needLabel(needCount(section.items))} aria-label={needLabel(needCount(section.items))}>{needCount(section.items)}</span>{/if}<small>{section.items.length}</small></h2><button class="machine-more" aria-label={`Actions for machine ${section.title}`} title="Machine terminal actions" onclick={event=>openMachineMenu(event,section.key)}><TerminalIcon name="more"/></button><button class="machine-new" aria-label={`New terminal on ${section.title}`} title={cancreate(section.key)?`New terminal on ${section.title}`:'Machine unavailable or terminal limit reached'} disabled={!cancreate(section.key)} onclick={event=>openNewMenu(event,section.key)} aria-haspopup="menu"><TerminalIcon name="plus"/></button></div>{:else}<h2 style={group==='project'?`--project-colour:${projectColourHex(projects?.find(p=>p.id===section.key)?.colour||'')}`:undefined}><button type="button" class="fold" aria-expanded={!isFolded(`group:${section.key}`)} onclick={()=>fold(`group:${section.key}`)}><span class="chev" class:folded={isFolded(`group:${section.key}`)} aria-hidden="true"></span>{#if group==='project'&&section.key!==NO_PROJECT}<span class="project-dot" class:blank={!projects?.find(p=>p.id===section.key)?.colour} aria-hidden="true"></span>{/if}<span class="fold-title">{section.title}</span></button>{#if isFolded(`group:${section.key}`)&&needCount(section.items)}<span class="need-badge" title={needLabel(needCount(section.items))} aria-label={needLabel(needCount(section.items))}>{needCount(section.items)}</span>{/if}<small>{section.items.length}</small>{#if group==='project'&&section.key!==NO_PROJECT}{@const p=projects?.find(item=>item.id===section.key)}{#if p}<button type="button" class="project-action project-more" aria-label={`Actions for ${p.name}`} aria-haspopup="menu" aria-expanded={projectMenu?.item.id===p.id} onclick={event=>openProjectMenu(event,p)}><TerminalIcon name="more"/></button><button type="button" class="project-action group-new" aria-label={`New session in ${p.name}`} title={cancreate(p.host)?`Start an agent or terminal session in ${p.name}`:'The machine is unavailable or this session limit is reached'} disabled={!cancreate(p.host)} onclick={event=>startProject(p,event.currentTarget)}><TerminalIcon name="plus"/></button>{/if}{/if}</h2>{/if}{/if}{#if !(section.title&&isFolded(`group:${section.key}`)&&!query)}<ul>{#each section.items as item(item.id)}{@const status = rowStatus(item)}{@const start = startOf.get(item.id)}<li class:selected={item.id===selected} class:needs={needsPerson(item)} data-status={status} data-stopped={stoppedWaiting(item) ? '' : undefined} style={`--session-colour:${sessionColourHex(item)}`} ondragover={event=>{if(dragging&&!start)event.preventDefault()}} ondrop={event=>drop(event,item)}>
  <button class="session-row" data-row={item.id} aria-current={item.id===selected?'true':undefined} aria-label={`${item.title} on ${machineName(item.agentId)}${projectOf(item)?`, in ${projectOf(item)!.name}`:''}${interfaceWord(item)?`, ${interfaceWord(item).toLowerCase()}`:''}${sessionAgent(factory.get(item.id),item)?`, run by ${sessionAgent(factory.get(item.id),item)!.name}`:''}, ${rowNeed(item)}${start?'':rowSignals(item)}`} title={rowTitle(item)} onclick={()=>choose(item)} oncontextmenu={start?undefined:event=>openMenu(event,item)} onkeydown={event=>{if(!start&&(event.key==='ContextMenu'||event.shiftKey&&event.key==='F10'))void openMenu(event,item)}}>{#if rowDot(item)==='finished'&&!stoppedWaiting(item)}<span class="status-tick row-tick" aria-hidden="true"></span>{:else if heldWork(item)&&!isReconnecting(item)}<span class="status-ring row-ring" aria-hidden="true"></span>{:else if stoppedWaiting(item)}<span class="status-mark row-mark" aria-hidden="true"></span>{:else}<span class="session-dot" aria-hidden="true"></span>{/if}<span class="row-copy"><strong>{item.title}</strong>{#if factory.get(item.id)}<span class="factory-mark" title={`Part of a Factory pipeline: ${factory.get(item.id)!.pipeline}`}>{factoryBadge(factory.get(item.id)!)}</span>{/if}{#if sessionAgent(factory.get(item.id),item)}{@const agent=sessionAgent(factory.get(item.id),item)!}<span class="control-mark"><AgentControl compact name={agent.name} client={agent.client} /></span>{/if}<span class="row-facts"><small class:asis={start}>{#if start||group==='machine'}<span class="word">{rowWord(item)}</span>{:else}{@const word=rowWord(item)!=='running'||sessionStatus(item)!=='working'?rowWord(item):''}<span class="where"><span>{@render machineLabel(machineName(item.agentId))}</span>{word?' · ':''}</span>{#if word}<span class="word">{word}</span>{/if}{/if}</small>{#if ownColour(item)}<i class="own-colour" title={ownColour(item)} aria-hidden="true"></i>{/if}<InterfaceMark session={item} /></span>{#if !start}<SessionSignals sessionId={item.id} now={serverNow} canInspect={inspectable.has(item.agentId)} active={liveSession(item)} />{/if}</span>{#if start&&(start.state==='starting'||start.state==='paused')}<span class="segments" aria-hidden="true">{#each start.steps as step (step.name)}<span class={step.state}></span>{/each}</span>{/if}</button>
  {#if !start}<button class="row-actions" aria-label={`Actions for ${item.title}`} title={sort==='custom'?'Session actions · drag to reorder':'Session actions'} draggable={sort==='custom'} ondragstart={event=>startDrag(event,item)} ondragend={()=>dragging=''} onclick={event=>openMenu(event,item)} oncontextmenu={event=>openMenu(event,item)}><TerminalIcon name="more"/></button>{/if}
 </li>{/each}</ul>{#if !section.items.length}<p class="empty machine-empty">No sessions yet.</p>{/if}{/if}</section>{:else}<p class="empty">{query?'No matching sessions.':allSessions.length?'No agent sessions. Your shells are under their machines.':'No sessions yet.'}</p>{/each}</nav>
 </div>{/if}
 {#if onprojectstart && projects}
  <section class="projects" aria-label={group==='project'?'Inactive projects':'Projects'}>
   <div class="projects-head"><button type="button" class="fold" aria-expanded={!isFolded('projects')} aria-controls={!isFolded('projects') && projects.length ? 'panel-projects-list' : undefined} onclick={()=>fold('projects')}><span class="chev" class:folded={isFolded('projects')} aria-hidden="true"></span><h2>{group==='project'?'Inactive projects':'Projects'}</h2>{#if isFolded('projects')}<small>{listedProjects.length}</small>{#if projectsNeed}<span class="need-badge" title={needLabel(projectsNeed)} aria-label={needLabel(projectsNeed)}>{projectsNeed}</span>{/if}{/if}</button>{#if onprojectadd}<button type="button" class="project-action project-add" aria-label="Add a project" title="Add a project" onclick={event => onprojectadd(event.currentTarget)}><TerminalIcon name="plus"/></button>{/if}</div>
   {#if isFolded('projects')}
    <!-- Folded: the header carries the count and any waiting badge. -->
   {:else if projects.length}
    <ul id="panel-projects-list">
      {#each projectView.shown as p (p.id)}
       {@const live = projectRunning.get(p.id) ?? 0}
       {@const need = projectNeeds(p)}
       <li class:current={currentProject === p.id} class:needs={need > 0} style={`--project-colour:${projectColourHex(p.colour)}`}>
        <button type="button" class="project-row" aria-current={currentProject === p.id ? 'true' : undefined} aria-label={`${p.name}, ${need > 0 ? `${needLabel(need)}, ` : ''}${live > 0 ? `${live} running` : 'no live sessions'}, on ${p.machine || 'a machine no longer enrolled'}`} onclick={() => openProject(p)} oncontextmenu={event => openProjectMenu(event, p)} onkeydown={event => { if (event.key === 'ContextMenu' || event.shiftKey && event.key === 'F10') void openProjectMenu(event, p) }}>
         <span class="project-dot" class:blank={!p.colour} aria-hidden="true"></span>
         <span class="project-name">{p.name}</span>
         {#if need}<span class="need-badge" aria-hidden="true" title={`${needLabel(need)}`}>{need}</span>{/if}
         {#if live}<small class="project-live" aria-hidden="true">{live}</small>{/if}
        </button>
        <button type="button" class="project-action project-more" aria-label={`Actions for ${p.name}`} aria-haspopup="menu" aria-expanded={projectMenu?.item.id === p.id} onclick={event => openProjectMenu(event, p)}><TerminalIcon name="more"/></button>
        <button type="button" class="project-action" aria-label={`New session in ${p.name}`} title={cancreate(p.host) ? `New session in ${p.name}` : 'The machine is unavailable or this session limit is reached'} disabled={!cancreate(p.host)} onclick={event => startProject(p, event.currentTarget)}><TerminalIcon name="plus"/></button>
       </li>
      {/each}
    </ul>
    {#if projectView.hidden>0}<button type="button" class="link show-more" onclick={()=>projectsExpanded=true}>Show {projectView.hidden} more</button>{:else if projectsExpanded&&listedProjects.length>PROJECT_CAP}<button type="button" class="link show-more" onclick={()=>projectsExpanded=false}>Show fewer</button>{/if}
   {:else}<p class="empty project-empty">{group==='project'&&projects.length ? 'Every project already has a session above.' : 'Add a project to start an agent in one of your folders.'}</p>{/if}
  </section>
 {/if}
 {#if notice}<p class="notice" role="status">{notice}</p>{/if}<footer>{#if projects}<a class="manage-projects" href="/" title="Manage projects on Home">Manage projects →</a>{/if}<a href="/machines">Manage machines →</a><button class="link" onclick={onrefresh}>Refresh status</button><small class="vh">Layout, colours and order saved in this browser. Use Custom order to drag sessions.</small></footer>
 </div>
</aside>
{/if}
{#if context}<div class="session-context" role="menu" aria-label={`Actions for ${context.item.title}`} tabindex="-1" bind:this={menu} style={`left:${context.x}px;top:${context.y}px`} onkeydown={menuKey}>
 <p>{context.item.title}<small>{machineName(context.item.agentId)}</small></p>
 <button role="menuitem" disabled={busy||known.find(m=>m.agentId===context!.item.agentId)?.serverEnabled===false} onclick={()=>action('rename')}>Rename session</button>
 <button role="menuitem" disabled={context.item.id!==selectedSession||terminalClosed(context.item.state)} onclick={()=>{closeMenu(false);ondisconnect()}}>Disconnect this browser</button>
 {#if terminalArchivable(context.item.state)}<button role="menuitem" disabled={busy} onclick={()=>action('archive')}>Remove from history…</button>{/if}{#if !terminalClosed(context.item.state)}<button role="menuitem" class="danger" disabled={busy||known.find(m=>m.agentId===context!.item.agentId)?.serverEnabled===false} onclick={()=>action('end')}>{context.item.state==='end_requested'?'Retry end request…':'Stop session…'}</button>{/if}
 <div class="menu-order"><button role="menuitem" disabled={sort!=='custom'} onclick={()=>moveBy(-1)}>Move up</button><button role="menuitem" disabled={sort!=='custom'} onclick={()=>moveBy(1)}>Move down</button></div>
 <span class="colour-label">Session colour</span><div class="colours">{#each palette as choice}<button role="menuitemradio" aria-checked={(colors[context.item.id]||'')===choice.id} aria-label={choice.name} title={choice.name} style={`--swatch:${choice.hex}`} onclick={()=>colour(choice.id)}>{choice.id===''?'×':''}</button>{/each}</div>
</div>{/if}
{#if projectMenu}<div class="session-context project-context" role="menu" aria-label={`Actions for ${projectMenu.item.name}`} tabindex="-1" bind:this={menu} style={`left:${projectMenu.x}px;top:${projectMenu.y}px`} onkeydown={menuKey}>
 <p>{projectMenu.item.name}<small>{projectMenu.item.machine || 'machine not enrolled'}</small></p>
 <button role="menuitem" disabled={!cancreate(projectMenu.item.host)} onclick={event => startProject(projectMenu!.item, projectFocus ?? (event.currentTarget as HTMLElement))}>New session here</button>
 <a role="menuitem" href={`/?project=${encodeURIComponent(projectMenu.item.id)}`}>Show on Home</a>
 <span class="colour-label">Project colour</span><div class="colours">{#each palette as choice}<button role="menuitemradio" aria-checked={projectColour(projectMenu.item.colour) === choice.id} aria-label={choice.name} title={choice.name} style={`--swatch:${choice.hex}`} onclick={() => chooseProjectColour(projectMenu!.item, choice.id)}>{choice.id === '' ? '×' : ''}</button>{/each}</div>
</div>{/if}
{#if newContext}<div class="session-context" role="menu" aria-label={`New session on ${newContext.item.host}`} tabindex="-1" bind:this={menu} style={`left:${newContext.x}px;top:${newContext.y}px`} onkeydown={menuKey}>
 <p>New session on {newContext.item.host}<small>What do you want to start?</small></p>
 <button role="menuitem" disabled={!cancreate(newContext.item.agentId)} onclick={()=>{if(newContext)newTerminal(newContext.item.agentId)}}>Terminal</button>
 {#if onagent}<button role="menuitem" onclick={()=>{if(newContext)newAgent(newContext.item.agentId)}}>Agent session…</button>{/if}
 {#if onprojectstart}{#each projectsOn(newContext.item.agentId) as project(project.id)}<button role="menuitem" onclick={event=>{closeMenu(false);onprojectstart?.(project,returnFocus??(event.currentTarget as HTMLElement))}}>Agent in {project.name}</button>{/each}{/if}
</div>{/if}
{#if machineContext}<div class="session-context" role="menu" aria-label={`Actions for machine ${machineContext.item.host}`} tabindex="-1" bind:this={menu} style={`left:${machineContext.x}px;top:${machineContext.y}px`} onkeydown={menuKey}>
 <p>{machineContext.item.host}<small>{machineContext.item.ready?'Ready for terminals':'Not ready for terminals'}</small></p>
 <button role="menuitem" disabled={!cancreate(machineContext.item.agentId)} onclick={()=>{if(machineContext)newTerminal(machineContext.item.agentId)}}>New terminal</button>
 {#if onagent}<button role="menuitem" onclick={()=>{if(machineContext)newAgent(machineContext.item.agentId)}}>New agent session</button>{/if}
 <a role="menuitem" href={`/machines?machine=${encodeURIComponent(machineContext.item.host)}`}>Manage machine…</a>
</div>{/if}
<style>
 .tool.new-agent{color:var(--accent-text)}.tool:disabled{opacity:.4;cursor:default}
 .machine-group-header{position:relative;display:flex;align-items:center;margin-bottom:2px}.machine-group-header h2{flex:1;align-items:center;min-width:0;margin:0}.machine-new,.machine-more{flex:none;display:grid;place-items:center;min-width:28px;min-height:28px;padding:0;border:0;border-radius:6px;background:none;color:var(--muted);cursor:pointer}.machine-new:hover:not(:disabled),.machine-more:hover{color:var(--ink);background:var(--tint)}.machine-new:disabled{opacity:.35;cursor:default}.machine-empty{margin:0;padding-left:22px}.session-context>a{min-height:32px;border-radius:6px;padding:6px 8px;font-size:0.875rem;color:var(--ink);text-decoration:none}.session-context>a:hover,.session-context>a:focus-visible{background:var(--tint)}
 .session-sidebar{position:relative;display:flex;flex-direction:column;gap:0;background:var(--bg);padding:0;min-height:0;min-width:0;overflow:hidden}.panel-scroll{flex:1;min-height:0;overflow:auto;display:flex;flex-direction:column;gap:8px;padding:8px 8px 0}header{display:flex;flex:1;justify-content:flex-start;align-items:center;gap:8px;min-width:0;font-size:0.875rem}header small{color:var(--muted);font-size:0.875rem;font-weight:400;margin-left:6px;font-variant-numeric:tabular-nums}.collapse{display:inline-flex;align-items:center;justify-content:center;background:none;border:0;border-radius:6px;cursor:pointer;font-size:1.5rem;color:var(--muted);min-width:28px;min-height:28px}.collapse:hover{background:var(--tint);color:var(--accent-text)}.panel-head{position:relative;flex:none;z-index:2;display:flex;align-items:center;justify-content:space-between;gap:4px;padding:6px 8px 6px 16px;background:var(--bg);border-bottom:1px solid var(--line-soft)}label{display:grid;gap:4px;min-width:0;font-size:0.875rem;color:var(--muted)}input:not([type=checkbox]),select{width:100%;min-width:0;min-height:34px;padding:6px 8px;font-size:0.875rem}.organise{display:grid;grid-template-columns:1fr 1fr;gap:8px}.organise select{font-size:0.875rem;min-height:30px;padding:4px}nav{display:grid;gap:10px;align-content:start}.session-group{min-width:0}.session-group h2{position:relative;display:flex;align-items:center;min-height:28px;margin:0;padding-left:8px;font-size:0.875rem;color:var(--ink);text-transform:capitalize}.session-group h2 small{flex:none;min-width:28px;text-align:center;color:var(--muted);font-size:0.875rem;font-weight:400;font-variant-numeric:tabular-nums}ul{list-style:none;display:grid;gap:2px;margin:0;padding:0}li{position:relative;display:flex;align-items:stretch;border-radius:6px;min-width:0}.session-group:has(h2) li{padding-left:12px}li.selected{background:var(--tint)}li.selected .session-row strong,li.needs .session-row strong{font-weight:600}li:hover:not(.selected){background:var(--line-soft)}.session-row{display:flex;gap:6px;align-items:flex-start;text-align:left;flex:1;min-width:0;padding:5px 8px;background:transparent;border:0;color:var(--ink);cursor:pointer}.session-row .row-copy{display:grid;gap:1px;min-width:0;flex:1}
 /* Under the title: where, state, and the kind of session at the end. The state is never cut for the others: the machine
    shortens, then gives up its place (the row's tooltip names both), and the kind drops a line. */
 .row-facts{display:flex;flex-wrap:wrap;align-items:center;gap:0 8px;min-width:0}.row-facts small{display:flex;flex:1 1 auto;flex-wrap:wrap;align-content:flex-end;height:1.4em;min-width:0;max-width:100%;overflow:hidden;white-space:pre;line-height:1.4}.where{display:flex;flex:1 1 6ch;width:0;max-width:max-content}.where>span,.word{overflow:hidden;text-overflow:ellipsis}.word{max-width:100%}.row-facts :global(.iface){margin-left:auto;padding:0;border:0;line-height:1.4}.own-colour{flex:none;width:8px;height:8px;border-radius:2px;background:var(--session-colour)}
 .session-row strong{font-size:0.875rem;font-weight:400;line-height:1.35;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}.session-row small{font-size:0.875rem;color:var(--muted);text-transform:capitalize;overflow-wrap:anywhere}.asis{text-transform:none}.row-ring{width:8px;height:8px;margin-top:6px}.row-mark{margin:3px -4px 0}.session-dot,.row-ring{margin-inline:2px}.session-dot{height:8px;width:8px;flex:none;background:var(--status);border-radius:50%;margin-top:6px;box-sizing:border-box}.row-tick{margin-top:4px}
 li[data-status='waiting'] .word,li[data-status='failed'] .word{color:var(--status);font-weight:500}
.row-actions{display:grid;place-items:center;width:28px;flex:none;padding:0;border:0;border-radius:6px;background:transparent;color:var(--muted);cursor:pointer}.row-actions[draggable=true]{cursor:grab}.row-actions:hover{color:var(--ink)}.empty,.notice{font-size:0.875rem;color:var(--muted);line-height:1.6}.notice{margin:0}footer{display:flex;flex-wrap:wrap;gap:4px 16px;margin:auto -8px 0;padding:10px 16px 12px;border-top:1px solid var(--line-soft)}.link,footer>a{font-size:0.875rem;text-decoration:none;text-align:left;white-space:nowrap;border:0;background:none;padding:0;color:var(--muted);cursor:pointer}.link:hover,footer>a:hover{color:var(--accent-text);text-decoration:underline}footer small{font-size:0.875rem;line-height:1.6;color:var(--muted)}.session-context{position:fixed;z-index:40;width:232px;max-height:calc(100dvh - 16px);overflow:auto;padding:6px;border:1px solid var(--line);border-radius:8px;background:var(--card);box-shadow:0 12px 35px rgb(0 0 0 / .2);display:grid;gap:2px}.session-context>p{font-size:0.875rem;font-weight:600;overflow-wrap:anywhere;margin:4px 8px 8px}.session-context p small{display:block;font-size:0.875rem;color:var(--muted);font-weight:400;margin-top:4px}.session-context button{min-height:32px;background:none;border:0;border-radius:6px;padding:6px 8px;text-align:left;font-size:0.875rem;color:var(--ink);cursor:pointer}.session-context button:hover,.session-context button:focus-visible{background:var(--tint)}.session-context button:disabled{opacity:.4;cursor:default}.session-context button.danger{color:var(--bad)}.menu-order{border-top:1px solid var(--line);margin-top:4px;padding-top:4px;display:flex}.menu-order button{flex:1}.colour-label{font-size:0.875rem;color:var(--muted);margin:8px}.colours{display:flex;gap:4px;padding:0 8px 6px}.colours button{border:1px solid var(--line);background:var(--swatch);padding:0;height:24px;width:24px;min-height:24px;text-align:center}.colours button[aria-checked=true]{outline:2px solid var(--ink);outline-offset:2px}.vh{position:absolute;width:1px;height:1px;overflow:hidden;clip-path:inset(50%)}.session-sidebar.drawer{position:absolute;inset:0 auto 0 0;width:min(85%,var(--sidebar-width));z-index:8;border-right:1px solid var(--line);box-shadow:12px 0 30px rgb(0 0 0 / .12)}
 /* With a pointer a menu button waits: over a row's end, and in a heading in the place of its count. */
 @media(hover:hover) and (pointer:fine){.row-actions,.project-more,.machine-more{position:absolute;opacity:0;background:inherit}.row-actions{right:2px;top:2px;height:28px}.project-more,.machine-more{right:28px}li:hover>.row-actions,.row-actions:focus-visible,:is(h2,li,.machine-group-header):hover>:is(.project-more,.machine-more),:is(.project-more,.machine-more):is(:focus-visible,[aria-expanded=true]){opacity:1}:is(.project-more,.machine-more):is(:focus-visible,[aria-expanded=true]){background:var(--tint)}:is(h2:has(.project-more),.machine-group-header):hover small{visibility:hidden}}
 /* The machines stand first and never take more than two fifths of the panel. */
 .machines{flex:none;max-height:40%;overflow-y:auto;padding:8px 6px;border-bottom:1px solid var(--line-soft)}
 .rail-machines{flex:none;width:44px;max-height:40%;overflow-y:auto;scrollbar-width:none}
 .machines{position:relative}.own{display:flex;align-items:center;gap:2px}.machines .own{position:absolute;top:9px;right:8px}.machines.beside :global(header){padding-right:34px}.machines.beside.pinnable :global(header){padding-right:64px}
 .machines .pin{width:28px;padding:0;justify-content:center;border-color:transparent;background:none}.machines .pin-label{display:none}
 @media(pointer:coarse){.machines .own{gap:0}.machines.beside :global(header){padding-right:48px}.machines.beside.pinnable :global(header){padding-right:92px}.machines .pin{width:44px}}
 .drawer-head{flex:none;display:flex;align-items:center;justify-content:space-between;padding:6px 8px 0 16px;font-size:0.875rem}
 @media(pointer:coarse){.machine-new,.machine-more{min-height:40px;min-width:36px}.collapse,.session-context button{min-height:40px}.row-actions{width:44px;min-height:44px}.colours button{height:30px;width:30px}}

 .header-actions{display:flex;align-items:center;gap:2px;flex:none}.tool{display:grid;place-items:center;width:28px;height:28px;min-width:28px;min-height:28px;padding:0;border:1px solid transparent;border-radius:6px;background:none;color:var(--muted);cursor:pointer}.tool:hover,.tool:focus-visible{background:var(--tint);color:var(--ink)}.tool.active{background:var(--tint);color:var(--accent-text);border-color:var(--line)}.find-row{flex:none;display:grid;gap:4px;padding:0 12px 8px;background:var(--bg);border-bottom:1px solid var(--line)}.find-row input{min-height:32px}.pin{display:inline-flex;align-items:center;gap:4px;min-height:28px;padding:4px 8px;border:1px solid var(--line);border-radius:6px;background:var(--card);color:var(--muted);font-size:0.875rem;cursor:pointer}.pin-glyph{width:14px;height:14px;flex:none}.pin-label{white-space:nowrap}.pin[aria-pressed=true]{border-color:var(--accent);color:var(--accent-text);background:var(--tint)}.pin:hover{border-color:var(--accent)}
 /* The drawer slides in from the edge; with reduced motion it simply appears. */
 @media(prefers-reduced-motion:no-preference){.session-sidebar.drawer{animation:reet-drawer-in .16s ease-out}}
 @keyframes -global-reet-drawer-in{from{transform:translateX(-24px);opacity:0}to{transform:none;opacity:1}}
 /* Mini rail: 64 px, one 44 px button per session (state mark and initials; the name, machine and state are its label and tooltip). */
 .session-rail{display:flex;flex-direction:column;align-items:center;gap:6px;padding:8px 0;background:var(--bg);min-height:0;min-width:0;overflow:hidden}.session-rail nav{display:block;flex:1;min-height:0;width:100%;overflow-y:auto;overflow-x:hidden;border-top:1px solid var(--line);padding-top:6px}.session-rail ul{justify-items:center;gap:6px}.session-rail li{border:0;display:block}
 .rail-control,.rail-session{position:relative;display:grid;place-items:center;width:44px;height:44px;flex:none;padding:0;border:1px solid transparent;border-radius:8px;background:none;color:var(--muted);font:600 .95rem var(--sans);cursor:pointer}.rail-control:hover:not(:disabled),.rail-session:hover{background:var(--card);border-color:var(--line);color:var(--accent-text)}.rail-control:disabled{opacity:.4;cursor:default}
 .rail-session{color:var(--ink);font-size:0.875rem;background:color-mix(in srgb,var(--session-colour) 18%,transparent)}.rail-session[aria-current=true]{border-color:var(--accent);box-shadow:inset 0 0 0 1px var(--accent)}
 .rail-dot{position:absolute;top:3px;right:3px;width:9px;height:9px;box-sizing:border-box}.rail-tick{position:absolute;top:2px;right:2px;width:11px;height:11px}.rail-dot.needs{border-radius:50%;background:var(--status);box-shadow:0 0 0 2px color-mix(in srgb,var(--status) 35%,transparent)}.rail-dot.running{border-radius:50%;background:var(--status)}.rail-dot.starting{border-radius:50%;border:2px solid var(--status)}.rail-dot.ending{border-radius:50%;border:1px solid var(--status);background:linear-gradient(90deg,var(--status) 50%,transparent 50%)}.rail-dot.lost{width:8px;height:8px;transform:rotate(45deg);background:var(--status)}.rail-dot.failed{border-radius:50%;background:var(--status)}.rail-dot.finished{border-radius:1px;border:2px solid var(--status)}
 /* Projects at the foot of the panel: the same folder projects as Home, each with its own + and menu. The dot is identity;
    the count in green is live state, said separately. */
 .projects{display:grid;gap:2px;margin-inline:-8px;padding:6px 8px 8px;border-top:1px solid var(--line-soft)}
 .projects-head{display:flex;align-items:center;min-height:28px;padding-left:8px;font-weight:600}
 .projects-head .fold{flex:1}
 .projects li{align-items:center;padding-left:22px}
 .projects li.current{background:var(--line-soft)}
 .project-row{display:flex;flex:1;align-items:center;gap:8px;min-width:0;min-height:30px;padding:4px 4px 4px 0;border:0;background:none;color:var(--ink);font:inherit;font-size:0.875rem;text-align:left;cursor:pointer}
 .project-dot{flex:none;width:8px;height:8px;border-radius:50%;background:var(--project-colour)}
 .project-dot.blank{border:1.5px solid var(--line-deep)}
 .project-name{flex:1;min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
 .project-live{flex:none;color:var(--good);font-size:0.875rem;font-weight:600;font-variant-numeric:tabular-nums}
 .project-action{flex:none;display:grid;place-items:center;width:28px;height:28px;padding:0;border:0;border-radius:6px;background:none;color:var(--muted);cursor:pointer}
 .project-action:hover:not(:disabled){color:var(--ink);background:var(--tint)}
 .project-action:disabled{opacity:.35;cursor:default}
 .project-empty{margin:0;padding:0 8px}
 /* Fold buttons: a chevron and the section's name. A folded header keeps its count and the amber badge for anything waiting. */
 header>strong{min-width:0;flex:1}.fold{display:inline-flex;flex-wrap:wrap;align-items:center;gap:2px 6px;max-width:100%;min-width:0;min-height:26px;padding:0;border:0;background:none;color:inherit;font:inherit;text-transform:inherit;letter-spacing:inherit;cursor:pointer;text-align:left}
 .fold:hover{color:var(--accent-text)}.fold .chev{flex:none;display:grid;place-items:center;width:10px;height:10px}.fold .chev::before{content:'';width:6px;height:6px;border:solid var(--muted);border-width:0 1.5px 1.5px 0;transform:translateY(-1.5px) rotate(45deg)}.fold .chev.folded::before{transform:translateX(-1.5px) rotate(-45deg)}.fold h2{margin:0;font:inherit;letter-spacing:inherit;text-transform:inherit;color:inherit}.fold small{color:var(--muted);font-size:0.875rem;font-weight:400;font-variant-numeric:tabular-nums}
 .session-group h2 .fold{font-size:inherit;font-weight:inherit}
 /* Project tree: each project is a parent row; its sessions' titles line up under its name. */
 .session-group.tree h2{text-transform:none}
 .need-badge{display:inline-grid;place-items:center;min-width:16px;height:16px;padding:0 6px;border-radius:6px;background:var(--warn);color:var(--bg);font-size:0.875rem;font-weight:600;line-height:1;margin-left:6px;font-variant-numeric:tabular-nums}
 .session-group h2 .need-badge{flex:none;margin-left:0}
 .sessions-body{display:grid;gap:12px;min-width:0}
 .show-more{justify-self:start;padding:4px 8px 4px 38px}
 .organise{padding:0 8px 4px}.empty,.notice{padding:0 8px}
 /* A session the need badge counts (waiting, or an unseen failed or finished turn): its title in bold and its
    mark and state in amber, so the number always has rows to point at. */
 li.needs .status-tick{color:var(--warn)}
 li[data-status='waiting'] .session-dot{background:var(--status-waiting);box-shadow:0 0 0 3px color-mix(in srgb,var(--status-waiting) 30%,transparent)}
 /* A start's steps, in the row's own foot, where they add nothing to its height. */
 .segments{position:absolute;right:8px;bottom:0;left:38px;display:flex;gap:3px}.segments>*{flex:1;height:2px;border-radius:2px;background:var(--line)}.segments>.done,.segments>.skipped{background:var(--status-working)}.segments>.running,.segments>.paused{background:var(--status)}
 .session-row small.asis{text-transform:none}
 li.needs .word{color:var(--warn);font-weight:600}li.needs .session-row small{text-transform:none}

 .project-context>a:hover,.project-context>a:focus-visible{background:var(--tint)}
 @media(pointer:coarse){.project-row{min-height:44px}.project-action{width:44px;height:44px}}
 /* A touch tablet, upright or sideways (651-1366 px, not a phone held sideways): every control in the panel is a 44 px target; desktops keep their density. */
 @media(pointer:coarse) and (min-width:651px) and (max-width:1366px) and (min-height:501px){.session-sidebar :global(:is(button,a[href],select,input,summary)){min-height:44px}.collapse,.tool,.row-actions,.pin,.fold,.show-more,:global(.session-sidebar .machine-new),:global(.session-sidebar .machine-more){min-width:44px}.link,footer>a{display:inline-flex;align-items:center}.session-context button,.session-context a{min-height:44px;box-sizing:border-box}.session-context a{display:flex;align-items:center}.colours{flex-wrap:wrap}.colours button{width:44px;height:44px}.session-sidebar:not(.drawer) .panel-scroll{padding-right:36px}.session-sidebar:not(.drawer) :is(.projects,footer){margin-right:-36px;padding-right:36px}.session-group h2:has(>.fold[aria-expanded=true])>small{display:none}}
 /* Touch screens need 44 px tools; five of them plus the title do not fit a tablet's 240 px panel on one row, so the
    title keeps its row and the tools share the next, all still inside the panel so the separator never covers one. */
 @media(pointer:coarse){.panel-head{flex-wrap:wrap;padding:6px 8px 6px 16px;row-gap:4px}.header-actions{flex:1 1 100%;justify-content:flex-end;gap:0}.tool,.pin{width:44px;height:44px;min-width:44px;min-height:44px;padding:0}.pin{justify-content:center}.pin-label{display:none}.find-row{padding:0 8px 8px 16px}}
 /* A group's header is one line at any panel width: the name shortens with an ellipsis, and its count and buttons stay
    level with it. */
 /* So is the list's own header. In a narrow panel the number finished gives way, and the total to the number that need you. */
 header .fold{flex-wrap:nowrap;white-space:nowrap}
 .panel-head{container-type:inline-size}
 @container (max-width:300px){header .finished,header .fold:has(.need-badge) small{display:none}}
 .session-group h2>.fold{flex:1 1 0;flex-wrap:nowrap;gap:4px}.session-group h2 .fold-title{margin-left:4px}
 .fold-title{min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
 /* A drawer is the whole job while it is open: wide enough to read a session's name, over a scrim that closes it. */
 .session-sidebar.drawer{width:min(calc(100% - 48px),max(var(--sidebar-width),360px))}
 .control-mark{display:flex;justify-self:start;min-width:0;max-width:100%}
 .factory-mark{justify-self:start;font-size:14px;font-weight:600;line-height:1.5;color:var(--accent-text);border:1px solid var(--accent);border-radius:5px;padding:0 5px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis;max-width:100%}
</style>
