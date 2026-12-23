import type { ITheme } from '@xterm/xterm'
export type TerminalPalette = { id:string; name:string; detail:string; colors:ITheme }
const ansi={red:'#e06c75',green:'#98c379',yellow:'#e5c07b',blue:'#61afef',magenta:'#c678dd',cyan:'#56b6c2',white:'#dfe4eb',brightRed:'#f28b94',brightGreen:'#b3dc98',brightYellow:'#f1d697',brightBlue:'#91c8ff',brightMagenta:'#d9a0ef',brightCyan:'#85d9df',brightWhite:'#ffffff'}
export const terminalPalettes:TerminalPalette[]=[
 {id:'moss',name:'Moss',detail:'The green-black of reet’s own pages',colors:{...ansi,blue:'#7fb3d9',background:'#191c18',foreground:'#e6e8dd',cursor:'#f0986b',selectionBackground:'#3d4a38',black:'#191c18',brightBlack:'#949b8c'}},
 {id:'midnight',name:'Midnight',detail:'Cool, clear, focused',colors:{...ansi,background:'#101820',foreground:'#dce5ef',cursor:'#7dd3fc',selectionBackground:'#33485e',black:'#101820',brightBlack:'#7f91a7'}},
 {id:'dusk',name:'Dusk',detail:'Violet, after hours',colors:{background:'#1f1b2e',foreground:'#e4def5',cursor:'#f0c987',selectionBackground:'#453d63',black:'#1f1b2e',brightBlack:'#9a92b5',red:'#f0808f',green:'#8fd6a8',yellow:'#f0c987',blue:'#9db4ff',magenta:'#d59bf0',cyan:'#7fd0d8',white:'#e4def5',brightRed:'#ff9dab',brightGreen:'#adeac1',brightYellow:'#fadca8',brightBlue:'#bccbff',brightMagenta:'#e4bbf7',brightCyan:'#a3e3e9',brightWhite:'#ffffff'}},
 {id:'fjord',name:'Fjord',detail:'Slate blue and sea light',colors:{background:'#22303c',foreground:'#dbe6ee',cursor:'#e6cd8f',selectionBackground:'#3f566a',black:'#22303c',brightBlack:'#93a7b8',red:'#ec8f94',green:'#a3cfa0',yellow:'#e6cd8f',blue:'#86bbe0',magenta:'#cfa3da',cyan:'#84cbcb',white:'#dbe6ee',brightRed:'#f7aeb1',brightGreen:'#bfe2bc',brightYellow:'#f2dfb0',brightBlue:'#abd3ef',brightMagenta:'#e0c0e8',brightCyan:'#a9dfdf',brightWhite:'#ffffff'}},
 {id:'graphite',name:'Graphite',detail:'A quiet engineering desk',colors:{...ansi,background:'#1c1e22',foreground:'#e4e4e7',cursor:'#fb923c',selectionBackground:'#454047',black:'#1c1e22',brightBlack:'#93939e'}},
 {id:'ember',name:'Ember',detail:'Warm charcoal and copper',colors:{...ansi,background:'#211b17',foreground:'#eee3d5',cursor:'#fdba74',selectionBackground:'#5a4031',black:'#211b17',brightBlack:'#a89787'}},
 {id:'paper',name:'Paper',detail:'Crisp ink, soft daylight',colors:{background:'#fbf9f5',foreground:'#292621',cursor:'#a94313',selectionBackground:'#e6d4bf',black:'#292621',red:'#aa263d',green:'#286137',yellow:'#80560a',blue:'#1c5c98',magenta:'#7d3690',cyan:'#146878',white:'#c5c0b8',brightBlack:'#756b61',brightRed:'#a72336',brightGreen:'#287042',brightYellow:'#93620b',brightBlue:'#176bad',brightMagenta:'#8b3ba1',brightCyan:'#167488',brightWhite:'#ffffff'}},
 {id:'contrast',name:'High contrast',detail:'White on black, bright colours',colors:{background:'#000000',foreground:'#ffffff',cursor:'#ffff00',selectionBackground:'#3a4fd0',black:'#000000',brightBlack:'#b8b8b8',red:'#ff8080',green:'#5cff5c',yellow:'#ffff66',blue:'#8cb8ff',magenta:'#ff8cff',cyan:'#5cffff',white:'#ffffff',brightRed:'#ffa6a6',brightGreen:'#a0ffa0',brightYellow:'#ffffa8',brightBlue:'#b8d4ff',brightMagenta:'#ffb8ff',brightCyan:'#a8ffff',brightWhite:'#ffffff'}}
]
export type CursorShape='block'|'bar'|'underline'
/** What Follow the app gives, and what a theme that no longer exists falls back to. */
export function paletteFor(id:string,dark:boolean):ITheme{
 const named=(wanted:string)=>terminalPalettes.find(item=>item.id===wanted)?.colors
 return named(id)??named(dark?'moss':'paper')!
}

// A palette can be light while the application theme is dark, and vice versa, so the highlight follows the
// terminal's own background.
export function themeIsDark(colors:ITheme):boolean{
 const hex=(colors.background||'#000000').replace('#','')
 const n=parseInt(hex.length===3?hex.split('').map(c=>c+c).join(''):hex,16)
 const r=(n>>16)&255,g=(n>>8)&255,b=n&255
 return (0.2126*r+0.7152*g+0.0722*b)/255<0.5
}

// Search highlights are backgrounds only: xterm keeps the text colour, so a dark theme needs a dark highlight to
// stay readable, and the light Paper theme a light one.
export function searchDecorations(dark:boolean){
 return dark
  ? {matchBackground:'#5b4a12',matchBorder:'#e7c66e',matchOverviewRuler:'#e7c66e',activeMatchBackground:'#8a5a12',activeMatchBorder:'#ffd27a',activeMatchColorOverviewRuler:'#ffd27a'}
  : {matchBackground:'#e7c66e',matchBorder:'#b38a2a',matchOverviewRuler:'#b38a2a',activeMatchBackground:'#fc9c54',activeMatchBorder:'#211b17',activeMatchColorOverviewRuler:'#fc9c54'}
}
