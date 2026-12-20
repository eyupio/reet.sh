import test from 'node:test'
import assert from 'node:assert/strict'
import { gafferEfforts, gafferStartedSession, gafferStartedCount, gafferMessageBytes, gafferMessageId, gafferSendKey, gafferTurnLabel, newerGafferTurn, parseGafferTurn, readGafferReceipt, writeGafferReceipt } from './gafferChat.ts'

test('pending receipt storage separates accounts/scopes and never writes message text', () => {
 const values=new Map();globalThis.sessionStorage={getItem:key=>values.get(key)??null,setItem:(key,value)=>values.set(key,value),removeItem:key=>values.delete(key)}
 const receipt={conversationId:'a'.repeat(32),id:'b'.repeat(32),revision:7,text:'private message and a secret'}
 writeGafferReceipt(1,'session-a',receipt)
 assert.equal([...values.values()].some(v=>v.includes(receipt.text)),false)
 assert.deepEqual(readGafferReceipt(1,'session-a'),{conversationId:receipt.conversationId,id:receipt.id,revision:7})
 assert.equal(readGafferReceipt(2,'session-a'),null);assert.equal(readGafferReceipt(1,'session-b'),null)
 writeGafferReceipt(1,'session-a',null);assert.equal(readGafferReceipt(1,'session-a'),null)
})
test('malformed and unavailable storage cannot create a send request',()=>{
 globalThis.sessionStorage={getItem:()=>'{bad'};assert.equal(readGafferReceipt(1,''),null)
 globalThis.sessionStorage={getItem:()=>JSON.stringify({conversationId:'wrong',id:'b'.repeat(32),revision:1})};assert.equal(readGafferReceipt(1,''),null)
 globalThis.sessionStorage={getItem:()=>{throw Error('blocked')},setItem:()=>{throw Error('blocked')},removeItem:()=>{throw Error('blocked')}}
 assert.equal(readGafferReceipt(1,''),null);assert.doesNotThrow(()=>writeGafferReceipt(1,'',null))
})
test('Enter sends; Shift or Alt Enter adds a line; a composing IME never sends', () => {
 const key=extra=>({key:'Enter',shiftKey:false,altKey:false,isComposing:false,...extra})
 assert.equal(gafferSendKey(key()),true)
 assert.equal(gafferSendKey(key({shiftKey:true})),false)
 assert.equal(gafferSendKey(key({altKey:true})),false)
 assert.equal(gafferSendKey(key({isComposing:true})),false)
 assert.equal(gafferSendKey(key({key:'a'})),false)
 assert.equal(gafferSendKey(key({key:'Escape'})),false)
})
test('request ids use the server shape and prompts count UTF-8 bytes',()=>{
 const a=gafferMessageId(),b=gafferMessageId();assert.match(a,/^[a-f0-9]{32}$/);assert.notEqual(a,b)
 assert.equal(gafferMessageBytes('☕'.repeat(2667)),8001)
})
test('an older running update cannot reopen a completed reply',()=>{
 const done={id:'a',state:'completed',updatedAt:4};assert.equal(newerGafferTurn(done,{id:'a',state:'running',updatedAt:5}),done)
 assert.equal(newerGafferTurn(done,{id:'a',state:'completed',updatedAt:2}),done)
 assert.equal(gafferTurnLabel({...done,cut:true}),'Reply limit reached')
})
test('stream updates are bound to the expected conversation and receipt',()=>{
 const turn={id:'t',conversationId:'c',prompt:'Hi',answer:'Hello',state:'running',updatedAt:1}
 assert.deepEqual(parseGafferTurn(JSON.stringify(turn),'c','t'),turn)
 assert.throws(()=>parseGafferTurn(JSON.stringify(turn),'other','t'))
 assert.throws(()=>parseGafferTurn(JSON.stringify({...turn,state:'unknown'}),'c','t'))
})
test('a session Gaffer started is read from its tool answer, and nothing else is', () => {
 const result=JSON.stringify({state:'started',session:{id:'s1',agent_id:'m1',title:'Tidy',machine:'laptop',agent:'opencode'},href:'https://reet.example/sessions?agent=m1&session=s1'})
 assert.deepEqual(gafferStartedSession({name:'reet_start_agent_session',state:'ran',result}),{id:'s1',agentId:'m1',title:'Tidy',machine:'laptop',tool:'opencode',href:'/sessions?agent=m1&session=s1'})
 assert.equal(gafferStartedSession({name:'reet_start_agent_session',state:'failed',result:'No machine'}),null)
 assert.equal(gafferStartedSession({name:'reet_list_tags',state:'ran',result}),null)
 assert.equal(gafferStartedSession({name:'reet_start_agent_session',state:'ran',result:'{bad'}),null)
 assert.equal(gafferStartedSession({name:'reet_start_agent_session',state:'ran',result:JSON.stringify({state:'starting',where:'vm',request_id:'x'})}),null)
 assert.equal(gafferStartedSession({name:'reet_start_agent_session',state:'ran',result:JSON.stringify({state:'failed',sentence:'No.'})}),null)
})

test('a provider kind offers the efforts the server accepts for it', () => {
 assert.deepEqual(gafferEfforts('anthropic').map(([v]) => v), ['', 'low', 'medium', 'high', 'xhigh', 'max'])
 assert.deepEqual(gafferEfforts('openai_compatible').map(([v]) => v), ['', 'none', 'low', 'medium', 'high'])
 assert.equal(gafferEfforts('openai', 'Provider default · high')[0][1], 'Provider default · high')
})

test('started work is counted once per session, and a failed or starting answer is not counted',()=>{
 const started=id=>({name:'reet_start_agent_session',state:'ran',result:JSON.stringify({state:'started',session:{id,agent_id:'m1'}})})
 const starting={name:'reet_start_agent_session',state:'ran',result:JSON.stringify({state:'starting'})}
 const failed={name:'reet_start_agent_session',state:'failed',result:'No machine'}
 assert.equal(gafferStartedCount([]),0)
 assert.equal(gafferStartedCount([{tools:[starting,failed]},{}]),0)
 assert.equal(gafferStartedCount([{tools:[starting,started('s1')]},{tools:[started('s1'),started('s2')]}]),2)
 assert.equal(gafferStartedCount([{tools:[started('s1'),{name:'reet_start_outcome',state:'ran'},{name:'reet_start_outcome',state:'failed'}]}]),2)
})
