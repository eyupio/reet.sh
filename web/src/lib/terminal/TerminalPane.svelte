<script lang="ts" module>
  import type { ConnectionState } from './connection'
  /** The toolbar's actions and the state its buttons show, for a screen that draws one toolbar for several panes
   *  (chrome={false}). The fields are read live: a toolbar that reads them follows the pane. */
  export type TerminalActions = {
    readonly live: boolean; readonly scrollback: boolean; readonly searching: boolean
    readonly uploadsSupported: boolean; readonly uploadsOff: boolean; readonly skills: boolean; readonly skillsOff: string
    /** An agent's pane can be offered suggested skills; a shell cannot. */
    readonly canSuggest: boolean
    suggestSkills(): void
    earlierOutput(): void; compose(): void; search(): void; copy(): void; copyScreen(): void; selectText(): void; paste(): void
    attach(): void; interrupt(): void; commands(): void; prompts(opener?: HTMLElement): void; openSkills(): void
    appearance(): void; history(): void; focus(): void
    /** Compose holds a message that has not been sent. */
    readonly draft: boolean
    /** Puts a saved command on the shell's line. It is not run. */
    insert(command: string): void
    readonly state: ConnectionState
    disconnect(): void; reconnect(): void; retryNow(): void; takeOver(): void
    readonly maximised: boolean
    maximise(): void
    /** Whether the program here takes a paste as one block (bracketed paste). */
    readonly bracketed: boolean
    /** Bytes handed over now would be sent now: live, with its socket open (not closing). */
    canSend(): boolean
    /** Sends input another pane reported (`oninput`) to this shell: text as typed, or `paste` through this terminal's
     *  own paste, without the on-screen keys' modifiers. Never reported again here. True only once the bytes were handed
     *  to the socket. */
    send(data: string, paste?: boolean): boolean
  }
</script>

<script lang="ts">
  import { onMount, tick, untrack } from 'svelte'
  import { get } from 'svelte/store'
  import { Terminal, type ITheme } from '@xterm/xterm'
  import { FitAddon } from '@xterm/addon-fit'
  import { SearchAddon } from '@xterm/addon-search'
  import ConfirmDialog from '../ConfirmDialog.svelte'
  import '@xterm/xterm/css/xterm.css'
  import { CONNECTION_WORDS, TerminalConnection } from './connection'
  import { terminalArchivable, terminalClosed, terminalUpload, refusalSentence, getSessionSkills, skillUsed, savedCommands, commandHistory, type TerminalSession } from './api'
  import { terminalShortcut } from './keyboard'
  import { isMac as mac, keyLabels, shortcutFor, shortcuts } from './shortcuts'
  import { activeModifiers, afterKey, arrowKeys, barKeys, BAR_KEYS_BEFORE_MODIFIERS, keyGroups, modifiers, noModifiers, repeats, REPEAT_AFTER, REPEAT_EVERY, tapModifier, withModifiers, type Held, type Modifier, type VirtualKey } from './virtualKeys'
  import { terminalScrolling } from './scrolling'
  import WorkspaceDialog from './WorkspaceDialog.svelte'
  import TerminalAppearance from './TerminalAppearance.svelte'
  import CommandHistory from './CommandHistory.svelte'
  import OutputScrollback from './OutputScrollback.svelte'
  import CommandLibrary from './CommandLibrary.svelte'
  import CommandSuggestions, { type SuggestionGhost } from './CommandSuggestions.svelte'
  import { suggestCommands, lineAfterInput, echoMatches, REFERENCE_COMMANDS, type CommandSuggestion } from './suggest'
  import TerminalIcon from './TerminalIcon.svelte'
  import SkillPicker from './SkillPicker.svelte'
  import SkillBuddy from '../SkillBuddy.svelte'
  let buddyOpen = $state(false), buddyTask = $state('')
  import PromptPicker from '../prompts/PromptPicker.svelte'
  import TerminalCompose from './TerminalCompose.svelte'
  import type {SessionSkill,SessionSkills} from './skills'
  import {toolName} from '../agentLaunch'
  import TerminalSelectText from './TerminalSelectText.svelte'
  import UploadChip from './UploadChip.svelte'
  import {initialFontSize,hostSize,ResizeSender,pageViewport,browserViewport,overflowEdges,repaintOnReturn,FONT_MIN,FONT_MAX,LANDSCAPE_PHONE,PHONE_TOUCH,type Size} from './sizing'
  import {pasteNeedsReview,pasteTooLarge,sanitizePaste} from './paste'
  import {terminalReplacement} from './inputReplacement'
  import {screenText,lastLines,allText,selectionText} from './copy'
  import {imageFiles,joinReferences,uploadInsertionAllowed,validateImage} from './upload'
  import {parseOsc52,formatCopySize} from './osc52'
  import {copyText} from '../clipboard'
  import {paletteFor,searchDecorations,themeIsDark} from './themes'
  import {fontFor,LINE_HEIGHT,look,paletteOn} from './appearance'
  import {keepDraft,restoreDraft} from './drafts'
  import {linksIn,rowText} from './linkify'
  import {MOST,PatternFinder,patternError} from './search'

  let { nativeView=false, visible=true, session, host, user = '', onrename, onend, onarchive, archiveDisabled=false, historySupported=false, actionDisabled = false, theatre=$bindable(false),sessionsVisible=false,onsessions,keyboard=false,holdSize=false,footnote='',uploadsSupported=false,uploadsOff=false,headerTheatre=false,onconnection,chrome=true,actions=$bindable(),oninput }: { nativeView?:boolean; visible?:boolean; session: TerminalSession; host: string; user?: string; onrename?: () => void; onend?: () => void; onarchive?:()=>void; archiveDisabled?:boolean;historySupported?:boolean; actionDisabled?: boolean; theatre?:boolean;sessionsVisible?:boolean;onsessions?:()=>void;keyboard?:boolean;holdSize?:boolean;footnote?:string;uploadsSupported?:boolean;uploadsOff?:boolean;headerTheatre?:boolean;
    /** Told each time the attachment changes state (a desk pane draws its own words for open elsewhere and reconnecting). */
    onconnection?:(state:ConnectionState)=>void
    /** false hides the pane's own header, toolbar and footer; the screen draws one toolbar from `actions` (a desk).
     *  'state' does the same while the shell is live, and draws the header when it is not (a session). */
    chrome?:boolean|'state'
    actions?:TerminalActions
    /** Told of typed keys, a paste and Compose's text once this pane has sent them (a desk's Type in all panes); `at` is
     *  when the input was made (a paste held for review was made before it was confirmed). Not told of inserts (Commands,
     *  Prompts, Skills, History, attached files), Interrupt, `type`, input that was not sent, or mouse and focus reports. */
    oninput?:(data:string,paste:boolean,at:number)=>void } = $props()
  let element = $state<HTMLDivElement>(),screenFrame=$state<HTMLDivElement>()
  let pane=$state<HTMLElement>(),searchInput=$state<HTMLInputElement>(),viewportHeight=$state(innerHeight),viewportTop=$state(0)
  let connectionState = $state<ConnectionState>('connecting'), message = $state('')
  let connection: TerminalConnection | undefined
  let terminal: Terminal | undefined
  let search: SearchAddon | undefined, finder: PatternFinder | undefined, searchResultsSub: {dispose():void}|undefined, fitTerminal: (()=>void)|undefined
  // While the workspace's sessions panel is being dragged the terminal refits locally each frame, but the host gets one
  // size, once the drag ends (holdSize).
  let sizeSender: ResizeSender | undefined
  $effect(()=>{const held=holdSize;sizeSender?.hold(held)})
  let query = $state(''), pattern = $state(false), searching = $state(false), searchResults = $state({resultIndex:-1,resultCount:0}), searchStatus = $derived(!query?'':patternError(query,pattern)||(searchResults.resultCount>0?`${searchResults.resultIndex>=0?`${searchResults.resultIndex+1} / `:''}${searchResults.resultCount}${searchResults.resultCount>=MOST?'+':''}${searchResults.resultIndex>=0?'':' matches'}`:'No matches')), maximised = $state(false), darkTheme=$state(true)
  let contextMenu = $state<{x:number;y:number}|null>(null), menu = $state<HTMLElement>(), hasSelection = $state(false)
  let feedback = $state(''), terminalBackground=$state(paletteFor('system',true).background!),terminalForeground=$state(paletteFor('system',true).foreground!)
  let pendingPaste = $state<{text:string;generation:number;execute?:boolean;share?:boolean;at?:number}|null>(null), generation=0, alive=true
  let fileInput=$state<HTMLInputElement>(), uploads=$state<{id:number;name:string;size:number;controller:AbortController}[]>([])
  let draggingFiles=$state(false), staleUploads=$state<string[]|null>(null), staleReason=$state<'connection'|'scrollback'>('connection'), uploadSeq=0
  let historyOpen=$state(false),appearanceOpen=$state(false),commandsOpen=$state(false),promptsOpen=$state(false),promptButton=$state<HTMLElement>()
  // How terminals look here is one set of choices for every pane on the page (appearance.ts), so a change in one shows in all.
  // Phones (portrait or landscape) start at 11 px so agent layouts get about 54 columns at 390 px; a chosen size always wins.
  const defaultFont=initialFontSize(null,matchMedia(PHONE_TOUCH).matches), fontSize=$derived($look.font??defaultFont), copyOnSelect=$derived($look.copyOnSelect), suggestOn=$derived($look.suggest)
  let scrollbackOpen=$state(false)
  // An address a program printed: opened only by a click with the modifier held, and only after it has been read here.
  let pendingLink=$state<URL|null>(null)
  function openLink(){const url=pendingLink;pendingLink=null;if(url)window.open(url.href,'_blank','noopener,noreferrer');void tick().then(restoreFocus)}
  let selectOpen=$state(false), selectModel=$state('')
  let pendingCopy=$state<{text:string;bytes:number}|null>(null),lastGestureAt=-Infinity
  let selectionTimer: ReturnType<typeof setTimeout> | undefined
  let landscape=$state(false)
  let touch=$state(false)
  function toggleSessions(){if(maximised){maximised=false;if(!sessionsVisible)onsessions?.()}else onsessions?.()}
  function toggleMaximised(){maximised=!maximised;fitTerminal?.()}
  function openScrollback(){historyOpen=false;scrollbackOpen=true}
  async function closeScrollback(){scrollbackOpen=false;await tick();if(!scrollbackOpen)terminal?.focus()}
  // The Earlier output control is a toggle: a press opens the read-only snapshot, a second press puts the live screen
  // back and focuses it. Opening again builds a fresh snapshot, so nothing from the last one is kept.
  function toggleScrollback(){if(scrollbackOpen)void closeScrollback();else openScrollback()}
  function openSelect(){
    if(scrollbackOpen){feedback='Return to live output before copying.';return}
    const buffer=terminal?.buffer.active
    const text=buffer?selectionText(buffer):''
    if(!text){feedback='There is nothing to copy yet.';return}
    feedback='';selectModel=text;selectOpen=true
  }
  async function closeSelect(){selectOpen=false;selectModel='';await tick();restoreFocus()}
  let applyTheme:(()=>void)|undefined
  /** The page's choices, on this terminal. */
  function dress(term:Terminal){
    const {spacing,cursor}=get(look),family=fontFor(spacing)
    term.options.fontSize=fontSize;term.options.cursorStyle=cursor;term.options.lineHeight=LINE_HEIGHT[spacing]
    // Measured before the browser has it, the taller cut of the border characters would keep the wrong width.
    void document.fonts.load(`14px ${family}`,'─').catch(()=>{}).then(()=>{if(alive&&get(look).spacing===spacing)term.options.fontFamily=family})
  }
  $effect(()=>{void $look;untrack(()=>{if(!terminal)return;dress(terminal);applyTheme?.();fitTerminal?.()})})
  // The on-screen keys: which modifiers are on, whether the second row is open and which of its groups shows. The row
  // and its group are remembered in this browser, as the font and palette are.
  let held = $state<Held>(noModifiers())
  let keysOpen = $state(false)
  let keyGroup = $state(keyGroups[0].id)
  const shownGroup = $derived(keyGroups.find(group=>group.id===keyGroup)??keyGroups[0])
  try{keysOpen=localStorage.getItem('reet-terminal-keys-open')==='1';const stored=localStorage.getItem('reet-terminal-keys-group');if(stored&&keyGroups.some(group=>group.id===stored))keyGroup=stored}catch{/* optional preference */}
  // Every paste into xterm goes through pasteRaw, so xterm's own echo of it (onData) is never taken for typing. It says
  // whether the bytes were handed to the socket. `relay`: input from another pane, written without this pane's modifiers.
  let pasting=false,relaying=false,pasteSent=false,pasteFired=false
  function pasteRaw(text:string,relay=false):boolean{
    pasting=true;relaying=relay;pasteSent=true;pasteFired=false
    try{terminal?.paste(text)}finally{pasting=false;relaying=false}
    return pasteFired&&pasteSent
  }
  const report=(data:string,paste:boolean,at=performance.now())=>oninput?.(data,paste,at)
  // Mouse and focus reports, and xterm's answers to a program's queries (device attributes, cursor position, status,
  // window and mode reports, OSC and DCS replies), are xterm's, not the person's typing.
  const REPORT=/^\x1b(?:\[(?:[IO]|<\d+;\d+;\d+[Mm]|M[\s\S]{3}|\d+;\d+;\d+M|[?>]?[\d;]*[cRnt]|\??[\d;]*\$y)|[\]P][\s\S]+)$/
  export function disconnect(){connection?.detach()}
  /** Use it here: take the terminal over from another window. */
  export function takeOver(){void connection?.connect(true)}
  /** Retry now, while reconnecting. */
  export function retryNow(){connection?.recover()}
  /** Types text into the live shell through the same path as the keyboard; false when it is not live (nothing sent). */
  export function type(text:string):boolean{if(!live||scrollbackOpen)return false;held=afterKey(held);return !!connection?.text(text)}
  $effect(()=>{onconnection?.(connectionState)})
  async function insertSaved(command:string){
    resetSuggestions();const intended=generation;scrollbackOpen=false;commandsOpen=false;await tick()
    if(!alive||intended!==generation||!live){feedback='Connection changed. Open Commands again after reconnecting; nothing was inserted.';return}
    paste(command,/[\t\r\n]/.test(command));restoreFocus()
  }
  // The compose box: text written in an ordinary field goes to the live shell as one paste, with Enter after it for
  // Send. The person wrote it here to send it, so it is not held for paste review; the draft stays until it is sent.
  let composeOpen=$state(false),composeDraft=$state(''),composeButton=$state<HTMLButtonElement>()
  // The draft is kept in this browser (drafts.ts) so a reload or a discarded tab does not lose it. It comes back once, into an empty box, without opening it or taking focus.
  let keptFor=''
  $effect(()=>{const id=session.id,text=composeDraft;if(keptFor!==id){keptFor=id;const kept=restoreDraft(id);if(kept?.compose&&!text)composeDraft=kept.compose;return}keepDraft(id,{compose:text})})
  // Whether the program takes a paste as one block is read as the box opens; a plain shell without it runs each line.
  let composeBracketed=$state(false)
  function openCompose(){resetSuggestions();composeBracketed=terminal?.modes.bracketedPasteMode===true;composeOpen=true}
  async function sendComposed(text:string,enter:boolean){
    resetSuggestions();const intended=generation;scrollbackOpen=false;composeOpen=false;await tick()
    if(!alive||intended!==generation||!live){feedback='Connection changed. Your text is kept: open Compose again after reconnecting.';return}
    const clean=sanitizePaste(text)
    if(!clean)return
    if(pasteTooLarge(clean)){feedback='That is too long to send at once. Limit it to 240 KiB.';return}
    // This pane first: only what it sent goes on to other panes.
    held=afterKey(held);const sent=pasteRaw(clean)
    if(sent)report(clean,true)
    if(enter){if(!connection?.text('\r')){feedback='Connection changed while sending. Check the terminal before sending again.';return}if(sent)report('\r',false)}
    composeDraft='';feedback=enter?'Sent.':'Inserted. Press Enter in the terminal to send it.'
    if(!touch)terminal?.focus()
  }
  // A saved prompt is typed into the live shell as text, never followed by Enter. Multi-line text gets paste review.
  async function insertPrompt(text:string):Promise<boolean>{
    resetSuggestions();const intended=generation;scrollbackOpen=false;promptsOpen=false;await tick()
    if(!alive||intended!==generation||!live){feedback='Connection changed. Open Prompts again after reconnecting; nothing was inserted.';return false}
    paste(text,/[\t\r\n]/.test(text));restoreFocus();return true
  }
  // The Skills picker: the catalogue is read once per opening. A pick types the invocation (no Enter) only into a live terminal.
  let skillsOpen=$state(false),skillData=$state<SessionSkills|null>(null),skillsLoading=$state(false),skillsError=$state('')
  let skillsLife:AbortController|undefined
  async function loadSkills(){
    skillsLife?.abort()
    const life=skillsLife=new AbortController()
    skillsLoading=true;skillsError='';skillData=null
    try{const data=await getSessionSkills(session.id,life.signal);if(!life.signal.aborted)skillData=data}
    catch(e){if(!life.signal.aborted)skillsError=e instanceof Error&&e.message?e.message:'Skills could not be read. Try again.'}
    finally{if(!life.signal.aborted)skillsLoading=false}
  }
  function openSkills(){if(skillsOff||skillsOpen)return;skillsOpen=true;void loadSkills()}
  async function closeSkills(){skillsLife?.abort();skillsLife=undefined;skillsOpen=false;skillsLoading=false;await tick();restoreFocus()}
  async function pickSkill(skill:SessionSkill){
    resetSuggestions();const intended=generation;skillsLife?.abort();skillsLife=undefined;skillsOpen=false;skillsLoading=false;await tick()
    if(!alive||intended!==generation||!live){feedback='Connection changed. Open Skills again after reconnecting; nothing was inserted.';return}
    paste(skill.invocation,false)
    if(!feedback)void skillUsed(session.id,skill.id).catch(()=>{})
    restoreFocus()
  }
  async function insertHistory(text:string,run:boolean){
    resetSuggestions();const intended=generation;scrollbackOpen=false;if(!run){historyOpen=false;await tick()}
    if(!alive||intended!==generation||!live){feedback='Connection changed. Open History again after reconnecting; nothing was sent.';return}
    if(run)pendingPaste={text,generation,execute:true};else paste(text,/[\t\r\n]/.test(text));restoreFocus()
  }
  function find(step:'first'|'next'|'previous'='first') {
    if(pattern&&finder){searchResults=finder.find(query,step);return}
    if(!query){searchResults={resultIndex:-1,resultCount:0};search?.clearDecorations();return}
    const options={caseSensitive:false,regex:false,decorations:searchDecorations(darkTheme)}
    if(step==='previous')search?.findPrevious(query,options);else search?.findNext(query,options)
  }
  let searchAgain:ReturnType<typeof setTimeout>|undefined
  function clearSearch(){clearTimeout(searchAgain);searchResults={resultIndex:-1,resultCount:0};search?.clearDecorations();finder?.clear()}
  function closeSearch(){searching=false;query='';clearSearch();terminal?.focus()}
  function escapeFrom(event:KeyboardEvent) {
    if(event.key!=='Escape'||document.querySelector('dialog[open]'))return
    const active=document.activeElement
    if(searching&&pane?.contains(active)){event.preventDefault();closeSearch();return}
    // A background pane keeps its snapshot: Escape there belongs to the terminal being typed in.
    if(!scrollbackOpen||(active instanceof Element&&active.closest('.pane')&&!pane?.contains(active)))return
    event.preventDefault();void closeScrollback()
  }
  // A panel above the pane that holds the person's focus (the session screen's context panel, [data-keeps-focus]) keeps it:
  // the terminal never takes focus from it on its own.
  const focusHeldElsewhere=()=>!!document.activeElement?.closest('[data-keeps-focus]')
  function restoreFocus() { if(visible&&alive&&!scrollbackOpen&&!pendingPaste&&!pendingLink&&!contextMenu&&!document.querySelector('dialog[open]')&&!focusHeldElsewhere())terminal?.focus() }
  async function copy() { const text=scrollbackOpen?window.getSelection()?.toString():terminal?.getSelection();if(!text){feedback='Select terminal text first.';return}try{await navigator.clipboard.writeText(text);feedback='Selection copied.'}catch{feedback='Clipboard access was denied. Use your browser’s copy command.'}finally{restoreFocus()} }
  async function copyBuffer(kind:'screen'|'50'|'200'|'all') {
    if(scrollbackOpen){feedback='Return to live output before copying.';return}
    const buffer=terminal?.buffer.active
    if(!buffer){feedback='There is nothing to copy yet.';return}
    const text=kind==='screen'?screenText(buffer,terminal?.rows??0):kind==='50'?lastLines(buffer,50):kind==='200'?lastLines(buffer,200):allText(buffer)
    if(!text){feedback='There is nothing to copy yet.';return}
    const copied=await copyText(text)
    feedback=copied?kind==='screen'?'Copied the screen.':kind==='50'?'Copied the last 50 lines.':kind==='200'?'Copied the last 200 lines.':'Copied all terminal output.':'Clipboard access was denied. Use your browser’s copy command.'
    restoreFocus()
  }
  function noteGesture(){lastGestureAt=performance.now()}
  async function copyPending(){
    const pending=pendingCopy
    if(!pending)return
    pendingCopy=null
    const copied=await copyText(pending.text)
    feedback=copied?'Agent copied to your clipboard.':'Clipboard access was denied. Use your browser’s copy command.'
  }
  function handleOsc52(data:string){
    const result=parseOsc52(data)
    if(result.kind==='ignore'){
      if(result.reason==='large')feedback='The agent tried to copy more than 1 MiB.'
      return
    }
    if(performance.now()-lastGestureAt<=2000&&document.hasFocus()){
      void copyText(result.text).then(copied=>{
        if(!alive)return
        if(copied){pendingCopy=null;feedback='Agent copied to your clipboard.'}
        else{pendingCopy={text:result.text,bytes:result.bytes};feedback=''}
      })
      return
    }
    feedback=''
    pendingCopy={text:result.text,bytes:result.bytes}
  }
  const uploadsOffSentence='Image uploads are off on this machine.'
  const uploadUnsupportedSentence='Update reet on that machine to attach images.'
  type UploadOutcome={ok:true;reference:string}|{ok:false;cancelled:boolean;message?:string}
  function imageRefusal(reason:'type'|'size'|'empty'):string {
    if(reason==='empty')return 'That image is empty.'
    if(reason==='size')return 'That image is larger than 5 MiB.'
    return 'Attach a PNG, JPEG, GIF or WebP image.'
  }
  function refusals(reasons:string[]):string {
    return reasons.length===1?reasons[0]:`${reasons.length} images were refused. ${reasons[0]}`
  }
  function cancelUpload(id:number) {
    const chip=uploads.find(item=>item.id===id)
    if(!chip)return
    uploads=uploads.filter(item=>item.id!==id)
    chip.controller.abort()
  }
  async function uploadOne(image:File):Promise<UploadOutcome> {
    const controller=new AbortController()
    const chip={id:++uploadSeq,name:image.name||'image',size:image.size,controller}
    uploads=[...uploads,chip]
    try {
      const result=await terminalUpload(session.id,image,controller.signal)
      return {ok:true,reference:result.reference}
    } catch(error) {
      if(controller.signal.aborted)return {ok:false,cancelled:true}
      return {ok:false,cancelled:false,message:refusalSentence(error)}
    } finally {
      uploads=uploads.filter(item=>item.id!==chip.id)
    }
  }
  async function startUploads(images:File[]) {
    if(!images.length)return
    feedback=''
    if(uploadsOff){feedback=uploadsOffSentence;return}
    if(!uploadsSupported){feedback=uploadUnsupportedSentence;return}
    if(!alive)return
    if(!live){feedback='Reconnect before attaching an image. Nothing was uploaded.';return}
    if(scrollbackOpen){feedback='Return to live output before attaching an image.';return}
    staleUploads=null
    const accepted:File[]=[], reasons:string[]=[]
    for(const image of images){
      const check=validateImage({type:image.type,size:image.size})
      if(check.ok)accepted.push(image)
      else reasons.push(imageRefusal(check.reason))
    }
    if(!accepted.length){feedback=refusals(reasons);return}
    const started=generation
    const outcomes=await Promise.all(accepted.map(image=>uploadOne(image)))
    if(!alive)return
    const references=outcomes.flatMap(item=>item.ok?[item.reference]:[])
    const failed=outcomes.filter((item):item is {ok:false;cancelled:boolean;message?:string}=>!item.ok&&!item.cancelled)
    const cancelled=outcomes.filter(item=>!item.ok&&item.cancelled).length
    const messages:string[]=[]
    if(references.length){
      if(uploadInsertionAllowed(started,generation,live,alive)&&!scrollbackOpen){
        pasteRaw(joinReferences(references))
        messages.push(references.length===1?'Uploaded and inserted the path.':`Uploaded ${references.length} images and inserted their paths.`)
      } else {
        staleUploads=references
        staleReason=scrollbackOpen?'scrollback':'connection'
      }
    }
    if(failed.length){
      const first=failed.find(item=>item.message)?.message
      messages.push(`${failed.length} ${failed.length===1?'image':'images'} failed.${first?` ${first}`:''}`)
    }
    if(cancelled&&!references.length&&!failed.length&&!staleUploads)messages.push('Upload cancelled.')
    if(reasons.length)messages.push(`Skipped ${reasons.length} ${reasons.length===1?'image':'images'}: ${reasons[0]}`)
    if(messages.length)feedback=messages.join(' ')
    restoreFocus()
  }
  function chooseImages() {
    if(uploadsOff||!uploadsSupported)return
    fileInput?.click()
  }
  function pickedImages(event:Event) {
    const input=event.currentTarget as HTMLInputElement
    const files=Array.from(input.files??[])
    input.value=''
    void startUploads(files)
  }
  function isFileDrag(event:DragEvent):boolean {
    return Array.from(event.dataTransfer?.types??[]).includes('Files')
  }
  function dragFiles(event:DragEvent) {
    if(!isFileDrag(event))return
    event.preventDefault()
    if(event.dataTransfer)event.dataTransfer.dropEffect='copy'
    draggingFiles=true
  }
  function leaveFiles(event:DragEvent) {
    if(!isFileDrag(event))return
    const related=event.relatedTarget
    if(related instanceof Node&&(event.currentTarget as HTMLElement).contains(related))return
    draggingFiles=false
  }
  function dropFiles(event:DragEvent) {
    if(!isFileDrag(event))return
    event.preventDefault()
    draggingFiles=false
    const images=Array.from(event.dataTransfer?.files??[]).filter(file=>file.type.startsWith('image/'))
    if(!images.length){feedback=uploadsOff?uploadsOffSentence:!uploadsSupported?uploadUnsupportedSentence:'Attach a PNG, JPEG, GIF or WebP image.';return}
    void startUploads(images)
  }
  async function copyStaleUpload() {
    if(!staleUploads)return
    const copied=await copyText(staleUploads.join(' '))
    feedback=copied?'Path copied.':'Clipboard access was denied. Use your browser’s copy command.'
  }
  /** `share`: a paste the person made (keyboard, Paste, the menu), told to `oninput`; an insert is not. */
  function paste(text:string,review=false,share=false) {
    resetSuggestions();feedback=''
    const clean=sanitizePaste(text)
    if(!clean){feedback='Nothing to paste.';return}
    if(scrollbackOpen){feedback='Return to live output before pasting.';return}
    if(!live){feedback='Reconnect before pasting. Nothing was sent.';return}
    if(pasteTooLarge(clean)){feedback='Paste is too large. Limit it to 240 KiB.';return}
    const {review:needsReview}=pasteNeedsReview(clean,{bracketed:terminal?.modes.bracketedPasteMode===true,force:review})
    if(needsReview){pendingPaste={text:clean,generation,share,at:performance.now()};return}
    held=afterKey(held);if(pasteRaw(clean)&&share)report(clean,true)
    const lines=clean.split('\n').length
    if(lines>1)feedback=`Pasted ${lines} lines as one block.`
  }
  function confirmDetails(text:string,execute?:boolean) { const clean=sanitizePaste(text);return execute?clean:clean.slice(0,2000)+(clean.length>2000?'\n… preview truncated':'') }
  async function confirmPaste() {
    const pending=pendingPaste;pendingPaste=null;if(!pending)return
    if(pending.execute){historyOpen=false;await tick()}
    if(!alive||!live||pending.generation!==generation){feedback=pending.execute?'Connection changed. Choose the command again after reconnecting; nothing was sent.':'Connection changed. Paste again after reconnecting; nothing was sent.';return}
    const text=sanitizePaste(pending.text)
    if(!text){feedback='Nothing to paste.';terminal?.focus();return}
    held=afterKey(held);if(pasteRaw(text)&&pending.share&&!pending.execute)report(text,true,pending.at)
    if(pending.execute)feedback=connection?.text('\r')?'Command sent to the active terminal.':'Connection changed while sending. Check the terminal before retrying.'
    terminal?.focus()
  }
  async function readClipboard() {
    feedback=''
    const started=generation
    try {
      let items:ClipboardItems|null=null
      try{items=navigator.clipboard?.read?await navigator.clipboard.read():null}catch{/* fall back to text below */}
      if(!alive)return
      if(started!==generation){feedback='Connection changed. Paste again; nothing was sent.';return}
      if(items){
        for(const item of items){
          if(!item.types.includes('text/plain'))continue
          paste(await (await item.getType('text/plain')).text(),false,true);return
        }
        const images:File[]=[]
        for(const item of items){
          for(const type of item.types){
            if(!type.startsWith('image/'))continue
            try{
              const blob=await item.getType(type)
              const extension=type.slice('image/'.length).replace(/[^a-z0-9.+-]/gi,'')||'img'
              images.push(new File([blob],`clipboard.${extension}`,{type}))
            }catch{/* try the next clipboard item */}
          }
        }
        if(images.length){await startUploads(images);return}
      }
      const text=await navigator.clipboard.readText()
      if(!alive)return
      if(started!==generation){feedback='Connection changed. Paste again; nothing was sent.';return}
      paste(text,false,true)
    } catch {
      if(alive)feedback='Clipboard access was denied. Paste with your keyboard inside the terminal.'
    } finally {restoreFocus()}
  }
  // A key from the on-screen keys. The modifiers that are on join it as xterm sends them, and those on for one key are
  // then used up. On a touch screen the focus is left where it was: the keys never take it (onpointerdown), so a
  // terminal that had it keeps it and the phone's own keyboard stays as it was, open or closed. With a mouse the
  // terminal takes the focus, as it always did.
  function press(value:string) { if(!live||scrollbackOpen)return; if(suggestionsOpen&&(value==='\t'||value==='\x1b[C')&&!activeModifiers(held).length){acceptSuggestion();return} resetSuggestions(); const text=withModifiers(value,activeModifiers(held)); held=afterKey(held); if(connection?.text(text))report(text,false); if(!touch)terminal?.focus() }
  // The toolbar's Interrupt is Ctrl+C exactly, whatever modifiers are on.
  function interrupt() { if(!live||scrollbackOpen)return; resetSuggestions(); connection?.text('\x03'); terminal?.focus() }
  function tapModifierKey(name:Modifier) { held=tapModifier(held,name); if(!touch)terminal?.focus() }
  function toggleKeys() { keysOpen=!keysOpen; try{localStorage.setItem('reet-terminal-keys-open',keysOpen?'1':'0')}catch{/* optional preference */} if(!touch)terminal?.focus() }
  function chooseKeyGroup(id:string) { keyGroup=id; try{localStorage.setItem('reet-terminal-keys-group',id)}catch{/* optional preference */} }
  const modifierLabel=(name:Modifier)=>held[name]==='locked'?`${name} locked`:held[name]==='next'?`${name} on for the next key`:`${name} for the next key`
  // One key: a tap sends it once. A key that repeats (an arrow, Backspace, Delete, Page Up or Down) sends again and
  // again while it is held, after a pause, as a keyboard does; letting go, sliding off it or the row starting to
  // scroll stops it, and the tap that ends a hold sends nothing more.
  function keycapAction(node:HTMLButtonElement,value:string) {
    let wait:ReturnType<typeof setTimeout>|undefined,again:ReturnType<typeof setInterval>|undefined,repeated=false
    const stop=()=>{clearTimeout(wait);clearInterval(again);wait=again=undefined}
    const down=(event:PointerEvent)=>{
      stop();repeated=false
      if(event.button||!repeats(value))return
      wait=setTimeout(()=>{repeated=true;press(value);again=setInterval(()=>{if(node.disabled)stop();else press(value)},REPEAT_EVERY)},REPEAT_AFTER)
    }
    const click=()=>{stop();if(repeated){repeated=false;return}press(value)}
    const ends=['pointerup','pointercancel','pointerleave'] as const
    node.addEventListener('pointerdown',down);node.addEventListener('click',click);for(const type of ends)node.addEventListener(type,stop)
    return {update(next:string){value=next},destroy(){stop();node.removeEventListener('pointerdown',down);node.removeEventListener('click',click);for(const type of ends)node.removeEventListener(type,stop)}}
  }
  $effect(()=>{const query=matchMedia(LANDSCAPE_PHONE),update=()=>landscape=query.matches;update();query.addEventListener('change',update);return()=>query.removeEventListener('change',update)})
  $effect(()=>{if(searching)searchInput?.focus()})
  function focusMenu(node:HTMLElement){requestAnimationFrame(()=>node.querySelector<HTMLButtonElement>('button:not(:disabled)')?.focus())}
  // An item disabled under the focus (a selection that clears) would drop the keyboard out of the menu, leaving it deaf to Escape.
  $effect(()=>{void hasSelection;void scrollbackOpen;void live;if(!menu)return;const at=document.activeElement;if(at===document.body||at instanceof HTMLButtonElement&&at.disabled&&menu.contains(at))menu.querySelector<HTMLButtonElement>('button:not(:disabled)')?.focus()})
  function menuPosition(x:number,y:number) { return {x:Math.max(8,Math.min(x,innerWidth-190)),y:Math.max(8,Math.min(y,(window.visualViewport?.height||innerHeight)-330))} }
  function openContext(event: MouseEvent) { if(event.shiftKey){contextMenu=null;return}event.preventDefault();contextMenu=menuPosition(event.clientX,event.clientY) }
  function openKeyboardContext() { const box=element?.getBoundingClientRect();contextMenu=menuPosition(box?box.left+12:8,box?box.top+12:8) }
  function closeContext() { contextMenu=null;terminal?.focus() }
  function contextKey(event: KeyboardEvent) {
    if(['Escape','Tab'].includes(event.key)){event.preventDefault();event.stopPropagation();closeContext();return}
    if(!['ArrowDown','ArrowUp','Home','End'].includes(event.key))return
    event.preventDefault();const buttons=Array.from(menu?.querySelectorAll<HTMLButtonElement>('button:not(:disabled)')||[]);if(!buttons.length)return
    const at=buttons.indexOf(document.activeElement as HTMLButtonElement),next=event.key==='Home'?0:event.key==='End'?buttons.length-1:(at+(event.key==='ArrowDown'?1:-1)+buttons.length)%buttons.length;buttons[next]?.focus()
  }
  // Marks the ends of a sideways-scrolling row that hide controls, for the fade hint.
  function edges(row:HTMLElement){
    const update=()=>{const {start,end}=overflowEdges(row.scrollLeft,row.scrollWidth,row.clientWidth);row.classList.toggle('more-start',start);row.classList.toggle('more-end',end)}
    const sizes=new ResizeObserver(update);sizes.observe(row);for(const child of row.children)sizes.observe(child)
    const content=new MutationObserver(update);content.observe(row,{childList:true,subtree:true,characterData:true})
    row.addEventListener('scroll',update,{passive:true});update()
    return {destroy(){sizes.disconnect();content.disconnect();row.removeEventListener('scroll',update)}}
  }
  $effect(()=>{if(!maximised)return;const previous=document.body.style.overflow,focus=document.activeElement;document.body.style.overflow='hidden';return()=>{document.body.style.overflow=previous;if(focus instanceof HTMLElement&&focus.isConnected)focus.focus({preventScroll:true})}})
  onMount(()=>{
    touch=matchMedia('(pointer: coarse)').matches
    const viewport=()=>{const usable=pageViewport.read(browserViewport());viewportHeight=usable.height;viewportTop=usable.top;fitTerminal?.()}
    const keyboard=(event:KeyboardEvent)=>{
      if(document.querySelector('dialog[open]'))return
      if(chrome&&shortcutFor(event,get(shortcuts))==='maximise'){event.preventDefault();toggleMaximised();return}
      if(!maximised||event.key!=='Tab'||event.ctrlKey||event.altKey||(event.target instanceof Element&&event.target.closest('.xterm')))return
      const buttons=Array.from(pane?.querySelectorAll<HTMLElement>('button:not(:disabled),input:not(:disabled),select:not(:disabled),[tabindex="0"]')||[]).filter(item=>item.getClientRects().length)
      const first=buttons[0],last=buttons.at(-1)
      if(event.shiftKey&&document.activeElement===first){event.preventDefault();last?.focus()}else if(!event.shiftKey&&document.activeElement===last){event.preventDefault();first?.focus()}
    }
    viewport();window.visualViewport?.addEventListener('resize',viewport);window.visualViewport?.addEventListener('scroll',viewport);window.addEventListener('resize',viewport);window.addEventListener('keydown',keyboard,true)
    return()=>{window.visualViewport?.removeEventListener('resize',viewport);window.visualViewport?.removeEventListener('scroll',viewport);window.removeEventListener('resize',viewport);window.removeEventListener('keydown',keyboard,true)}
  })
  const live = $derived(connectionState === 'live')
  // Inline command suggestions while typing at an ordinary shell prompt. The list is read from what was typed here,
  // the account's saved commands, the shell's saved history and the controller reference; nothing is sent by itself.
  let typedLine = $state(''), suggestionVisible = $state(false), suggestionDismissed = $state(false), outputTick = $state(0)
  let activeSuggestion = $state(-1), suggestPosition = $state<{left:number;top?:number;bottom?:number;maxWidth:number}>({left:8,top:8,maxWidth:320})
  let suggestGhost = $state<SuggestionGhost|null>(null), suggestFont = $state(''), suggestEdge = $state<'top'|'bottom'>('top')
  let suggestTimer: ReturnType<typeof setTimeout> | undefined
  let paneCommands = $state<string[]>([]), savedList = $state<string[]>([]), historyList = $state<string[]>([])
  let sourcesFor = '', sourcesLoaded = false, sourcesLoading = false, sourcesAbort: AbortController | undefined
  function syncSources(){
    if(sourcesFor===session.id)return
    sourcesFor=session.id;sourcesAbort?.abort();sourcesAbort=undefined;sourcesLoaded=false;sourcesLoading=false
    paneCommands=[];savedList=[];historyList=[];typedLine='';resetSuggestions()
  }
  function resetSuggestions(){
    clearTimeout(suggestTimer);suggestTimer=undefined
    suggestionVisible=false;suggestionDismissed=true;activeSuggestion=-1;typedLine=''
  }
  async function ensureSources(){
    syncSources()
    if(sourcesLoaded||sourcesLoading)return
    sourcesLoading=true
    const life=sourcesAbort=new AbortController()
    const saved=savedCommands(life.signal).then(list=>list.map(item=>item.command)).catch(()=>[])
    const history=historySupported?commandHistory(session.id,life.signal).then(snapshot=>snapshot.entries.map(entry=>entry.command).slice(0,200)).catch(()=>[]):Promise.resolve([])
    const [nextSaved,nextHistory]=await Promise.all([saved,history])
    if(life.signal.aborted)return
    savedList=nextSaved;historyList=nextHistory;sourcesLoaded=true;sourcesLoading=false
  }
  function trackInput(value:string){
    const {line,submitted}=lineAfterInput(typedLine,value)
    typedLine=line
    if(submitted&&echoMatches(terminal,submitted))paneCommands=[submitted,...paneCommands.filter(command=>command!==submitted)].slice(0,50)
    suggestionDismissed=false;activeSuggestion=-1
    if(submitted)suggestionVisible=false
    if(suggestionVisible)return
    clearTimeout(suggestTimer)
    suggestTimer=setTimeout(()=>{
      suggestTimer=undefined
      if(typedLine.trim().length>=2){suggestionVisible=true;void ensureSources()}
    },200)
  }
  const sourceSuggestions = $derived.by(()=>{
    void outputTick
    if(!suggestionVisible||suggestionDismissed||!suggestOn||!!session.tool||!live||scrollbackOpen||searching||pendingPaste||contextMenu)return []
    if(document.querySelector('dialog[open]')||typedLine.trim().length<2||!echoMatches(terminal,typedLine))return []
    return suggestCommands(typedLine,{pane:paneCommands,saved:savedList,history:historyList,reference:REFERENCE_COMMANDS})
  })
  const suggestionsOpen = $derived(sourceSuggestions.length>0)
  // The list sits above the prompt line (an on-screen keyboard covers what is below it) while it fits inside the
  // terminal screen, so it does not cover the tools; otherwise below. Its text starts in the column where the typed command starts, so the bold part of each row stands
  // over what was typed. The rest of the first, or highlighted, command is drawn after the cursor.
  function positionSuggestions(items:CommandSuggestion[],active:number){
    const screen=element?.querySelector<HTMLElement>('.xterm-screen'), buffer=terminal?.buffer.active
    if(!screen||!buffer||!terminal)return
    // A touch screen gets a row of chips over the edge of the screen away from the cursor, drawn by the page, not by coordinates.
    if(touch){suggestEdge=buffer.cursorY>=terminal.rows/2?'top':'bottom';suggestGhost=null;return}
    const rect=screen.getBoundingClientRect(), cellWidth=rect.width/Math.max(1,terminal.cols), cellHeight=rect.height/Math.max(1,terminal.rows)
    const typed=Array.from(typedLine.trimStart()), lineTop=rect.top+buffer.cursorY*cellHeight
    // 13 px is the list's border and a row's padding: what stands between its edge and its text.
    const left=Math.max(8,Math.min(rect.left+Math.max(0,buffer.cursorX-typed.length)*cellWidth-13,innerWidth-188))
    const maxWidth=Math.min(520,innerWidth-left-8), height=Math.min(items.length,8)*(touch?45:35)+1
    const above=lineTop-height-4, below=lineTop+cellHeight+4
    suggestPosition=above>=rect.top||(below+height>rect.bottom&&above>=8)?{left,bottom:innerHeight-lineTop+4,maxWidth}:{left,top:Math.max(8,Math.min(below,innerHeight-height-8)),maxWidth}
    suggestFont=`${terminal.options.fontSize}px ${terminal.options.fontFamily}`
    const rest=Array.from(items[active>=0?active:0]?.command??'').slice(typed.length,typed.length+terminal.cols-buffer.cursorX).join('')
    suggestGhost=rest?{text:rest,left:rect.left+buffer.cursorX*cellWidth,top:lineTop,cell:cellWidth,height:cellHeight,color:terminal.options.theme?.brightBlack||terminalForeground}:null
  }
  function dismissSuggestions(){
    suggestionVisible=false;suggestionDismissed=true;activeSuggestion=-1
    clearTimeout(suggestTimer);suggestTimer=undefined
  }
  function acceptSuggestion(index=activeSuggestion){
    if(!suggestionsOpen||!live)return
    const item=sourceSuggestions[index>=0?index:0]??sourceSuggestions[0]
    if(!item)return
    const completion=item.command.slice(typedLine.trimStart().length)
    if(!completion||!connection?.text(completion))return
    typedLine=item.command
    suggestionVisible=false;suggestionDismissed=true;activeSuggestion=-1
    clearTimeout(suggestTimer);suggestTimer=undefined
  }
  function suggestionKey(event:KeyboardEvent):boolean{
    if(!suggestionsOpen)return false
    const count=sourceSuggestions.length
    if(event.key==='Escape'){event.preventDefault();dismissSuggestions();return true}
    if((event.key==='Tab'||event.key==='ArrowRight')&&!event.shiftKey&&!event.ctrlKey&&!event.altKey&&!event.metaKey){event.preventDefault();acceptSuggestion(activeSuggestion<0?0:activeSuggestion);return true}
    if(event.key==='ArrowDown'){event.preventDefault();activeSuggestion=activeSuggestion<0?0:(activeSuggestion+1)%count;return true}
    if(event.key==='ArrowUp'){event.preventDefault();activeSuggestion=activeSuggestion<0?count-1:(activeSuggestion-1+count)%count;return true}
    if(event.key==='Enter'){if(activeSuggestion>=0){event.preventDefault();acceptSuggestion(activeSuggestion);return true}dismissSuggestions()}
    return false
  }
  $effect(()=>{if(!suggestOn)untrack(dismissSuggestions)})
  $effect(()=>{if(!copyOnSelect){clearTimeout(selectionTimer);selectionTimer=undefined}})
  $effect(()=>{void session.id;syncSources()})
  $effect(()=>{if(suggestionsOpen)positionSuggestions(sourceSuggestions,activeSuggestion)})
  $effect(()=>{if(activeSuggestion>=sourceSuggestions.length)activeSuggestion=-1})

  // Only agent sessions have skills; a plain shell shows no button. One reason serves the button's title and the open guard.
  const skillsOff = $derived(live?'':'Skills can be inserted once the terminal is connected.')
  // The toolbar's actions for a screen that draws one toolbar for several panes (chrome={false}); nothing changes here.
  onMount(()=>{
    actions={
      get live(){return live},get scrollback(){return scrollbackOpen},get searching(){return searching},
      get uploadsSupported(){return uploadsSupported},get uploadsOff(){return uploadsOff},get skills(){return !!session.tool},get skillsOff(){return skillsOff},get canSuggest(){return !!session.tool&&session.tool!=='shell'},suggestSkills:()=>{buddyOpen=true},
      earlierOutput:toggleScrollback,compose:openCompose,
      search:()=>{if(scrollbackOpen)pane?.querySelector<HTMLInputElement>('[aria-label="Find in earlier output"]')?.focus();else if(searching)closeSearch();else searching=true},
      copy:()=>void copy(),copyScreen:()=>void copyBuffer('screen'),selectText:openSelect,paste:()=>void readClipboard(),attach:chooseImages,interrupt,
      commands:()=>commandsOpen=true,prompts:opener=>{promptButton=opener;promptsOpen=true},openSkills,
      appearance:()=>appearanceOpen=true,history:()=>historyOpen=true,focus:()=>terminal?.focus(),
      get draft(){return !!composeDraft},insert:command=>void insertSaved(command),
      get state(){return connectionState},disconnect,reconnect:()=>void connection?.connect(),retryNow,takeOver,
      get maximised(){return maximised},maximise:toggleMaximised,
      get bracketed(){return terminal?.modes.bracketedPasteMode===true},
      canSend:()=>live&&!!connection?.canSend(),
      send:(data,paste=false)=>{
        if(!live||scrollbackOpen||!data)return false
        if(!paste)return !!connection?.text(data)
        const clean=sanitizePaste(data)
        if(!clean||pasteTooLarge(clean))return false
        return pasteRaw(clean,true)
      },
    }
  })
  const stateLabel = $derived(CONNECTION_WORDS[connectionState])
  // What the pane draws of its own. A session's page has its tools and its state, so there ('state') the header is back
  // only when the shell is not live, with the way to return, and all of it while the pane is maximised and stands alone.
  // Coming up it says so over the corner. So does a dropped connection: a header of its own would resize the shell twice.
  const coming = $derived(connectionState==='connecting'||connectionState==='resynchronising')
  const whole = $derived(chrome===true||(chrome==='state'&&maximised))
  const over = $derived(!whole&&connectionState==='reconnecting')
  const headed = $derived(whole||(chrome==='state'&&!live&&!coming))

  onMount(() => {
    if (!element) return
    const fit = new FitAddon()
    // Search decorations (highlight every match) are a proposed xterm API, so it is enabled here and nowhere else.
    const term = new Terminal({ cursorBlink:!matchMedia('(prefers-reduced-motion: reduce)').matches,fontFamily:fontFor('tight'),scrollback:5000,screenReaderMode:true,allowProposedApi:true,windowOptions:{},minimumContrastRatio:4.5 })
    terminal = term;dress(term);term.loadAddon(fit);search=new SearchAddon();term.loadAddon(search);searchResultsSub=search.onDidChangeResults(({resultIndex,resultCount})=>{if(!pattern)searchResults={resultIndex,resultCount}});finder=new PatternFinder(term,()=>searchDecorations(darkTheme));term.open(element)
    // A phone's autocorrect and suggestions replace text in xterm's hidden textarea without xterm forwarding the
    // replacement. Send the same bytes as typing, so every pane and Type in all panes see one corrected word.
    const helper=element.querySelector<HTMLTextAreaElement>('.xterm-helper-textarea')
    const replacement=helper&&terminalReplacement({textarea:helper,send:bytes=>{
      if(!alive||scrollbackOpen||!bytes)return
      if(connection?.text(bytes)&&!REPORT.test(bytes))report(bytes,false)
    }})
    const onBeforeInput=(event:Event)=>replacement?.beforeinput(event as InputEvent)
    const onReplacementInput=(event:Event)=>replacement?.input(event as InputEvent)
    const onReplacementKeydown=(event:Event)=>replacement?.keydown(event as KeyboardEvent)
    const onCompositionStart=()=>replacement?.compositionstart()
    const onCompositionEnd=()=>replacement?.compositionend()
    // Bubble phase: xterm queues its own composition send here, and the fallback must run after that send.
    if(helper){helper.addEventListener('beforeinput',onBeforeInput,true);helper.addEventListener('input',onReplacementInput,true);helper.addEventListener('keydown',onReplacementKeydown,true);helper.addEventListener('compositionstart',onCompositionStart,true);helper.addEventListener('compositionend',onCompositionEnd)}
    const stopScrolling=terminalScrolling(element,{
      enabled:()=>alive&&live&&!scrollbackOpen,
      mouseTracking:()=>term.modes.mouseTrackingMode!=='none',
      earlier:openScrollback,
    })
    const onPaste=(event:ClipboardEvent)=>{event.preventDefault();event.stopImmediatePropagation();const images=imageFiles(event.clipboardData?.items);if(images.length){void startUploads(images);return}paste(event.clipboardData?.getData('text/plain')||'',false,true)}
    element.addEventListener('paste',onPaste,true)
    term.attachCustomKeyEventHandler(event=>{
      if(event.type==='keydown')noteGesture()
      if(event.type==='keydown'&&suggestionKey(event))return false
      const shortcut=terminalShortcut(event,term.hasSelection(),mac,get(shortcuts))
      if(event.type==='keydown'&&event.shiftKey&&event.key==='PageUp'){event.preventDefault();openScrollback();return false}
      if(shortcut==='context-menu'){event.preventDefault();openKeyboardContext();return false}
      if(shortcut==='native-paste')return false
      if(shortcut==='copy'){event.preventDefault();void copy();return false}
      if(shortcut==='search'){event.preventDefault();if(searching)closeSearch();else searching=true;return false}
      return true
    })
    const selection=term.onSelectionChange(()=>{
      hasSelection=term.hasSelection()
      clearTimeout(selectionTimer);selectionTimer=undefined
      if(!copyOnSelect||!hasSelection)return
      // A drag fires selection changes on every row; copy once the selection settles.
      selectionTimer=setTimeout(()=>{
        selectionTimer=undefined
        if(!alive||!copyOnSelect)return
        const text=term.getSelection()
        if(!text)return
        void copyText(text).then(copied=>{if(!alive)return;feedback=copied?'Selection copied.':'Clipboard access was denied. Use your browser’s copy command.';restoreFocus()})
      },150)
    })
    // An agent may write to the clipboard only behind a fresh gesture or an explicit
    // Copy it; queries, reads and empty writes never touch it. OSC 8 stays off.
    const clipboard = term.parser.registerOscHandler(52, data => { handleOsc52(data); return true })
    const links = term.parser.registerOscHandler(8, () => true)
    // The add-on follows new output by itself; a pattern is looked for again once the output has settled.
    const refind=()=>{if(!searching||!pattern||!query)return;clearTimeout(searchAgain);searchAgain=setTimeout(()=>{searchResults=finder!.find(query)},200)}
    term.onWriteParsed(refind);term.onResize(refind)
    // The addresses on a line are found when the pointer is on it, from the rows round it: one over more than two rows is none.
    const modifier=(event:MouseEvent|KeyboardEvent)=>mac?event.metaKey:event.ctrlKey
    let hovered:{decorations:{underline:boolean;pointerCursor:boolean}}|undefined
    const mark=(on:boolean)=>{if(hovered&&hovered.decorations.underline!==on){hovered.decorations.underline=on;hovered.decorations.pointerCursor=on}}
    const onModifier=(event:KeyboardEvent)=>mark(modifier(event))
    window.addEventListener('keydown',onModifier,true);window.addEventListener('keyup',onModifier,true)
    const addresses=term.registerLinkProvider({provideLinks(line,done){
      const buffer=term.buffer.active,y=line-1,first=Math.max(0,y-2),rows:(ReturnType<typeof rowText>&{wrapped:boolean})[]=[]
      for(let n=first;n<=y+2;n++){const row=buffer.getLine(n);if(!row)break;rows.push({...rowText(row,term.cols),wrapped:row.isWrapped})}
      done(linksIn(rows,y-first).map(({url,from,to})=>{
        const link={range:{start:{x:rows[from.row].at[from.col]+1,y:first+from.row+1},end:{x:rows[to.row].at[to.col+1]??term.cols,y:first+to.row+1}},text:url,decorations:{underline:false,pointerCursor:false},
          activate:(event:MouseEvent)=>{if(modifier(event)&&event.button===0&&live&&!scrollbackOpen)pendingLink=new URL(url)},
          hover:(event:MouseEvent)=>{hovered=link;mark(modifier(event));if(element)element.title=`${mac?'Cmd':'Ctrl'}+click to open`},
          leave:()=>{if(hovered===link)hovered=undefined;element?.removeAttribute('title')}}
        return link
      }))
    }})
    // Queued observers, redraws and connection notifications can outlive this
    // pane during session removal. A disposed xterm has no render dimensions.
    function theme() {
      if (!alive) return
      const choice = document.documentElement.dataset.theme
      const dark = choice === 'dark' || !choice && matchMedia('(prefers-color-scheme: dark)').matches
      const colors:ITheme=paletteFor(paletteOn(get(look),session.agentId),dark)
      darkTheme=themeIsDark(colors)
      term.options.theme = colors
      terminalBackground=colors.background!
      terminalForeground=colors.foreground!
      if(element)element.style.backgroundColor=colors.background||''
      if(screenFrame)screenFrame.style.backgroundColor=colors.background||''
    }
    applyTheme=theme;theme()
    const observer = new MutationObserver(theme); observer.observe(document.documentElement,{attributes:true,attributeFilter:['data-theme']})
    const media = matchMedia('(prefers-color-scheme: dark)'); media.addEventListener('change',theme)
    // The first host redraw uses the ticket's grid. Transient status/layout
    // changes must not resize xterm before that redraw has been parsed.
    let frame = 0, clipFrame = 0, restoringGrid=false
    // The host is told a debounced size, never one it already has. Below 20×8 the
    // grid stays at the floor and its bottom rows (prompt, agent input) stay in view.
    const sender=new ResizeSender(size=>connection?.resize(size.cols,size.rows)??false);sizeSender=sender;sender.hold(holdSize)
    function grid():Size{const size=hostSize(term.cols,term.rows);if(size.cols!==term.cols||size.rows!==term.rows)term.resize(size.cols,size.rows);return size}
    // The host's height is read unrounded: clientHeight rounds 45.94 px up to 46, which left the last row a fraction past the foot.
    function clip(){cancelAnimationFrame(clipFrame);clipFrame=requestAnimationFrame(()=>{const shell=element?.querySelector<HTMLElement>('.xterm'),rendered=element?.querySelector('.xterm-screen');if(!alive||!element||!shell||!rendered)return;const over=Math.max(0,Math.ceil(rendered.getBoundingClientRect().height-Math.min(element.clientHeight,element.getBoundingClientRect().height)));shell.style.transform=over?`translateY(-${over}px)`:''})}
    // Above the floor this is exactly fit.fit(); at the floor the grid is resized once, to the floor.
    function fitted(){const proposed=fit.proposeDimensions();if(!proposed||isNaN(proposed.cols)||isNaN(proposed.rows))return;const size=hostSize(proposed.cols,proposed.rows);if(size.cols===proposed.cols&&size.rows===proposed.rows)fit.fit();else if(size.cols!==term.cols||size.rows!==term.rows)term.resize(size.cols,size.rows)}
    function resize() { if(!alive||!visible)return;cancelAnimationFrame(frame); frame=requestAnimationFrame(()=>{if (!alive || restoringGrid || !element?.clientWidth || !element.clientHeight) return;fitted();const size=grid();clip();sender.request(size);term.refresh(0,term.rows-1)}) }
    // One full repaint: a one-row size change makes tmux pass a real SIGWINCH to the app.
    // tmux repaints its own grid on every attach; a reattach or a return to the page also asks the app.
    // A return repaints only on a touch screen or after a long absence, never twice within 5 s (repaintOnReturn).
    let attached=false,hiddenAt:number|null=null,repaintedAt=-Infinity
    const coarse=matchMedia('(pointer:coarse)')
    function redraw(){if(alive&&connectionState==='live'){repaintedAt=performance.now();sender.nudge()}}
    const sizes = new ResizeObserver(resize); sizes.observe(element);fit.fit()
    fitTerminal=resize
    // Refresh after parsing and fitting so accessibility rows match full redraws.
    // The size asked for is fitted there and then: a layout change may still be waiting for its frame.
    connection = new TerminalConnection({nativeView,session:session.id,dimensions:()=>{if(!alive)return {cols:80,rows:24};if(visible&&element?.clientWidth&&element.clientHeight)fitted();const size=grid();clip();sender.known(size);restoringGrid=true;return size},renderer:{write:(bytes,reset,done)=>{if(!alive)return;if(reset)term.reset();term.write(bytes,()=>{if(!alive)return;term.refresh(0,term.rows-1);outputTick++;done()})}},onstate:(next,detail)=>{if(!alive)return;if(next!=='resynchronising'){restoringGrid=false;if(next==='live')resize()}generation++;held=noModifiers();resetSuggestions();if(next==='access_denied'){historyOpen=false;scrollbackOpen=false;selectOpen=false;selectModel='';pendingCopy=null};connectionState=next;if(next==='live'){if(attached)redraw();attached=true}message=detail;term.options.disableStdin=next!=='live';if(chrome&&visible&&next==='live'&&!scrollbackOpen&&!searching&&!pendingPaste&&!contextMenu&&!document.querySelector('dialog[open]')&&!focusHeldElsewhere())term.focus()}})
    term.options.disableStdin=true
    const input=term.onData((text)=>{
      if(scrollbackOpen)return
      if(relaying){pasteFired=true;pasteSent=pasteSent&&!!connection?.text(text);return}
      const value=withModifiers(text,activeModifiers(held));held=afterKey(held);const sent=!!connection?.text(value)
      const reportable=!REPORT.test(value)
      if(pasting){pasteFired=true;pasteSent=pasteSent&&sent}else if(sent&&reportable)report(value,false)
      if(!pasting&&reportable)trackInput(value)
    })
    const binary=term.onBinary((data)=>!scrollbackOpen&&connection?.send(Uint8Array.from(data,c=>c.charCodeAt(0)&255)))
    let dropped=false;const offline=()=>{dropped=true},online=()=>{if(dropped){dropped=false;connection?.reconnect()}else connection?.recover()},pageVisible=()=>{if(document.visibilityState!=='visible'){hiddenAt=performance.now();return}const now=performance.now(),hiddenFor=hiddenAt===null?0:now-hiddenAt;hiddenAt=null;resize();if(repaintOnReturn({hiddenFor,coarse:coarse.matches,sinceRepaint:now-repaintedAt}))redraw();connection?.recover()}
    window.addEventListener('online',online);window.addEventListener('offline',offline);document.addEventListener('visibilitychange',pageVisible)
    void connection.connect()
    return ()=>{alive=false;clearTimeout(suggestTimer);suggestTimer=undefined;sourcesAbort?.abort();sourcesAbort=undefined;stopScrolling();skillsLife?.abort();pendingCopy=null;staleUploads=null;for(const chip of uploads)chip.controller.abort();uploads=[];clearTimeout(selectionTimer);selectionTimer=undefined;element?.removeEventListener('paste',onPaste,true);if(helper){helper.removeEventListener('beforeinput',onBeforeInput,true);helper.removeEventListener('input',onReplacementInput,true);helper.removeEventListener('keydown',onReplacementKeydown,true);helper.removeEventListener('compositionstart',onCompositionStart,true);helper.removeEventListener('compositionend',onCompositionEnd)}searchResultsSub?.dispose();searchResultsSub=undefined;search?.dispose();search=undefined;fitTerminal=undefined;sizeSender=undefined;sender.dispose();connection?.dispose();connection=undefined;cancelAnimationFrame(frame);cancelAnimationFrame(clipFrame);sizes.disconnect();observer.disconnect();media.removeEventListener('change',theme);window.removeEventListener('online',online);window.removeEventListener('offline',offline);document.removeEventListener('visibilitychange',pageVisible);selection.dispose();input.dispose();binary.dispose();clipboard.dispose();addresses.dispose();clearTimeout(searchAgain);window.removeEventListener('keydown',onModifier,true);window.removeEventListener('keyup',onModifier,true);links.dispose();applyTheme=undefined;term.dispose();terminal=undefined}
  })
</script>

<svelte:window onclick={event=>{if(contextMenu&&event.target instanceof Node&&!menu?.contains(event.target))contextMenu=null;if(suggestionVisible&&event.target instanceof Element&&!event.target.closest('.suggestions'))dismissSuggestions()}} onblur={()=>contextMenu=null} onkeydown={escapeFrom} />
<section class="pane" class:maximised class:keyboard class:bare={!whole} bind:this={pane} onpointerdown={noteGesture} role={maximised?'dialog':'region'} aria-modal={maximised?true:undefined} tabindex="-1" aria-label={`${session.title} · Terminal on ${host}`} style={`--terminal-viewport:${viewportHeight}px;--terminal-top:${viewportTop}px;--terminal-font-size:${fontSize}px;--terminal-bg:${terminalBackground};--terminal-fg:${terminalForeground}`} data-connection-state={connectionState}>
  {#snippet note()}{@const words=message||(!whole&&coming?`${CONNECTION_WORDS[connectionState]}…`:'')}{#if words&&(chrome||connectionState!=='taken_over')}<p class="connection-message" class:settling={!whole&&coming} role="status">{words}</p>{/if}{/snippet}
  {#if headed}<header class:over><div class="identity"><span class="terminal-icon" aria-hidden="true">›_</span><strong>{session.title}</strong><span class="host" title={`${user ? user+'@' : ''}${host}`}>{user ? `${user}@` : ''}{host}</span></div><div class="controls"><span class="state" class:live><span aria-hidden="true">●</span> {stateLabel}</span>{#if live}<button type="button" onclick={()=>connection?.detach()}>Disconnect</button>{:else if connectionState==='taken_over'}<button type="button" class="continue" onclick={()=>void connection?.connect(true)}>Continue here</button>{:else if connectionState==='detached'}<button type="button" onclick={()=>void connection?.connect()}>Reconnect</button>{:else if connectionState==='reconnecting'}<button type="button" onclick={()=>connection?.recover()}>Retry now</button>{/if}{#if whole&&(onrename||onend||onarchive&&terminalArchivable(session.state))}<details class="session-menu"><summary>Manage</summary><div>{#if onrename}<button disabled={actionDisabled} onclick={event=>{event.currentTarget.closest('details')?.removeAttribute('open');onrename?.()}}>Rename</button>{/if}{#if onend}<button class="end" disabled={actionDisabled||!['creating','running','end_requested'].includes(session.state)} onclick={event=>{event.currentTarget.closest('details')?.removeAttribute('open');onend?.()}}>{session.state==='end_requested'?'Retry end request':'End session'}</button>{/if}{#if onarchive&&terminalArchivable(session.state)}<button disabled={archiveDisabled} onclick={event=>{event.currentTarget.closest('details')?.removeAttribute('open');onarchive?.()}}>Remove from history</button>{/if}</div></details>{/if}</div>{#if over}{@render note()}{/if}</header>{/if}
  {#if !(over&&headed)}{@render note()}{/if}
  {#if maximised}<p class="connection-message maximise-hint">{$keyLabels.maximise} restores the workspace. Tab inside the terminal remains a shell key.</p>{/if}
  {#snippet toolbar()}{#if whole}
    <div class="tools terminal-toolbar" aria-label="Terminal tools" use:edges>
      {#if onsessions&&(!sessionsVisible||maximised)}<button class="show-sessions" onclick={toggleSessions} aria-label="Show sessions" title="Show session sidebar"><span aria-hidden="true">›</span><span>Show sessions</span></button>{/if}
      <button onclick={()=>toggleScrollback()} aria-label="Earlier output" aria-pressed={scrollbackOpen} title={scrollbackOpen?"Back to live output":"Scroll earlier terminal output · Shift+PageUp"}><TerminalIcon name="history"/><span>Earlier output</span></button>
      <button bind:this={composeButton} onclick={openCompose} disabled={scrollbackOpen} aria-haspopup="dialog" aria-label={composeDraft?'Compose, unsent message kept':'Compose'} data-kept={composeDraft?'':undefined} title={composeDraft?'Your unsent message is kept. Open it to finish or send it.':'Write or dictate a message, then send it as one paste'}><TerminalIcon name="compose"/><span class="tool-label">Compose</span></button>
      <button onclick={()=>{if(scrollbackOpen)pane?.querySelector<HTMLInputElement>('[aria-label="Find in earlier output"]')?.focus();else if(searching)closeSearch();else searching=true}} aria-expanded={searching} aria-label="Search" title={`Search terminal output · ${$keyLabels.search}`}><TerminalIcon name="search"/><span class="tool-label">Search</span></button>
      <button onclick={()=>void copy()} aria-label="Copy selection" title="Copy selected output"><TerminalIcon name="copy"/><span class="tool-label">Copy</span></button>
      <button onclick={()=>void copyBuffer('screen')} disabled={scrollbackOpen} aria-label="Copy screen" title="Copy the visible screen"><TerminalIcon name="screen"/><span class="tool-label">Screen</span></button>
      <button onclick={openSelect} disabled={scrollbackOpen} aria-label="Select text" title="Select terminal text"><TerminalIcon name="select"/><span class="tool-label">Select text</span></button>
      <button onclick={()=>void readClipboard()} disabled={!live||scrollbackOpen} aria-label="Paste" title="Paste clipboard"><TerminalIcon name="paste"/><span class="tool-label">Paste</span></button>
      {#if uploadsSupported||uploadsOff}<button onclick={chooseImages} disabled={uploadsOff} aria-label="Attach image" title={uploadsOff?uploadsOffSentence:'Attach a PNG, JPEG, GIF or WebP image'}><TerminalIcon name="image"/><span class="tool-label">Attach</span></button>{#if uploadsOff}<span class="upload-off" role="status">Image uploads are off on this machine.</span>{/if}{/if}
      <span class="tool-divider" aria-hidden="true"></span>
      <button onclick={interrupt} disabled={!live||scrollbackOpen} aria-label="Interrupt shell" title="Interrupt · Ctrl+C"><TerminalIcon name="interrupt"/><span class="tool-label">Interrupt</span></button>
      <button onclick={()=>commandsOpen=true} aria-label="Saved commands" title="Your saved commands"><TerminalIcon name="commands"/><span>Commands</span></button>
      <button bind:this={promptButton} onclick={()=>promptsOpen=true} aria-haspopup="dialog" aria-label="Prompts" title="Insert one of your saved prompts"><span>Prompts</span></button>
      {#if session.tool}<button onclick={openSkills} disabled={!!skillsOff} aria-haspopup="dialog" aria-label="Skills" title={skillsOff||'Insert a skill into the agent'}><span>Skills</span></button>{/if}
      {#if session.tool && session.tool !== 'shell'}<button onclick={()=>buddyOpen=true} aria-haspopup="dialog" title="Suggested system and personal skills for this task">Suggested skills</button>{/if}
      <span class="tool-space"></span>
      <button onclick={()=>appearanceOpen=true} aria-label="Appearance" title="Theme, text size and cursor"><TerminalIcon name="appearance"/><span class="tool-label">Appearance</span></button>
      <button onclick={()=>historyOpen=true} aria-label="Recent history" title="Find saved shell commands or read terminal output"><TerminalIcon name="history"/><span class="tool-label">History</span></button>
      {#if !headerTheatre}<button onclick={()=>theatre=!theatre} aria-pressed={theatre} aria-label={theatre?'Exit theatre view':'Theatre view'} title={theatre?'Restore session panel':'Wide terminal · theatre view'}><TerminalIcon name="theatre"/></button>{/if}
      <button onclick={toggleMaximised} aria-pressed={maximised} aria-label={maximised?'Restore size':'Maximise'} title={maximised?'Restore size':'Maximise terminal'}><TerminalIcon name="expand"/></button>
    </div>
  {/if}{/snippet}
  {#snippet keycap(item:VirtualKey)}
    <button class="keycap" class:key-enter={item.value==='\r'} class:key-escape={item.value==='\x1b'} class:key-interrupt={item.value==='\x03'} type="button" disabled={!live||scrollbackOpen} onpointerdown={e=>e.preventDefault()} use:keycapAction={item.value} aria-label={item.aria??`Send ${item.label}`} title={item.title}>{#if item.icon}<TerminalIcon name={item.icon}/>{:else}{item.label}{/if}</button>
  {/snippet}
  {#snippet keys()}
    <div class="key-tray" data-floating-clearance={landscape ? undefined : ''}>
      {#if keysOpen}
        <!-- The second row: every other key, one group at a time. It is a row of its own above the first, so the keys a
             thumb reaches most stay where they were. -->
        <div class="key-row key-more" id="terminal-extra-keys" role="group" aria-label="More terminal keys">
          <div class="key-tabs" role="group" aria-label="Key groups">
            {#each keyGroups as group (group.id)}<button class="key-tab" type="button" aria-pressed={keyGroup===group.id} onpointerdown={e=>e.preventDefault()} onclick={()=>chooseKeyGroup(group.id)} aria-label={group.title} title={group.title}>{group.tab}</button>{/each}
          </div>
          <!-- svelte-ignore a11y_no_noninteractive_tabindex (a row that scrolls sideways must be reachable by keyboard, even while its keys are disabled) -->
          <div class="tools key-scroll" role="group" aria-label={`${shownGroup.title} keys`} tabindex="0" use:edges>
            {#each shownGroup.keys as item (item.value)}{@render keycap(item)}{/each}
          </div>
        </div>
      {/if}
      <div class="key-row">
        <!-- svelte-ignore a11y_no_noninteractive_tabindex (a row that scrolls sideways must be reachable by keyboard, even while its keys are disabled) -->
        <div class="tools mobile-keys" role="group" aria-label="Terminal extra keys" tabindex="0" use:edges>
          {#each barKeys.slice(0,BAR_KEYS_BEFORE_MODIFIERS) as item (item.value)}{@render keycap(item)}{/each}
          {#each modifiers as mod (mod.name)}<button class="keycap key-modifier" type="button" disabled={!live||scrollbackOpen} aria-pressed={held[mod.name]!=='off'} data-modifier={held[mod.name]} onpointerdown={e=>e.preventDefault()} onclick={()=>tapModifierKey(mod.name)} aria-label={modifierLabel(mod.name)} title={mod.title}>{mod.name}</button>{/each}
          {#each barKeys.slice(BAR_KEYS_BEFORE_MODIFIERS) as item (item.value)}{@render keycap(item)}{/each}
        </div>
        <!-- The arrows and the second row's button do not scroll away. -->
        <div class="key-fixed" role="group" aria-label="Arrow keys">
          {#each arrowKeys as item (item.value)}{@render keycap(item)}{/each}
          <button class="keycap key-more-toggle" type="button" aria-pressed={keysOpen} aria-expanded={keysOpen} aria-controls="terminal-extra-keys" onpointerdown={e=>e.preventDefault()} onclick={toggleKeys} aria-label={keysOpen?'Hide extra keys':'More terminal keys'} title="Enter, Home, End, symbols, Ctrl combinations and F1–F12"><TerminalIcon name="keyboard"/></button>
        </div>
      </div>
    </div>
  {/snippet}
  <!-- A phone held sideways puts the tools and the extra keys side by side, so the screen keeps the rows. -->
  {#if landscape}<div class="tool-rows">{@render toolbar()}{@render keys()}</div>{:else}{@render toolbar()}{/if}
  {#if searching}<form class="find" onsubmit={e=>e.preventDefault()}><input aria-label="Find in terminal" placeholder="Find in terminal" bind:this={searchInput} bind:value={query} maxlength="200" autocomplete="off" spellcheck="false" oninput={e=>{query=e.currentTarget.value;find()}} onkeydown={e=>{if(e.key==='Enter'){e.preventDefault();const step=e.shiftKey?'previous':'next';setTimeout(()=>find(step),0) /* let the key's default finish so xterm keeps the selection to advance from */}}} /><button type="button" class="pattern" aria-label="Search by pattern" title="Search by pattern (a regular expression)" aria-pressed={pattern} onclick={()=>{clearSearch();pattern=!pattern;find();searchInput?.focus()}}>.*</button><span class="found" class:bad={!!query&&!!patternError(query,pattern)} role="status">{searchStatus}</span><button type="button" aria-label="Previous match" title="Previous match (Shift+Enter)" disabled={!query||searchResults.resultCount<=0} onclick={()=>find('previous')}><TerminalIcon name="arrowUp"/></button><button type="button" aria-label="Next match" title="Next match (Enter)" disabled={!query||searchResults.resultCount<=0} onclick={()=>find('next')}><TerminalIcon name="arrowDown"/></button><button type="button" aria-label="Close search" title="Close search (Esc)" onclick={closeSearch}>✕</button></form>{/if}
  {#if feedback}<p class="connection-message" role="status">{feedback}</p>{/if}
  {#if staleUploads}<div class="agent-copy" role="status"><span>{staleReason==='scrollback'?'Uploaded. Return to live output before inserting. Paste the path:':'Uploaded, but the connection changed; nothing was inserted. Paste the path:'} <code>{staleUploads.join(' ')}</code></span><button type="button" onclick={()=>void copyStaleUpload()}>Copy path</button><button type="button" onclick={()=>staleUploads=null}>Dismiss</button></div>{/if}
  {#if pendingCopy}<div class="agent-copy" role="status"><span>The agent copied {formatCopySize(pendingCopy.bytes)}.</span><button type="button" onclick={()=>void copyPending()}>Copy it</button><button type="button" onclick={()=>pendingCopy=null}>Dismiss</button></div>{/if}
  <input class="upload-input" bind:this={fileInput} type="file" accept="image/png,image/jpeg,image/gif,image/webp" multiple tabindex="-1" aria-hidden="true" onchange={pickedImages} />
  <div class="screen-frame" bind:this={screenFrame} role="group" aria-label="Terminal screen drop area" ondragenter={dragFiles} ondragover={dragFiles} ondragleave={leaveFiles} ondrop={dropFiles}><div class="screen" class:reading={scrollbackOpen} inert={scrollbackOpen} bind:this={element} role="region" aria-label="Remote terminal screen" oncontextmenu={openContext}></div>{#if scrollbackOpen}<OutputScrollback session={session.id} onclose={()=>void closeScrollback()}/>{/if}{#if suggestionsOpen&&touch}<CommandSuggestions suggestions={sourceSuggestions} typed={typedLine.trimStart()} active={activeSuggestion} edge={suggestEdge} onaccept={acceptSuggestion}/>{/if}{#if draggingFiles}<div class="drop-overlay" aria-hidden="true">Drop an image to upload.</div>{/if}{#if uploads.length}<div class="upload-chips">{#each uploads as chip (chip.id)}<UploadChip name={chip.name} size={chip.size} oncancel={()=>cancelUpload(chip.id)}/>{/each}</div>{/if}</div>
  {#if suggestionsOpen&&!touch}<CommandSuggestions suggestions={sourceSuggestions} typed={typedLine.trimStart()} active={activeSuggestion} position={suggestPosition} font={suggestFont} ghost={suggestGhost} onaccept={acceptSuggestion}/>{/if}
  {#if !landscape}{@render keys()}{/if}
  {#if whole}<footer data-floating-clearance>{#if footnote}<span class="approvals">{footnote}</span>{/if}<span class="link-state">{scrollbackOpen?'Reading earlier output · your live shell keeps running':live?'Connected privately · input goes directly to this shell':'Input paused · disconnected keystrokes are never replayed'}</span><button type="button" disabled={!live} onclick={()=>void closeScrollback()}>Focus terminal</button></footer>{/if}
{#if contextMenu}<div class="clipboard-menu" role="menu" aria-label="Terminal actions" tabindex="-1" bind:this={menu} use:focusMenu style={`left:${contextMenu.x}px;top:${contextMenu.y}px`} onkeydown={contextKey}><button role="menuitem" disabled={!hasSelection} onclick={()=>{contextMenu=null;void copy()}}>Copy selection</button><button role="menuitem" disabled={scrollbackOpen} onclick={()=>{contextMenu=null;void copyBuffer('screen')}}>Copy screen</button><button role="menuitem" disabled={scrollbackOpen} onclick={()=>{contextMenu=null;void copyBuffer('50')}}>Copy last 50 lines</button><button role="menuitem" disabled={scrollbackOpen} onclick={()=>{contextMenu=null;void copyBuffer('200')}}>Copy last 200 lines</button><button role="menuitem" disabled={scrollbackOpen} onclick={()=>{contextMenu=null;void copyBuffer('all')}}>Copy all</button><button role="menuitem" disabled={scrollbackOpen} onclick={()=>{contextMenu=null;openSelect()}}>Select text…</button><button role="menuitem" disabled={!live} onclick={()=>{contextMenu=null;void readClipboard()}}>Paste</button><button role="menuitem" onclick={()=>{contextMenu=null;commandsOpen=true}}>Saved commands…</button><button role="menuitem" onclick={()=>{contextMenu=null;historyOpen=true}}>Command history…</button><button role="menuitem" onclick={()=>{contextMenu=null;openScrollback()}}>Earlier output…</button><button role="menuitem" onclick={()=>{contextMenu=null;appearanceOpen=true}}>Appearance…</button>{#if onsessions}<button role="menuitem" onclick={()=>{contextMenu=null;toggleSessions()}}>{sessionsVisible&&!maximised?'Hide sessions':'Show sessions'}</button>{/if}<button role="menuitem" onclick={closeContext}>Close menu</button></div>{/if}
</section>

{#if buddyOpen}<WorkspaceDialog title="Suggested skills" onclose={()=>buddyOpen=false}><label class="buddy-task"><span>What are you working on?</span><input type="text" maxlength="200" bind:value={buddyTask} placeholder="For example: review the login form" autocomplete="off"/></label><SkillBuddy context={{sessionId:session.id,task:buddyTask}} disabled={!live} oninsert={insertPrompt}/></WorkspaceDialog>{/if}
{#if appearanceOpen}<WorkspaceDialog title="Terminal appearance" placement="drawer" onclose={()=>appearanceOpen=false}><TerminalAppearance agentId={session.agentId} {host}/></WorkspaceDialog>{/if}
{#if commandsOpen}<CommandLibrary onclose={()=>commandsOpen=false} oninsert={item=>void insertSaved(item.command)} canInsert={live} context={`${user?user+'@':''}${host} · ${session.title}`}/>{/if}
{#if skillsOpen}<SkillPicker data={skillData} loading={skillsLoading} error={skillsError} tool={toolName(session.tool)} onrefresh={()=>void loadSkills()} onpick={skill=>void pickSkill(skill)} onclose={()=>void closeSkills()} onretry={()=>void loadSkills()}/>{/if}
{#if historyOpen}<CommandHistory session={session.id} context={`${user?user+'@':''}${host} · ${session.title}`} supported={historySupported} canInsert={live} onclose={()=>historyOpen=false} oninsert={(text,run)=>void insertHistory(text,run)} onoutput={openScrollback}/>{/if}
{#if composeOpen}<TerminalCompose bind:draft={composeDraft} {live} bracketed={composeBracketed} target={session.tool ? toolName(session.tool) : 'the shell'} onsend={(text,enter)=>void sendComposed(text,enter)} onclose={()=>{composeOpen=false;if(touch)composeButton?.focus({preventScroll:true});else restoreFocus()}} />{/if}
{#if promptsOpen}<PromptPicker opener={promptButton ?? null} sheet={landscape ? false : touch} context={{ branch: session.worktreeBranch || '', folder: session.worktreePath || session.dir || '', sessionTitle: session.title }} oninsert={result=>void insertPrompt(result.text)} onclose={()=>{promptsOpen=false;restoreFocus()}} />{/if}
{#if pendingLink}<ConfirmDialog title="Open this link?" body={`It opens ${pendingLink.host} in a new tab.`} confirmLabel="Open link" onconfirm={openLink} oncancel={()=>{pendingLink=null;void tick().then(restoreFocus)}}><code class="address">{pendingLink.href}</code></ConfirmDialog>{/if}
{#if pendingPaste}<ConfirmDialog title={pendingPaste.execute?'Run this command in the active terminal?':'Paste into the remote shell?'} body={pendingPaste.execute?`Send this command to ${host} · ${session.title} and press Enter. Be at a shell prompt; an open program receives terminal input instead.`:'This text contains multiple lines, control characters, or a large block. It may execute commands immediately.'} details={confirmDetails(pendingPaste.text,pendingPaste.execute)} confirmLabel={pendingPaste.execute?'Run command':'Paste text'} onconfirm={confirmPaste} oncancel={()=>{const running=pendingPaste?.execute;pendingPaste=null;if(!running)terminal?.focus()}} />{/if}
{#if selectOpen}<TerminalSelectText text={selectModel} onclose={closeSelect}/>{/if}

<style>
  .pane {display:flex;flex-direction:column;position:relative;min-height:0;min-width:0;overflow:hidden;border:1px solid var(--line);border-radius:12px;background:var(--card)}
  .pane>header,.pane>.tools,.pane>.key-tray,.pane>footer,.pane>.connection-message {flex-shrink:0}
  header {display:flex;align-items:center;justify-content:space-between;gap:8px;padding:7px 12px;background:var(--bg);border-bottom:1px solid var(--line)}
  .identity,.controls {display:flex;align-items:center;gap:8px;min-width:0}
  .identity {flex:1;flex-wrap:wrap;column-gap:6px;row-gap:1px}
  .identity strong {font-size:0.875rem;min-width:0;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
  .terminal-icon {font:700 1rem var(--mono);color:var(--accent-text)}
  .host {font-size:0.875rem;color:var(--muted);max-width:160px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
  .controls {flex-shrink:0}
  .state {font-size:0.875rem;color:var(--muted);white-space:nowrap}
  .state.live {color:var(--good)}
  button {font:inherit;font-size:0.875rem;background:var(--card);color:var(--ink);border:1px solid var(--line);border-radius:8px;padding:6px 10px;min-height:32px;cursor:pointer;white-space:nowrap}
  button:disabled {opacity:.45;cursor:default}
  button.continue {background:var(--accent);color:var(--accent-ink);border-color:var(--accent)}
  .tools {display:flex;gap:6px;align-items:center;flex-wrap:nowrap;overflow-x:auto;min-width:0;scrollbar-width:thin;padding:6px 10px;border-bottom:1px solid var(--line);font-size:0.875rem}
  .tools>button {flex-shrink:0}
  .upload-off {font-size:0.875rem;color:var(--muted);white-space:nowrap;align-self:center}
  .terminal-toolbar button[data-kept]{position:relative}.terminal-toolbar button[data-kept]::after{content:'';position:absolute;top:5px;right:5px;width:8px;height:8px;border-radius:50%;background:var(--accent-text)}
  .terminal-toolbar{background:var(--bg);padding:4px 8px;gap:2px}.terminal-toolbar button{display:flex;align-items:center;gap:6px;border-color:transparent;background:transparent;font-size:0.875rem;padding:6px 8px;min-height:32px}.terminal-toolbar button:hover:not(:disabled){background:var(--card);border-color:var(--line)}.tool-space{flex:1}.tool-divider{height:16px;width:1px;background:var(--line);margin:0 4px;flex-shrink:0}
  /* One line at any width, so finding never changes the terminal's height (a resize would start the search again). */
  .find {position:relative;display:flex;gap:4px;align-items:center;min-width:0;padding:5px 8px;border-bottom:1px solid var(--line)}
  .find input {flex:0 1 320px;min-width:0;height:30px;min-height:0;box-sizing:border-box;padding:0 10px;font-size:0.875rem}
  .found {flex:none;min-width:76px;margin-right:auto;padding:0 6px;color:var(--ink-soft);font-size:0.875rem;white-space:nowrap;font-variant-numeric:tabular-nums}
  /* Under the bar, over the terminal: in the bar it leaves a narrow pane no field, and a line of its own would resize the shell. */
  .find .found.bad {position:absolute;z-index:3;top:calc(100% + 4px);left:8px;padding:4px 10px;border:1px solid var(--line-strong);border-radius:6px;background:var(--card);color:var(--bad)}
  .find button {flex:none;display:grid;place-items:center;width:30px;height:30px;min-height:0;padding:0;border:0;border-radius:6px;background:none;color:var(--ink-soft);cursor:pointer}
  .find button:hover:not(:disabled) {color:var(--ink);background:var(--tint)}
  .find .pattern {font:600 0.875rem var(--mono)}.find .pattern[aria-pressed=true] {color:var(--ink);background:var(--tint);box-shadow:inset 0 0 0 1px var(--line-strong)}
  .find button:disabled {opacity:0.45;cursor:default}
  .tools button:hover:not(:disabled) {border-color:var(--accent);background:var(--tint)}
  .tools button[aria-pressed=true] {border-color:var(--accent);color:var(--accent-text)}
  /* The on-screen keys: one row that stays, and a second row above it when it is open. Each row is a part that scrolls
     sideways beside a part that does not, so the arrows and the group buttons are always in view. They show on a
     narrow window and on any touch screen, whatever its width: a tablet has no Esc or arrow keys either. */
  .key-tray {display:none;min-width:0;flex-shrink:0;border-top:1px solid var(--line);background:var(--bg)}
  .key-row {display:flex;align-items:stretch;min-width:0}
  .key-row+.key-row {border-top:1px solid var(--line)}
  .key-row>.tools {flex:1 1 auto;min-width:0;border:0;background:transparent}
  .key-fixed,.key-tabs {display:flex;flex:none;align-items:center;gap:4px;padding:2px 4px}
  .key-fixed {border-left:1px solid var(--line)}
  .key-tabs {border-right:1px solid var(--line)}
  .keycap,.key-tab {display:inline-flex;flex:none;align-items:center;justify-content:center;min-width:40px;min-height:36px;padding:4px 9px;font:600 .875rem var(--mono);line-height:1;-webkit-user-select:none;user-select:none;-webkit-touch-callout:none;touch-action:manipulation}
  .key-tray button:hover:not(:disabled) {border-color:var(--accent);background:var(--tint)}
  .key-tab {color:var(--muted)}
  .key-tab[aria-pressed=true],.key-more-toggle[aria-pressed=true] {border-color:var(--accent);color:var(--accent-text);background:var(--tint)}
  /* A modifier that is on is filled; one that is locked also carries a bar along its foot. The selectors are this
     specific so the label keeps its own colour over the row's rule for a pressed button, hovered or not. */
  .key-tray .tools .key-modifier[aria-pressed=true],.key-tray .tools .key-modifier[aria-pressed=true]:hover:not(:disabled) {background:var(--accent);border-color:var(--accent);color:var(--accent-ink)}
  .key-tray .tools .key-modifier[data-modifier=locked] {box-shadow:inset 0 -3px 0 var(--accent-ink);text-decoration:underline;text-underline-offset:3px}
  /* A row that scrolls sideways fades at the end that hides more keys, at any width. A mask only reads a colour's
     opacity, so the opaque stop is the ink token and no literal colour is added. */
  .key-row>.tools:global(.more-end) {-webkit-mask-image:linear-gradient(to right,var(--ink) calc(100% - 28px),transparent);mask-image:linear-gradient(to right,var(--ink) calc(100% - 28px),transparent)}
  .key-row>.tools:global(.more-start) {-webkit-mask-image:linear-gradient(to left,var(--ink) calc(100% - 28px),transparent);mask-image:linear-gradient(to left,var(--ink) calc(100% - 28px),transparent)}
  .key-row>.tools:global(.more-start.more-end) {-webkit-mask-image:linear-gradient(to right,transparent,var(--ink) 28px,var(--ink) calc(100% - 28px),transparent);mask-image:linear-gradient(to right,transparent,var(--ink) 28px,var(--ink) calc(100% - 28px),transparent)}
  .key-row>.tools:focus-visible {outline:2px solid var(--focus);outline-offset:-2px}
  /* Action keys carry a pastel wash so they stand out from the typing keys without shouting. */
  .key-tray .tools > .key-enter {border-color:color-mix(in srgb,var(--good) 45%,var(--line));background:color-mix(in srgb,var(--good) 18%,var(--card));color:var(--good)}
  .key-tray .tools > .key-escape {border-color:color-mix(in srgb,var(--warn) 45%,var(--line));background:color-mix(in srgb,var(--warn) 18%,var(--card));color:var(--warn)}
  .key-tray .tools > .key-interrupt {border-color:color-mix(in srgb,var(--bad) 45%,var(--line));background:color-mix(in srgb,var(--bad) 10%,var(--card));color:var(--bad)}
  .key-tray .tools > :is(.key-enter,.key-escape,.key-interrupt):hover:not(:disabled) {border-color:currentColor}
  .upload-input {display:none}
  .buddy-task {display:grid;gap:4px;margin-bottom:12px;font-size:14px;color:var(--ink-soft)}
  .buddy-task input {width:100%;box-sizing:border-box;color:var(--ink);font:inherit}
  @media(pointer:coarse) {.buddy-task input {min-height:44px}}
  .screen-frame {position:relative;flex:1;height:0;min-height:0;min-width:0;overflow:hidden;padding:12px 12px 8px 16px}
  /* A desk pane has its own header and border, and two panes side by side at 1440 px must still hold 80 columns. */
  .pane.bare .screen-frame {padding:8px 8px 6px 8px}
  .screen {height:100%;min-height:0;min-width:0;overflow:hidden;padding:0}
  .drop-overlay {position:absolute;inset:6px;z-index:4;display:grid;place-items:center;border:1px dashed var(--accent);border-radius:8px;background:color-mix(in srgb,var(--bg) 88%,transparent);color:var(--ink);font-size:0.875rem;pointer-events:none}
  .upload-chips {position:absolute;top:8px;right:8px;z-index:3;display:grid;gap:6px;max-width:min(260px,calc(100% - 16px));max-height:calc(100% - 48px);overflow:auto;pointer-events:none}
  .screen.reading {visibility:hidden}
  .screen :global(.xterm) {height:100%;padding:0}
  .screen :global(.xterm-viewport) {overscroll-behavior:contain}
  /* xterm's own sheet paints this layer black: in the light theme it showed as a dark band under the last row. */
  .screen :global(.xterm .xterm-viewport) {background-color:transparent}
  .screen :global(.xterm-screen) {touch-action:pinch-zoom}
  /* A desk's pane coming up says so over its corner, and only if it takes a while: a line of its own would move the text down
     and back, and resize the shell twice. */
  .connection-message.settling {position:absolute;z-index:2;top:6px;right:8px;max-width:calc(100% - 16px);box-sizing:border-box;padding:4px 10px;border:1px solid var(--line);border-radius:6px;pointer-events:none;animation:settling 0.15s 0.5s both}
  header.over {position:absolute;z-index:3;top:6px;right:8px;max-width:min(440px,calc(100% - 16px));box-sizing:border-box;flex-direction:column;align-items:flex-end;gap:4px;padding:6px 8px 6px 12px;border:1px solid var(--line);border-radius:8px;background:var(--card);animation:settling 0.15s 0.5s both}
  header.over .identity {display:none}
  header.over .connection-message {padding:0;border:0;background:none;color:var(--ink-soft)}
  @keyframes settling {from {opacity:0} to {opacity:1}}
  .connection-message {max-height:72px;overflow:auto;padding:6px 12px;margin:0;font-size:0.875rem;background:var(--tint);border-bottom:1px solid var(--line)}
  .agent-copy {display:flex;align-items:center;flex-wrap:wrap;gap:8px;padding:6px 12px;font-size:0.875rem;background:var(--tint);border-bottom:1px solid var(--line)}
  .agent-copy span {flex:1;min-width:0;overflow-wrap:anywhere}
  .address {display:block;max-height:160px;overflow:auto;padding:10px 12px;border:1px solid var(--line);border-radius:8px;background:var(--bg);font:0.875rem/1.5 var(--mono);overflow-wrap:anywhere}
  .agent-copy code {font-size:0.875rem}
  .agent-copy button {font-size:0.875rem;min-height:28px;padding:4px 8px}
  @media(pointer:coarse) {.agent-copy button {min-width:40px;min-height:40px}}
  footer {padding:4px 12px;border-top:1px solid var(--line);display:flex;gap:12px;justify-content:space-between;align-items:center;font-size:0.875rem;color:var(--muted)}
  footer button {font-size:0.875rem;min-height:28px;padding:4px 8px}
  /* The session screen's Approvals line (Ask me or YOLO), first in the footer. */
  .approvals {color:var(--ink-soft);font-size:0.875rem;white-space:nowrap}
  footer .link-state {flex:1;min-width:0}
  .session-menu {position:relative}
  .session-menu>summary {cursor:pointer;font-size:0.875rem;min-height:32px;padding:6px 8px;border:1px solid var(--line);border-radius:8px;list-style:none}
  .session-menu>summary::-webkit-details-marker {display:none}
  .session-menu>div {position:absolute;right:0;top:calc(100% + 4px);min-width:150px;display:grid;gap:4px;padding:6px;border:1px solid var(--line);border-radius:8px;background:var(--card);box-shadow:var(--shadow);z-index:10}
  .session-menu button {text-align:left}
  .end {color:var(--bad)}
  .clipboard-menu {position:fixed;z-index:110;min-width:180px;max-height:calc(100dvh - 16px);overflow:auto;padding:6px;display:grid;gap:4px;border:1px solid var(--line);border-radius:8px;background:var(--card);box-shadow:0 8px 30px rgb(0 0 0 / .2)}
  .clipboard-menu button {text-align:left}
  .pane.maximised {position:fixed;inset:12px calc(12px + env(safe-area-inset-right,0px)) auto calc(12px + env(safe-area-inset-left,0px));bottom:auto;height:calc(var(--terminal-viewport,100dvh) - 24px);z-index:90}
  /* Phones (narrow, or a touch screen held sideways; see PHONE_SCREEN in sizing.ts): every row of chrome is one line, so the screen keeps the height. */
  @media(max-width:650px),(max-height:500px) and (pointer:coarse) and (orientation:landscape) {
    header {padding:2px 4px 2px 8px}
    .identity {flex-wrap:nowrap}
    .identity strong {font-size:0.875rem;flex:0 1 auto}
    .terminal-icon {display:none}
    .host {flex:0 1 auto;min-width:0;max-width:none;font-size:0.875rem}
    .controls {gap:4px}
    .state {font-size:0.875rem}
    .controls>button,.session-menu>summary {font-size:0.875rem;padding:5px 7px;min-height:30px}
    .tools {padding:2px 4px;gap:4px}
    .tools button {min-height:32px;font-size:0.875rem;padding:5px 8px}
    .terminal-toolbar .tool-label{display:none}.terminal-toolbar{padding:2px 4px}.terminal-toolbar button{padding:6px;min-width:30px}.terminal-toolbar .tool-divider{margin:0 2px}.terminal-toolbar .tool-space{display:none}
    .key-tray {display:block}
    /* Rows that scroll sideways fade at the end that hides more controls. */
    .tools:global(.more-end) {-webkit-mask-image:linear-gradient(to right,#000 calc(100% - 36px),transparent);mask-image:linear-gradient(to right,#000 calc(100% - 36px),transparent)}
    .tools:global(.more-start) {-webkit-mask-image:linear-gradient(to left,#000 calc(100% - 36px),transparent);mask-image:linear-gradient(to left,#000 calc(100% - 36px),transparent)}
    .tools:global(.more-start.more-end) {-webkit-mask-image:linear-gradient(to right,transparent,#000 36px,#000 calc(100% - 36px),transparent);mask-image:linear-gradient(to right,transparent,#000 36px,#000 calc(100% - 36px),transparent)}
    .mobile-keys:focus-visible,.key-scroll:focus-visible {outline:2px solid var(--focus);outline-offset:-2px}
    .screen-frame {padding:4px}
    footer {font-size:0.875rem;padding:2px 8px}
    footer span {max-width:75%}
    footer button {font-size:0.875rem;min-height:24px}
    /* While the on-screen keyboard is open the terminal already has focus. */
    .pane.keyboard>footer {display:none}
    .connection-message {font-size:0.875rem;max-height:55px}
    .pane.maximised {inset:0;top:var(--terminal-top,0px);height:var(--terminal-viewport,100dvh);border-radius:0}
    .pane.maximised footer {padding-bottom:max(2px,env(safe-area-inset-bottom))}
  }
  @media(pointer:coarse) {.find input {height:44px;font-size:1rem}.find button,.tools button,.controls>button,.session-menu>summary,.session-menu button,.clipboard-menu button,.key-tray button,footer button {min-width:44px;min-height:44px}.key-tray {display:block}}
  /* Every touch target is 44 × 44 px, and on phones the rows lose their padding instead. A phone held upright keeps its header,
     toolbar and key rows at 40 × 40 px: terminal-phone.e2e.mjs holds each of those rows to 42 px (a 44 px target would make
     them 45), and the menus and footer, which are not rows of that cap, are 44. */
  @media(max-width:650px) and (pointer:coarse),(max-height:500px) and (pointer:coarse) and (orientation:landscape) {header,.tools,.terminal-toolbar {padding-top:0;padding-bottom:0}.key-fixed,.key-tabs {padding-top:0;padding-bottom:0}footer {padding-top:0;padding-bottom:0}}
  /* Sideways: tools and extra keys share one row, and the footer gives its line to the screen (the state stays in the header). */
  @media(max-height:500px) and (pointer:coarse) and (orientation:landscape) {
    .tool-rows {display:flex;flex-shrink:0;min-width:0;border-bottom:1px solid var(--line)}
    .tool-rows>.tools {flex:1 1 50%;min-width:0;border-bottom:0}
    .tool-rows>.key-tray {flex:1 1 50%;min-width:0}
    .tool-rows>.key-tray {border-top:0;border-left:1px solid var(--line)}
    .pane>footer {display:none}
    /* The 44 px rows leave a keyboard-open screen two pixels short of its fourth row. */
    .pane.keyboard .screen-frame {padding-top:2px;padding-bottom:2px}
    /* With the keyboard open there are too few rows for the header; it returns when the keyboard closes. */
    .pane.keyboard>header {display:none}
  }
  /* A short window owes its height to the shell, however narrow: trim the chrome's padding and keep the status on one
     line so the terminal keeps enough rows to lay out. */
  @media(max-height:500px) {
    .pane>header,.terminal-toolbar,footer {padding-top:0;padding-bottom:0}
    footer .link-state {white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
  }
  /* The Alt+Shift+M advice is for a hardware keyboard; the Restore size button stays. */
  @media(hover:none) and (pointer:coarse) {.maximise-hint {display:none}}
</style>
