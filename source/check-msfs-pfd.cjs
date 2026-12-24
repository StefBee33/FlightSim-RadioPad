// SPDX-FileCopyrightText: 2026/2027 StefBee33
// SPDX-License-Identifier: GPL-3.0-or-later
// See LICENSE and LICENSE-NOTICE.md; for the SimConnect additional permission see SIMCONNECT-EXCEPTION.txt.

const fs=require('node:fs'),vm=require('node:vm'),assert=require('node:assert/strict');
const script=fs.readFileSync('radiopad-msfs2024-baro-bridge/html_ui/RadioPad/BaroBridge.js','utf8');
function tester() {
 let callback,reply,presses=[],mode='numeric',text='1035 HPA', menu='main',title='C172SP G1000 Passengers',broken=false;
 const rectangle=()=>[{}];
 const tabs=Array.from({length:12},(_,i)=>({
  getClientRects:rectangle,classList:{contains:()=>true},
  querySelector:()=>({getClientRects:rectangle,textContent:menu==='main'&&i===3?'PFD Opt':menu==='baro'&&i===9?'STD Baro':''})
 }));
 const bar={getClientRects:rectangle,children:tabs};
 const pfd={querySelectorAll:s=>s==='.pressure-box'?[{getClientRects:rectangle,textContent:text}]:[bar],
  onInteractionEvent(args){
    presses.push(args[0]);
    if(args[0].endsWith('_4')){ if(!broken)menu='baro'; }
    else if(args[0].endsWith('_10')&&menu==='baro'){mode=mode==='numeric'?'std':'numeric';text=mode==='std'?'STD BARO':'1035 HPA';menu='main';}
 }};
 const timers=[];let now=Date.now();
 const SimVar={GetSimVarValue(k){assert.equal(k,'TITLE');return title}};
 const listener={on:(q,f)=>callback=f,callSimConnect:(q,x)=>{reply=JSON.parse(x)}};
 const c={window:{getComputedStyle:()=>({display:'block',visibility:'visible'})},document:{querySelectorAll:()=>[pfd]},
  RegisterCommBusListener:()=>listener,SimVar,Date:{now:()=>now},setTimeout:(f,ms)=>timers.push(()=>{now+=ms;f();}),console};
 vm.runInNewContext(script,c);
 const nonce='1234567890abcdefabcdefab';
 function send(op, extra={}) {
  callback(JSON.stringify({op,nonce,deadline:now+1500,...extra}));
  let count=25;while(timers.length&&count-->0)timers.shift()();
  return reply;
 }
 return {send,presses,setMenu:x=>menu=x,setAircraft:x=>title=x,markBroken:()=>broken=true,nonce};
}
let t=tester();
assert.equal(t.send('read').mode,'numeric');
assert.equal(t.send('toggle',{ticket:t.nonce}).status,'blocked');
assert.equal(t.presses.length,0);
assert(t.send('prepare').armed);
assert.equal(t.send('toggle',{ticket:t.nonce}).mode,'std');
assert.equal(t.send('toggle',{ticket:t.nonce}).status,'blocked');
assert(t.send('prepare').armed);
let s=t.send('toggle',{ticket:t.nonce});assert.equal(s.mode,'numeric'); assert.equal(s.text,'1035 HPA');
assert.equal(t.presses.length,4);
t=tester();t.setMenu('other');assert(!t.send('prepare').armed);assert.equal(t.presses.length,0);
t=tester();t.setAircraft('Unsupported aircraft');assert(!t.send('prepare').armed);assert.equal(t.presses.length,0);
t=tester();assert(t.send('prepare').armed);t.setAircraft('Unsupported aircraft');assert.equal(t.send('toggle',{ticket:t.nonce}).status,'blocked');assert.equal(t.presses.length,0);
t=tester();assert(t.send('prepare').armed);assert.equal(t.send('toggle',{ticket:t.nonce,deadline:0}).status,'blocked');assert.equal(t.presses.length,0);
t=tester();assert(t.send('prepare').armed);t.markBroken();assert.equal(t.send('toggle',{ticket:t.nonce}).status,'blocked');assert.equal(t.presses.length,1);
console.log('PASS: bidirectional readback, repeat-event rejection, identity and menu guards (no ground/speed dependency), no key 10 on failed menu.');
