// Phone terminal layout: compact chrome, the keyboard focus layout, the font default,
// and the size sent to the host (floor, debounce, repaint on return). Desktop and
// tablet keep their layout. The on-screen keyboard is simulated: the visual viewport
// is replaced so its height can shrink while the layout viewport stays (Android's
// default), or the layout viewport itself shrinks (interactive-widget=resizes-content).
import { chromium, expect } from '@playwright/test'
const base=process.env.REET_UI_URL||'http://127.0.0.1:4173'
const browser=await chromium.launch({headless:true,executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH||'/usr/bin/chromium',args:['--no-sandbox']})
const now=Date.now(),agentA='connector-laptop000000001',sessionA='session-build00000000001'
const sessions=[{id:sessionA,agentId:agentA,title:'Agent session',state:'running',createdAt:now,updatedAt:now,exitCode:null}]
const machines=[{agentId:agentA,host:'dev-laptop',ready:true,serverEnabled:true,capabilities:{osUser:'developer',terminalEnabled:true,terminalControl:true,readiness:'ready'}}]
// A full-screen app that repaints every row for the size it was given, with its input on the last row.
const app=(cols,rows)=>{let out='\x1b[?1049h\x1b[2J'
 for(let row=1;row<=rows;row++)out+=`\x1b[${row};1H`+(row===1?`agent ${cols}x${rows}`:row===rows?'> ask anything':`row ${row}`).slice(0,cols)
 return Buffer.from(out)}

// `focus` leaves the phone's focus mode as a first visit finds it (on); the sections about the full session chrome turn it off,
// as Exit focus would.
async function open({width,height,touch,query='',layout=null,motion='no-preference',screen=null,mouse=false,focus=false,slowFrames=0}){
 const context=await browser.newContext({viewport:{width,height},hasTouch:touch,isMobile:touch,reducedMotion:motion,...(screen?{screen}:{})})
 const page=await context.newPage(),errors=[],tickets=[],frames=[],inputs=[]
 // A saved sessions-panel layout, as a wider screen would have left it.
 if(layout)await page.addInitScript(value=>{if(!sessionStorage.getItem('seeded')){sessionStorage.setItem('seeded','1');localStorage.setItem('reet-terminal-layout:1',value)}},JSON.stringify(layout))
 if(!focus)await page.addInitScript(()=>{if(localStorage.getItem('reet-terminal-layout:1:context:focus')===null)localStorage.setItem('reet-terminal-layout:1:context:focus','0')})
 // Every animation frame the page asks for comes this much later, as on a busy phone.
 if(slowFrames)await page.addInitScript(ms=>{const frame=requestAnimationFrame.bind(window);window.requestAnimationFrame=run=>frame(()=>setTimeout(()=>frame(run),ms))},slowFrames)
 let sockets=0
 page.on('pageerror',error=>errors.push(error.message))
 await page.addInitScript(()=>{
  // A visual viewport whose height a test can shrink, as an on-screen keyboard does.
  const events=new EventTarget(),real=window.visualViewport
  let height=null,hidden=false
  const visual={get width(){return innerWidth},get height(){return height??innerHeight},offsetTop:0,offsetLeft:0,pageTop:0,pageLeft:0,scale:1,
   addEventListener:(...args)=>{events.addEventListener(...args);real?.addEventListener(...args)},removeEventListener:(...args)=>{events.removeEventListener(...args);real?.removeEventListener(...args)}}
  Object.defineProperty(window,'visualViewport',{configurable:true,get:()=>visual})
  window.__keyboard=value=>{height=value;events.dispatchEvent(new Event('resize'))}
  Object.defineProperty(document,'visibilityState',{configurable:true,get:()=>hidden?'hidden':'visible'})
  Object.defineProperty(document,'hidden',{configurable:true,get:()=>hidden})
  window.__visibility=value=>{hidden=value;document.dispatchEvent(new Event('visibilitychange'))}
  // Lets a test pretend time passed, for the repaint-on-return gate and cooldown.
  const realNow=performance.now.bind(performance);let skew=0
  performance.now=()=>realNow()+skew;window.__advance=ms=>{skew+=ms}
 })
 await page.route('**/api/**',async route=>{
  const request=route.request(),path=new URL(request.url()).pathname
  let data={}
  if(path==='/api/v2/auth/status')data={mode:'accounts',user:{id:1,name:'Phone tester',email:'phone@example.test',role:'owner'}}
  else if(path==='/api/v2/profile')data={profile:{theme:'light',shelfView:'list',cardsExpanded:false}}
  else if(path==='/api/v2/notifications/count')data={unread:0}
  else if(path==='/api/version')data={version:'fixture',commit:'fixture'}
  else if(path==='/api/v2/machines/health')data={serverNow:Date.now(),machines:[],history:[]}
  else if(path==='/api/v2/terminal/machines')data={machines}
  else if(path==='/api/v2/terminal/status')data={available:true,configured:true,reason:''}
  else if(path==='/api/v2/terminal/sessions'){if(request.method()!=='GET')return route.fulfill({status:400,json:{error:'No implicit creation permitted'}});data={sessions}}
  else if(path.endsWith('/history'))return route.fulfill({body:Array.from({length:400},(_,i)=>`saved output ${i}`).join('\n')})
  else if(path.endsWith('/attachments')){tickets.push(request.postDataJSON());data={ticket:'fixture-ticket00000000000'}}
  else if(path==='/api/skills')data={skills:[],counts:{all:0,liked:0,active:0,archived:0}}
  else if(path==='/api/environments')data={environments:[],machines:[]}
  else if(path==='/api/tags')data={tags:[]}
  else if(path==='/api/v2/lists')data={lists:[],linkEnabled:false}
  else if(path==='/api/v2/sync')data={environments:[],machines:[],targets:[],agents:[],jobs:[]}
  else return route.fulfill({status:404,json:{error:`Unmocked ${path}`}})
  await route.fulfill({json:data})
 })
 await page.routeWebSocket('**/api/v2/terminal/socket',socket=>{
  sockets++
  socket.onMessage(message=>{
   if(typeof message!=='string'){inputs.push(message.toString());return}
   const data=JSON.parse(message)
   if(data.ticket){const ticket=tickets.at(-1);socket.send('{"type":"ready"}');socket.send(app(ticket.cols,ticket.rows));if(mouse)socket.send(Buffer.from('\x1b[?1000h\x1b[?1006h'))}
   else if(data.type==='resize'){frames.push({cols:data.cols,rows:data.rows});socket.send(app(data.cols,data.rows))}
  })
 })
 await page.goto(`${base}/sessions?agent=${agentA}&session=${sessionA}${query}`)
 const pane=page.locator('.pane')
 await expect(pane).toHaveAttribute('data-connection-state','live')
 return {context,page,errors,tickets,frames,pane,inputs,sockets:()=>sockets}
}
const box=async(page,selector)=>page.evaluate(selector=>{const element=document.querySelector(selector);if(!element||!element.getClientRects().length)return null;const r=element.getBoundingClientRect();return {top:r.top,bottom:r.bottom,height:r.height}},selector)
// Every shown control matching the selector is at least `min` px wide and tall (and there is at least one).
async function targetsAtLeast(page,selector,min,what){
 const shown=await page.locator(selector).evaluateAll(els=>els.filter(e=>e.getClientRects().length).map(e=>{const r=e.getBoundingClientRect();return {name:(e.getAttribute('aria-label')||e.textContent).trim().slice(0,24),w:Math.round(r.width),h:Math.round(r.height)}}))
 expect(shown.length,`${what}: ${selector} is shown`).toBeGreaterThan(0)
 expect(shown.filter(t=>t.w<min||t.h<min),`${what}: ${selector} under ${min} px`).toEqual([])
}
// The layout has settled: at least the 150 ms send debounce plus a margin has passed, the terminal's drawn grid (rows and
// width) has stayed the same over 3 animation frames spanning at least 200 ms, and no size has been sent for 300 ms. A loaded
// machine only makes it take longer (bounded at 8 s), never read a size mid-change.
async function settle(page,frames){
 await page.waitForTimeout(450)
 const deadline=Date.now()+8000
 for(;;){
  const sent=frames?frames.length:0
  const steady=await page.evaluate(()=>new Promise(done=>{const read=()=>{const s=document.querySelector('.xterm-screen');return `${document.querySelectorAll('.xterm-rows>div').length}x${s?Math.round(s.getBoundingClientRect().width):0}`};let last=read(),same=0;const start=performance.now();const tick=()=>{const now=read();same=now===last?same+1:0;last=now;if(same>=3&&performance.now()-start>=200)return done(true);if(performance.now()-start>2000)return done(false);requestAnimationFrame(tick)};requestAnimationFrame(tick)}))
  await page.waitForTimeout(300)
  if((steady&&(!frames||frames.length===sent))||Date.now()>deadline)return
 }
}
// Rows the host was last told, once the layout has settled.
async function settledSize(page,frames,tickets){await settle(page,frames);return frames.at(-1)||tickets.at(-1)}
// Whole rows the screen shows: its height over the rendered row height.
const visibleRows=page=>page.evaluate(()=>{const screen=document.querySelector('.screen'),rows=document.querySelectorAll('.xterm-rows>div').length,grid=document.querySelector('.xterm-screen').getBoundingClientRect().height;return Math.floor(screen.clientHeight/(grid/rows)+0.01)})
const viewportMeta=page=>page.locator('meta[name="viewport"]').getAttribute('content')

try{
 // Scrolling survives a reattach on desktop, phones and tablets.
 for(const size of [{width:1360,height:900,touch:false},{width:390,height:844,touch:true},{width:844,height:390,touch:true},{width:820,height:1180,touch:true}]){
  const f=await open({...size,mouse:true}),p=f.page
  const earlier=p.getByRole('button',{name:'Earlier output',exact:true})
  // A phone's terminal has its own row of tools, with this one in reach. Elsewhere it is in the session's menu.
  const own=size.width<=650||size.height<=500
  if(own){
   const button=await earlier.boundingBox(),tools=await p.locator('.terminal-toolbar').boundingBox()
   expect(button.x+button.width).toBeLessThanOrEqual(tools.x+tools.width)
  }
  // Presses the tool, having read which of the two it will do.
  const toggle=async open=>{
   if(!own)await p.getByRole('button',{name:'Session actions',exact:true}).click()
   await expect(earlier).toHaveAttribute('aria-pressed',String(open));await earlier.click()
  }
  const grid=p.locator('.xterm-screen')
  const wheelInputs=()=>f.inputs.join('').match(/\x1b\[<6[45];/g)?.length||0
  const swipe=async(points=1,horizontal=false)=>{
   const b=await grid.boundingBox(),cdp=await f.context.newCDPSession(p)
   const x=b.x+b.width/2,y=b.y+b.height/3
   const touches=offset=>Array.from({length:points},(_,i)=>({x:x+i*30+(horizontal?offset:0),y:y+(horizontal?0:offset),id:i+1}))
   await cdp.send('Input.dispatchTouchEvent',{type:'touchStart',touchPoints:touches(0)})
   for(const offset of [16,40,70])await cdp.send('Input.dispatchTouchEvent',{type:'touchMove',touchPoints:touches(offset)})
   await cdp.send('Input.dispatchTouchEvent',{type:'touchEnd',touchPoints:[]})
   await cdp.detach()
  }
  if(size.touch){
   await swipe();await expect.poll(wheelInputs).toBeGreaterThan(0)
   const count=wheelInputs()
   await swipe(1,true);await swipe(2)
   expect(wheelInputs()).toBe(count)
  }else{
   await grid.hover();await p.mouse.wheel(0,-120)
   await expect.poll(wheelInputs).toBeGreaterThan(0)
   expect(f.inputs.join('')).not.toMatch(/\x1b\[[AB]/)
  }
  await expect(p.getByRole('region',{name:'Earlier terminal output',exact:true})).toHaveCount(0)
  await toggle(false)
  const output=p.getByRole('region',{name:'Scrollable terminal output',exact:true})
  await expect(output).toContainText('saved output 399')
  const before=f.inputs.length
  await output.focus();await output.press('PageUp')
  expect(f.inputs.length).toBe(before)
  expect(await output.evaluate(e=>e.scrollHeight>e.clientHeight)).toBe(true)
  expect(await p.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true)
  // The Earlier output control toggles on a phone too: a second press returns the live screen, a third opens it again.
  await toggle(true)
  await expect(p.getByRole('region',{name:'Earlier terminal output',exact:true})).toHaveCount(0)
  await toggle(false)
  await expect(output).toContainText('saved output 399')
  await toggle(true)
  await expect(p.getByRole('region',{name:'Earlier terminal output',exact:true})).toHaveCount(0)
  await p.reload();await expect(f.pane).toHaveAttribute('data-connection-state','live')
  expect(f.sockets()).toBe(2)
  await toggle(false)
  await expect(output).toContainText('saved output 0')
  await toggle(true)
  await expect(p.getByRole('region',{name:'Earlier terminal output',exact:true})).toHaveCount(0)
  expect(f.errors).toEqual([])
  await f.context.close()
 }
 // Old connectors fall back to history without sending cursor keys to a prompt.
 const fallback=await open({width:390,height:844,touch:true})
 await fallback.page.locator('.xterm-screen').dispatchEvent('wheel',{deltaY:-100,bubbles:true,cancelable:true})
 await expect(fallback.page.getByRole('region',{name:'Scrollable terminal output',exact:true})).toContainText('saved output 399')
 expect(fallback.inputs).toEqual([])
 await fallback.context.close()

 // ── Phone: 390×844, touch ────────────────────────────────────────────────
 const phone=await open({width:390,height:844,touch:true})
 const {page,frames,tickets,pane}=phone
 // Font default: 11 px with nothing stored, so the agent gets about 54 columns, not 41.
 expect(await page.evaluate(()=>localStorage.getItem('reet-terminal-font'))).toBeNull()
 await expect(page.locator('.xterm-rows')).toHaveCSS('font-size','11px')
 expect(tickets[0].cols).toBeGreaterThanOrEqual(50)
 // The first attach is not nudged: tmux repaints its grid on attach.
 await settle(page,frames);expect(frames.filter(frame=>frame.rows<tickets[0].rows)).toEqual([])
 // Nor is it sized before the layout has settled: with frames late, the ticket still has the settled size and nothing
 // follows it. The height leaves the screen one pixel short of another row, so a layout read too early gains that row.
 const spare=await page.evaluate(()=>{const grid=document.querySelector('.xterm-screen').getBoundingClientRect().height,row=grid/document.querySelectorAll('.xterm-rows>div').length;return document.querySelector('.screen').clientHeight%row})
 const late=await open({width:390,height:844-Math.ceil(spare)-1,touch:true,slowFrames:100})
 await settle(late.page,late.frames);expect(late.frames).toEqual([]);expect(late.tickets[0].rows).toBe(tickets[0].rows-1)
 expect(late.errors).toEqual([]);await late.context.close()
 // In the light theme nothing under the last row is painted black: xterm's own sheet colours its viewport layer, which
 // showed as a dark band where the screen is not a whole number of rows tall.
 expect(await page.locator('.xterm-viewport').evaluate(el=>getComputedStyle(el).backgroundColor)).toBe('rgba(0, 0, 0, 0)')
 // Compact one-line chrome: each row is one 44 px target plus its border (at most 46), and every toolbar, key and header control is 44 × 44 px or larger.
 for(const selector of ['.pane>header','.terminal-toolbar','.mobile-keys'])expect((await box(page,selector)).height).toBeLessThanOrEqual(46)
 for(const control of await page.locator('.terminal-toolbar button,.mobile-keys button').all()){const size=await control.boundingBox();expect(size.height).toBeGreaterThanOrEqual(44);expect(size.width).toBeGreaterThanOrEqual(44)}
 for(const control of await page.locator('.pane>header .controls>button,.session-menu>summary').all())expect((await control.boundingBox()).height).toBeGreaterThanOrEqual(44)
 // The footer and the Manage menu are 44 × 44 px targets too.
 await targetsAtLeast(page,'.pane>footer button',44,'390 portrait')
 await page.locator('.session-menu>summary').click()
 await targetsAtLeast(page,'.session-menu button',44,'390 portrait')
 await page.locator('.session-menu>summary').click()
 // Only the terminal workspace asks the browser to resize the page for the keyboard.
 expect(await viewportMeta(page)).toBe('width=device-width, initial-scale=1.0, viewport-fit=cover, interactive-widget=resizes-content')
 await expect(page.locator('.pane>header')).toContainText('developer@dev-laptop')
 // Clipped rows say so with a fade, and scroll by touch or keyboard.
 const toolbar=page.locator('.terminal-toolbar'),keys=page.locator('.mobile-keys')
 for(const row of [toolbar,keys]){
  expect(await row.evaluate(e=>e.scrollWidth>e.clientWidth)).toBe(true)
  await expect(row).toHaveClass(/more-end/);await expect(row).not.toHaveClass(/more-start/)
  await expect(row).toHaveCSS('overflow-x','auto')
  expect(await row.evaluate(e=>getComputedStyle(e).maskImage)).toContain('linear-gradient')
 }
 await keys.focus();await page.keyboard.press('ArrowRight')
 await expect.poll(()=>keys.evaluate(e=>e.scrollLeft)).toBeGreaterThan(0)
 await expect(keys).toHaveClass(/more-start/)
 await keys.evaluate(e=>e.scrollTo({left:e.scrollWidth}))
 await expect(keys).not.toHaveClass(/more-end/)
 await toolbar.evaluate(e=>e.scrollTo({left:e.scrollWidth}))
 await expect(toolbar).toHaveClass(/more-start/);await expect(toolbar).not.toHaveClass(/more-end/)
 await toolbar.evaluate(e=>e.scrollTo({left:0}))
 // The arrows and the second row's button do not scroll with the row: on a phone they are in view from the start.
 for(const name of ['Send Left arrow','Send Up arrow','Send Down arrow','Send Right arrow','More terminal keys']){
  const b=await page.getByRole('button',{name,exact:true}).boundingBox()
  expect(b.x,name).toBeGreaterThanOrEqual(0);expect(b.x+b.width,name).toBeLessThanOrEqual(390)
  expect(await page.getByRole('button',{name,exact:true}).evaluate(e=>!!e.closest('.key-fixed')),name).toBe(true)
 }
 // The row leads with Esc, Tab and the modifiers.
 expect(await keys.locator('button').evaluateAll(els=>els.slice(0,5).map(e=>e.textContent.trim()))).toEqual(['Esc','Tab','Ctrl','Alt','Shift'])
 const lastInput=()=>phone.inputs.at(-1)
 const mod=name=>page.locator(`.key-modifier:text-is("${name}")`)
 const arrow=name=>page.getByRole('button',{name:`Send ${name} arrow`,exact:true})
 // One tap puts a modifier on for the next key only, which it joins as xterm sends it (Ctrl with Up is CSI 1;5A).
 await page.getByRole('button',{name:'Ctrl for the next key',exact:true}).click()
 await expect(mod('Ctrl')).toHaveAttribute('data-modifier','next');await expect(mod('Ctrl')).toHaveAttribute('aria-pressed','true')
 await arrow('Up').click();await expect.poll(lastInput).toBe('\x1b[1;5A')
 await expect(mod('Ctrl')).toHaveAttribute('data-modifier','off');await expect(mod('Ctrl')).toHaveAttribute('aria-pressed','false')
 await arrow('Up').click();await expect.poll(lastInput).toBe('\x1b[A')
 // A second tap locks it: every key carries it until a third tap lets go.
 await page.getByRole('button',{name:'Ctrl for the next key',exact:true}).click()
 await page.getByRole('button',{name:'Ctrl on for the next key',exact:true}).click()
 await expect(page.getByRole('button',{name:'Ctrl locked',exact:true})).toHaveAttribute('data-modifier','locked')
 await arrow('Right').click();await expect.poll(lastInput).toBe('\x1b[1;5C')
 await arrow('Left').click();await expect.poll(lastInput).toBe('\x1b[1;5D')
 // Two modifiers join one key: one, plus Shift's 1 and Ctrl's 4, is 6. Shift was on for that key only.
 await keys.evaluate(e=>e.scrollTo({left:e.scrollWidth}))
 await page.getByRole('button',{name:'Shift for the next key',exact:true}).click()
 await arrow('Right').click();await expect.poll(lastInput).toBe('\x1b[1;6C')
 await arrow('Right').click();await expect.poll(lastInput).toBe('\x1b[1;5C')
 // A locked modifier joins what the phone's own keyboard types as well.
 await page.locator('.xterm-helper-textarea').focus();await page.keyboard.type('l')
 await expect.poll(lastInput).toBe('\x0c')
 await expect(mod('Ctrl')).toHaveAttribute('data-modifier','locked')
 // A modifier that is on can be read, under the pointer or not: its label is not the colour of its fill.
 await page.mouse.move(5,5)
 const paint=await mod('Ctrl').evaluate(e=>{const c=getComputedStyle(e);return {ink:c.color,fill:c.backgroundColor}})
 expect(paint.ink).not.toBe(paint.fill)
 await keys.evaluate(e=>e.scrollTo({left:0}))
 await page.getByRole('button',{name:'Ctrl locked',exact:true}).click()
 await expect(mod('Ctrl')).toHaveAttribute('data-modifier','off')
 await arrow('Right').click();await expect.poll(lastInput).toBe('\x1b[C')
 // A held arrow repeats after a pause, as a keyboard's does, and stops when it is let go.
 const holdKey=async(locator,ms)=>{const b=await locator.boundingBox();await page.mouse.move(b.x+b.width/2,b.y+b.height/2);await page.mouse.down();await page.waitForTimeout(ms);await page.mouse.up()}
 let sentBefore=phone.inputs.length
 await holdKey(arrow('Down'),800)
 let sent=phone.inputs.slice(sentBefore)
 expect(sent.length).toBeGreaterThanOrEqual(3);expect(new Set(sent)).toEqual(new Set(['\x1b[B']))
 sentBefore=phone.inputs.length;await page.waitForTimeout(300)
 expect(phone.inputs.length).toBe(sentBefore)
 // A tap is one key, and a quick press that is let go before the pause is one key too.
 await arrow('Down').click();await expect.poll(()=>phone.inputs.length).toBe(sentBefore+1)
 await holdKey(arrow('Down'),120);await page.waitForTimeout(500)
 expect(phone.inputs.length).toBe(sentBefore+2)
 // A key that acts once never repeats, however long it is held.
 sentBefore=phone.inputs.length
 await holdKey(page.getByRole('button',{name:'Send Esc',exact:true}),800)
 // The key is sent on release, and reaches the socket after the release returns: wait for it, then for any repeat.
 await expect.poll(()=>phone.inputs.length).toBe(sentBefore+1);await page.waitForTimeout(300)
 expect(phone.inputs.slice(sentBefore)).toEqual(['\x1b'])
 // The second row holds every other key, one group at a time, and sends the exact bytes a shell expects. It is a row
 // of its own above the first: the first row does not move, and the screen gives the new row its height.
 await settle(page,frames)
 const firstRowTop=(await keys.boundingBox()).y,screenBottom=async()=>{const b=await page.locator('.screen-frame').boundingBox();return b.y+b.height}
 const bottomBefore=await screenBottom()
 await page.getByRole('button',{name:'More terminal keys',exact:true}).click()
 const more=page.getByRole('group',{name:'More terminal keys',exact:true})
 await expect(more).toBeVisible()
 const moreBox=await more.boundingBox()
 expect(moreBox.height).toBeLessThanOrEqual(46)
 expect((await keys.boundingBox()).y).toBe(firstRowTop)
 expect(moreBox.y+moreBox.height).toBeLessThanOrEqual(firstRowTop+1)
 // The screen gives up the row's height and the line between the two rows, and no more.
 const given=Math.round(bottomBefore-await screenBottom())
 expect(given).toBeGreaterThanOrEqual(Math.round(moreBox.height));expect(given).toBeLessThanOrEqual(Math.round(moreBox.height)+1)
 const group=name=>more.getByRole('group',{name:'Key groups',exact:true}).getByRole('button',{name,exact:true})
 await expect(group('Editing and navigation')).toHaveAttribute('aria-pressed','true')
 await more.getByRole('button',{name:'Send Page Down',exact:true}).click();await expect.poll(lastInput).toBe('\x1b[6~')
 await more.getByRole('button',{name:'Send Enter',exact:true}).click();await expect.poll(lastInput).toBe('\r')
 await group('Ctrl combinations').click()
 await more.getByRole('button',{name:'Send Ctrl+L',exact:true}).click();await expect.poll(lastInput).toBe('\x0c')
 await group('Function keys').click()
 await more.getByRole('button',{name:'Send F5',exact:true}).click();await expect.poll(lastInput).toBe('\x1b[15~')
 await group('Symbols').click()
 await more.getByRole('button',{name:'Send {',exact:true}).click();await expect.poll(lastInput).toBe('{')
 // The groups stay beside the keys as the keys scroll, and a long group says there is more with the same fade.
 const groupKeys=more.getByRole('group',{name:'Symbols keys',exact:true})
 await expect(groupKeys).toHaveClass(/more-end/)
 await groupKeys.evaluate(e=>e.scrollTo({left:e.scrollWidth}))
 await expect(group('Symbols')).toBeInViewport()
 // No cap is clipped, in either row, and every key is at least 40 × 40 px.
 expect(await page.locator('.key-tray button').evaluateAll(els=>els.filter(e=>e.scrollWidth>e.clientWidth+1).map(e=>e.textContent.trim()))).toEqual([])
 for(const control of await page.locator('.key-tray button').all()){const size=await control.boundingBox();expect(size.height).toBeGreaterThanOrEqual(40);expect(size.width).toBeGreaterThanOrEqual(40)}
 // The row and its group are remembered in this browser.
 expect(await page.evaluate(()=>[localStorage.getItem('reet-terminal-keys-open'),localStorage.getItem('reet-terminal-keys-group')])).toEqual(['1','symbols'])
 await page.getByRole('button',{name:'Hide extra keys',exact:true}).click()
 await expect(more).toHaveCount(0)
 expect(await page.evaluate(()=>localStorage.getItem('reet-terminal-keys-open'))).toBe('0')
 expect(Math.round(await screenBottom())).toBe(Math.round(bottomBefore))
 // The Alt+Shift+M advice is for hardware keyboards; it is not shown on touch screens.
 await page.getByRole('button',{name:'Maximise',exact:true}).click()
 await expect(pane).toHaveClass(/maximised/)
 await expect(page.locator('.maximise-hint')).toHaveCount(1)
 await expect(page.locator('.maximise-hint')).toBeHidden()
 await expect(page.locator('.terminal-toolbar').getByRole('button',{name:'Show sessions',exact:true})).toBeVisible()
 await page.getByRole('button',{name:'Restore size',exact:true}).click()
 await settle(page,frames)

 // A shrinking viewport without focus in the terminal (another field, split screen) keeps the layout.
 const keyboardTop=Math.round(844*.55)
 await page.evaluate(()=>document.activeElement instanceof HTMLElement&&document.activeElement.blur())
 await page.evaluate(height=>window.__keyboard(height),keyboardTop)
 await settle(page,frames)
 await expect(page.locator('.site-header')).toBeVisible()
 await expect(page.locator('.workspace-toolbar')).toBeVisible()
 await page.evaluate(()=>window.__keyboard(null))
 await settle(page,frames)
 // Keyboard open while typing in the terminal: header and workspace toolbar step aside.
 await page.getByRole('button',{name:'Focus terminal',exact:true}).click()
 await expect(page.locator('.xterm-helper-textarea')).toBeFocused()
 const beforeKeyboard=frames.length
 // A keyboard animates in: many viewport heights in quick succession, then one size is sent.
 for(let step=1;step<=10;step++){await page.evaluate(height=>window.__keyboard(height),Math.round(844-(844-keyboardTop)*step/10));await page.waitForTimeout(16)}
 await expect(page.locator('.site-header')).toBeHidden()
 await expect(page.locator('.workspace-toolbar')).toBeHidden()
 await expect(page.locator('.pane>footer')).toBeHidden()
 await expect(page.locator('.terminal-toolbar').getByRole('button',{name:'Show sessions',exact:true})).toBeVisible()
 const typing=await settledSize(page,frames,tickets)
 console.log(`Keyboard open: ${frames.length-beforeKeyboard} resize frame(s), ${typing.cols}x${typing.rows}`)
 expect(frames.length-beforeKeyboard).toBe(1)
 expect(typing.rows).toBeGreaterThanOrEqual(15)
 let paneBox=await box(page,'.pane')
 expect(paneBox.bottom).toBeLessThanOrEqual(keyboardTop+1)
 expect(paneBox.bottom).toBeGreaterThanOrEqual(keyboardTop-10)
 // The same viewport again sends nothing.
 for(let i=0;i<3;i++)await page.evaluate(height=>window.__keyboard(height),keyboardTop)
 await settle(page,frames);expect(frames.length-beforeKeyboard).toBe(1)
 // Keyboard closed: the layout comes back.
 await page.evaluate(()=>window.__keyboard(null))
 await expect(page.locator('.site-header')).toBeVisible()
 await expect(page.locator('.workspace-toolbar')).toBeVisible()
 await expect(page.locator('.pane>footer')).toBeVisible()

 // Maximised with the keyboard open: at least 15 rows and no band above the keyboard.
 await page.getByRole('button',{name:'Maximise',exact:true}).click()
 await page.getByRole('button',{name:'Focus terminal',exact:true}).click()
 await page.evaluate(height=>window.__keyboard(height),keyboardTop)
 const maximised=await settledSize(page,frames,tickets)
 console.log(`Maximised, keyboard open: ${maximised.cols}x${maximised.rows}`)
 expect(maximised.rows).toBeGreaterThanOrEqual(15)
 paneBox=await box(page,'.pane')
 expect(Math.abs(paneBox.bottom-keyboardTop)).toBeLessThanOrEqual(2)
 const screenBox=await box(page,'.screen'),rendered=await box(page,'.xterm-screen')
 expect(rendered.bottom).toBeLessThanOrEqual(screenBox.bottom+1)
 await expect(page.locator('.terminal-toolbar').getByRole('button',{name:'Show sessions',exact:true})).toBeVisible()
 // The page resized for the keyboard (resizes-content) but the visual viewport under-reports
 // by a hidden bottom toolbar's height: the page height wins, so no blank band.
 await page.evaluate(()=>window.__keyboard(null))
 await page.setViewportSize({width:390,height:keyboardTop})
 await page.evaluate(height=>window.__keyboard(height),keyboardTop-91)
 await settle(page,frames)
 paneBox=await box(page,'.pane')
 console.log(`Under-reported visual viewport: pane bottom ${Math.round(paneBox.bottom)} of ${keyboardTop}`)
 expect(Math.abs(paneBox.bottom-keyboardTop)).toBeLessThanOrEqual(2)
 await page.evaluate(()=>window.__keyboard(null))
 await page.setViewportSize({width:390,height:844})
 await page.getByRole('button',{name:'Restore size',exact:true}).click()
 await expect(page.locator('.site-header')).toBeVisible()

 // Floor: a very short screen never tells the host fewer than 8 rows, and the last row stays visible.
 await page.evaluate(()=>document.activeElement instanceof HTMLElement&&document.activeElement.blur())
 const beforeFloor=frames.length
 await page.setViewportSize({width:390,height:330})
 const floored=await settledSize(page,frames,tickets)
 console.log(`Short screen: ${floored.cols}x${floored.rows}`)
 expect(frames.length).toBeGreaterThan(beforeFloor)
 expect(floored.rows).toBe(8)
 expect(frames.every(frame=>frame.rows>=8&&frame.cols>=20)).toBe(true)
 await expect(page.locator('.xterm-accessibility-tree [role=listitem]').last()).toContainText('> ask anything')
 await expect.poll(async()=>{const screen=await box(page,'.screen'),grid=await box(page,'.xterm-screen');return Math.round(grid.bottom-screen.bottom)}).toBeLessThanOrEqual(1)
 // A repaint nudge at the floor goes one row taller, never below 8.
 const beforeFloorReturn=frames.length
 await page.evaluate(()=>window.__visibility(true));await page.evaluate(()=>window.__visibility(false))
 await settle(page,frames)
 expect(frames.slice(beforeFloorReturn)).toEqual([{cols:floored.cols,rows:9},{cols:floored.cols,rows:8}])
 await page.setViewportSize({width:390,height:844})
 const settled=await settledSize(page,frames,tickets)
 await page.evaluate(()=>window.__advance(6000))

 // Returning to the page repaints once: one row shorter, then the real size, on the same socket.
 const beforeReturn=frames.length,socketsBefore=phone.sockets()
 await page.evaluate(()=>window.__visibility(true))
 await page.evaluate(()=>window.__visibility(false))
 await settle(page,frames)
 expect(frames.slice(beforeReturn)).toEqual([{cols:settled.cols,rows:settled.rows-1},{cols:settled.cols,rows:settled.rows}])
 expect(phone.sockets()).toBe(socketsBefore)
 // Not again within 5 s.
 const beforeCooldown=frames.length
 await page.evaluate(()=>window.__visibility(true));await page.evaluate(()=>window.__visibility(false))
 await settle(page,frames);expect(frames.length).toBe(beforeCooldown)
 // A reattach repaints once too.
 await page.getByRole('button',{name:'Disconnect',exact:true}).click()
 await page.getByRole('button',{name:'Reconnect',exact:true}).click()
 await expect(pane).toHaveAttribute('data-connection-state','live')
 const beforeReattach=tickets.length
 await settle(page,frames)
 expect(tickets.length).toBe(beforeReattach)
 const reattached=tickets.at(-1)
 // The ticket carries the size at Reconnect (the disconnected notice took a few rows); the nudge ends on the fitted size.
 expect(frames.slice(-2)).toEqual([{cols:reattached.cols,rows:reattached.rows-1},{cols:settled.cols,rows:settled.rows}])
 // A stored font size still wins on a phone.
 await page.evaluate(()=>localStorage.setItem('reet-terminal-font','16'))
 await page.reload();await expect(pane).toHaveAttribute('data-connection-state','live')
 await expect(page.locator('.xterm-rows')).toHaveCSS('font-size','16px')
 expect(phone.errors).toEqual([])
 // Other pages keep the default viewport meta, so their fixed bars and dialogs are unaffected.
 for(const path of ['/','/hosting','/machines']){await page.goto(`${base}${path}`);expect(await viewportMeta(page)).toBe('width=device-width, initial-scale=1.0, viewport-fit=cover')}
 await phone.context.close()

 // ── The opt-in viewport readout for checking a real phone ───────────────
 const debug=await open({width:390,height:844,touch:true,query:'&viewport-debug=1'})
 const readout=debug.page.locator('.viewport-debug')
 await expect(readout).toContainText('innerHeight 844')
 await expect(readout).toContainText('keyboard closed')
 // The sideways reading: the layout and visual widths, the page scale, and the viewport meta the workspace set.
 await expect(readout).toContainText('innerWidth 390 · visualViewport.width 390 · scale 1')
 await expect(readout).toContainText('scrollWidth 390')
 await expect(readout).toContainText('interactive-widget=resizes-content')
 await expect(readout).toHaveCSS('pointer-events','none')
 await debug.page.getByRole('button',{name:'Focus terminal',exact:true}).click()
 await debug.page.evaluate(height=>window.__keyboard(height),keyboardTop)
 await expect(readout).toContainText(`visualViewport.height ${keyboardTop}`)
 await expect(readout).toContainText(`used height ${keyboardTop}`)
 await expect(readout).toContainText('keyboard open')
 await expect(debug.page.locator('.xterm-helper-textarea')).toBeFocused()
 expect(await debug.page.evaluate(()=>JSON.stringify({...localStorage}))).not.toContain('viewport')
 expect(debug.errors).toEqual([])
 await debug.context.close()
 const plain=await open({width:390,height:844,touch:true})
 await expect(plain.page.locator('.viewport-debug')).toHaveCount(0)
 await plain.context.close()

 // ── Phones held sideways: tools and keys share a row, the screen keeps the rows ──
 for(const [width,height,motion] of [[844,390,'reduce'],[915,412,'no-preference']]){
  const side=await open({width,height,touch:true,motion,layout:{open:true,mode:'mini',width:320,pinned:true}})
  const p=side.page
  // A phone held sideways keeps the drawer, even with a pinned mini layout saved: no rail, no separator, closed on arrival.
  const drawer=p.locator('aside#terminal-sessions.session-sidebar')
  await expect(p.getByRole('complementary',{name:'Session rail'})).toHaveCount(0);await expect(drawer).toHaveCount(0)
  await p.locator('.terminal-toolbar').getByRole('button',{name:'Show sessions',exact:true}).click()
  await expect(drawer).toBeVisible();expect(await drawer.evaluate(e=>getComputedStyle(e).position)).toBe('absolute')
  await expect(p.getByRole('separator')).toHaveCount(0);await expect(drawer.getByRole('button',{name:'Keep open'})).toHaveCount(0)
  // The drawer slides in, unless the person asked for reduced motion.
  const animation=await drawer.evaluate(e=>getComputedStyle(e).animationName)
  if(motion==='reduce')expect(animation).toBe('none');else expect(animation).toContain('drawer-in')
  await drawer.getByRole('button',{name:'Close session navigation',exact:true}).click();await expect(drawer).toHaveCount(0)
  await expect(p.locator('.xterm-rows')).toHaveCSS('font-size','11px')
  await expect(p.locator('.tool-rows .terminal-toolbar')).toBeVisible()
  await expect(p.locator('.tool-rows .mobile-keys')).toBeVisible()
  await expect(p.locator('.pane>footer')).toBeHidden()
  await settle(p)
  const closedRows=await visibleRows(p)
  // Held sideways the rows carry no cap, so every control of the toolbar, the key row and the header is 44 × 44 px.
  for(const selector of ['.terminal-toolbar button','.mobile-keys button','.pane>header .controls>button,.session-menu>summary'])await targetsAtLeast(p,selector,44,`${width}x${height}`)
  // Session controls now stay available in landscape. Account for their one
  // touch-sized row without relaxing the renderer bounds or host-size floor.
  const controls=await p.evaluate(()=>{const head=document.querySelector('.session-screen .head').getBoundingClientRect(),rows=document.querySelectorAll('.xterm-rows>div').length,grid=document.querySelector('.xterm-screen').getBoundingClientRect().height;return {height:head.height,rows:Math.ceil(head.height/(grid/rows))}})
  expect(controls.height).toBeLessThanOrEqual(52)
  // Every tool stays reachable: the toolbar fades at its hidden end and scrolls to the last control.
  const tools=p.locator('.tool-rows .terminal-toolbar')
  await expect(tools).toHaveClass(/more-end/)
  await tools.evaluate(e=>e.scrollTo({left:e.scrollWidth}))
  const last=await p.getByRole('button',{name:'Maximise',exact:true}).boundingBox(),row=await tools.boundingBox()
  expect(last.x+last.width).toBeLessThanOrEqual(row.x+row.width+1)
  await tools.evaluate(e=>e.scrollTo({left:0}))
  // Keyboard open while typing: the site header, workspace toolbar and pane header step aside.
  const top=Math.round(height*.44)
  await p.locator('.xterm-helper-textarea').focus()
  await p.evaluate(value=>window.__keyboard(value),top)
  await expect(p.locator('.site-header')).toBeHidden()
  await expect(p.locator('.pane>header')).toBeHidden()
  await settle(p)
  const openRows=await visibleRows(p),paneBottom=(await box(p,'.pane')).bottom
  await expect(p.locator('.terminal-toolbar').getByRole('button',{name:'Show sessions',exact:true})).toBeAttached()
  await p.evaluate(()=>window.__keyboard(null))
  await expect(p.locator('.pane>header')).toBeVisible()
  await p.getByRole('button',{name:'Maximise',exact:true}).click()
  await p.locator('.xterm-helper-textarea').focus()
  await p.evaluate(value=>window.__keyboard(value),top)
  await settle(p)
  const maximisedRows=await visibleRows(p),maximisedBottom=(await box(p,'.pane')).bottom
  console.log(`Sideways ${width}x${height}: ${closedRows} rows, ${openRows} with the keyboard open, ${maximisedRows} maximised with the keyboard open`)
  expect(closedRows).toBeGreaterThanOrEqual(8)
  expect(closedRows+controls.rows).toBeGreaterThanOrEqual(12)
  expect(openRows).toBeGreaterThanOrEqual(4)
  expect(openRows+controls.rows).toBeGreaterThanOrEqual(6)
  expect(maximisedRows).toBeGreaterThanOrEqual(6)
  expect(paneBottom).toBeGreaterThanOrEqual(top-10);expect(paneBottom).toBeLessThanOrEqual(top+1)
  expect(Math.abs(maximisedBottom-top)).toBeLessThanOrEqual(2)
  expect(side.frames.every(frame=>frame.rows>=8&&frame.cols>=20)).toBe(true)
  expect(side.errors).toEqual([])
  await side.context.close()
 }

 // ── A small tablet held sideways with tall browser chrome (834 × 480 page, an 834 px short screen side) is a tablet:
 // the sessions panel docks beside the terminal by default, with Keep open and the separator ──
 {
  const tab=await open({width:834,height:480,touch:true,screen:{width:1194,height:834}})
  const p=tab.page,panel=p.locator('aside#terminal-sessions.session-sidebar')
  await expect(panel).toBeVisible()
  await expect(panel.getByRole('button',{name:'Keep open',exact:true})).toHaveAttribute('aria-pressed','true')
  await expect(p.getByRole('separator',{name:'Resize session navigation'})).toBeVisible()
  const a=await panel.boundingBox(),t=await tab.pane.boundingBox()
  expect(a.x+a.width).toBeLessThanOrEqual(t.x+.5);expect(t.x+t.width).toBeLessThanOrEqual(834.5)
  expect(await p.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true)
  expect(tab.errors).toEqual([])
  await tab.context.close()
 }

 // ── A held key, to the millisecond: with the page's clock held still, a held arrow sends nothing for 400 ms, then
 // once and again every 70 ms, and letting go sends nothing more ──
 {
  const held=await open({width:390,height:844,touch:true})
  const p=held.page,down=p.getByRole('button',{name:'Send Down arrow',exact:true})
  // Fake timers, stopped: time moves only when runFor moves it.
  await p.clock.install();await p.clock.pauseAt(Date.now()+60_000)
  const box=await down.boundingBox()
  const count=()=>held.inputs.filter(text=>text==='\x1b[B').length
  await p.mouse.move(box.x+box.width/2,box.y+box.height/2);await p.mouse.down()
  await p.clock.runFor(399);expect(count()).toBe(0)
  await p.clock.runFor(1);await expect.poll(count).toBe(1)
  await p.clock.runFor(210);await expect.poll(count).toBe(4)
  await p.mouse.up()
  await p.clock.runFor(1000)
  await p.waitForTimeout(150)
  expect(count()).toBe(4)
  // Sliding off a held key stops it too, and the key it was is not sent when the finger lifts elsewhere.
  await p.mouse.move(box.x+box.width/2,box.y+box.height/2);await p.mouse.down()
  await p.clock.runFor(470);await expect.poll(count).toBe(6)
  await p.mouse.move(box.x+box.width/2,box.y-120);await p.clock.runFor(500);await p.mouse.up()
  await p.waitForTimeout(150)
  expect(count()).toBe(6)
  expect(held.errors).toEqual([])
  await held.context.close()
 }

 // ── A touch tablet, upright or sideways, has no Esc, Tab, Ctrl or arrow keys either: the key row shows at any
 // width on a touch screen, with 44 px keys, and works as it does on a phone ──
 for(const [width,height] of [[820,1180],[1180,820]]){
  const tab=await open({width,height,touch:true})
  const p=tab.page,row=p.locator('.mobile-keys')
  await expect(row).toBeVisible()
  await expect(p.locator('.tool-rows')).toHaveCount(0)
  for(const name of ['Send Esc','Send Tab','Ctrl for the next key','Send Left arrow','Send Right arrow','More terminal keys']){
   const b=await p.getByRole('button',{name,exact:true}).boundingBox()
   expect(b.width,name).toBeGreaterThanOrEqual(44);expect(b.height,name).toBeGreaterThanOrEqual(44)
   expect(b.x+b.width,name).toBeLessThanOrEqual(width)
  }
  await p.getByRole('button',{name:'Ctrl for the next key',exact:true}).click()
  await p.getByRole('button',{name:'Send Up arrow',exact:true}).click()
  await expect.poll(()=>tab.inputs.at(-1)).toBe('\x1b[1;5A')
  await p.getByRole('button',{name:'More terminal keys',exact:true}).click()
  const more=p.getByRole('group',{name:'More terminal keys',exact:true})
  await more.getByRole('button',{name:'Send Home',exact:true}).click()
  await expect.poll(()=>tab.inputs.at(-1)).toBe('\x1b[H')
  for(const selector of ['.session-screen .identity-row button','.mobile-keys button'])await targetsAtLeast(p,selector,44,`${width}x${height}`)
  expect(await p.locator('.key-tray button').evaluateAll(els=>els.filter(e=>e.scrollWidth>e.clientWidth+1).map(e=>e.textContent.trim()))).toEqual([])
  expect(await p.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true)
  expect(tab.errors).toEqual([])
  await tab.context.close()
 }

 // ── A phone's focus mode (what a first visit gets): the slim header names the machine under the session's name, and keeps
 // it with the keyboard up, in one 44 px row. The pane's own header, which names it otherwise, has stepped aside. A phone
 // held sideways keeps one line. ──
 {const f=await open({width:390,height:844,touch:true,focus:true}),p=f.page
  const where=p.locator('.session-screen .head .location')
  await expect(p.locator('.pane>header')).toBeHidden()
  await expect(where).toBeVisible();await expect(where).toHaveText('dev-laptop')
  await p.locator('.xterm-helper-textarea').focus();await p.evaluate(()=>window.__keyboard(500));await settle(p,f.frames)
  await expect(where).toBeVisible()
  expect((await box(p,'.session-screen .identity-row')).height).toBeLessThanOrEqual(46)
  expect(f.errors).toEqual([]);await f.context.close()
  const side=await open({width:844,height:390,touch:true,focus:true})
  await expect(side.page.locator('.session-screen .head .location')).toBeHidden()
  await side.context.close()}

 // ── Desktop and tablet keep their layout; a narrow window without touch keeps its header ──
 for(const [width,height] of [[1360,900],[768,900],[390,844]]){
  const desk=await open({width,height,touch:false})
  const p=desk.page
  await expect(p.locator('.xterm-rows')).toHaveCSS('font-size','14px')
  if(width>650){
  // The session's row has its tools and its state, so the terminal is all there is of the pane.
  await expect(p.locator('.pane>header,.pane>footer,.terminal-toolbar')).toHaveCount(0)
  await expect(p.getByRole('toolbar',{name:/^Terminal tools for /})).toBeVisible()
  await expect(p.locator('.status-bar')).toBeVisible()
  await expect(p.locator('.mobile-keys')).toBeHidden()
  await expect(p.locator('.tool-rows')).toHaveCount(0)
  }
  if(width===1360){
   // With a mouse, a quick return to the page sends nothing; a return after 30 s or more repaints once.
   await settle(p);const before=desk.frames.length
   await p.evaluate(()=>window.__visibility(true));await p.evaluate(()=>window.__visibility(false))
   await settle(p);expect(desk.frames.length).toBe(before)
   await p.evaluate(()=>{window.__visibility(true);window.__advance(31000);window.__visibility(false)})
   await settle(p);expect(desk.frames.length).toBe(before+2)
  }
  // No keyboard focus layout without a touch screen, even when the visual viewport shrinks.
  await p.locator('.xterm-screen').click()
  await p.evaluate(height=>window.__keyboard(height),Math.round(height*.55))
  await settle(p)
  await expect(p.locator('.site-header')).toBeVisible()
  await expect(p.locator('.workspace-toolbar')).toBeVisible()
  await p.evaluate(()=>window.__keyboard(null))
  await p.locator('.xterm-screen').click();await p.keyboard.press('Alt+Shift+M')
  await expect(p.locator('.maximise-hint')).toBeVisible()
  const maxBox=await box(p,'.pane')
  expect(Math.round(maxBox.top)).toBe(width>650?12:0)
  expect(Math.round(maxBox.height)).toBe(width>650?height-24:height)
  expect(desk.errors).toEqual([])
  await desk.context.close()
 }
 console.log('Terminal phone layout passed: 11 px default, compact chrome with 40 × 40 px tools and overflow fades, sideways phones, keyboard focus layout, no blank band, 20×8 floor, debounced and deduplicated resizes, repaint on return (gated, with a cooldown) and reattach, the viewport readout, the scoped viewport meta, desktop and tablet unchanged.')
}finally{await browser.close()}
