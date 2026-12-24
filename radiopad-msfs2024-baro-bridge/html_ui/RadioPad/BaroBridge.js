(() => {
  const marker = '__rpPfdBaroBridgeV2';
  const query = 'RadioPad.BaroBridge.V2.Query';
  const replyName = 'RadioPad.BaroBridge.V2.Reply';
  const tag = 'RadioPad.BaroBridge.V2';
  const norm = s => String(s || '').trim().replace(/\s+/g,' ').toUpperCase().slice(0,40);
  const visible = e => {
    if (!e || !e.getClientRects().length) return false;
    const c = window.getComputedStyle(e);
    return c.visibility === 'visible' && c.display !== 'none';
  };
  function sample() {
    const safe = {pfd:null, mode:'unknown', text:'', key4:'', key10:'', stockC172:false};
    const pfds = document.querySelectorAll('wtg1000-pfd');
    if (pfds.length !== 1) return safe;
    const p = safe.pfd = pfds[0];
    const boxes = Array.from(p.querySelectorAll('.pressure-box')).filter(visible);
    if (boxes.length === 1) {
      safe.text = norm(boxes[0].textContent);
      if (/^STD\s*BARO$/.test(safe.text)) safe.mode = 'std';
      else if (/^(?:\d{3,4}\s*HPA|\d{2}\.\d{2}\s*(?:IN|INHG))$/.test(safe.text)) safe.mode = 'numeric';
    }
    const bars = Array.from(p.querySelectorAll('.softkeys-container')).filter(visible);
    if (bars.length === 1 && bars[0].children.length === 12) {
      const label = i => {
        const tab=bars[0].children[i];
        if (!tab.classList.contains('softkey-tab') || !visible(tab)) return '';
        const item=tab.querySelector('.softkey-tab-label');
        return visible(item) ? norm(item.textContent) : '';
      };
      safe.key4=label(3);
      safe.key10=label(9);
    }
    try {
      const title=norm(SimVar.GetSimVarValue('TITLE','string'));
      safe.stockC172=title==='C172SP G1000 PASSENGERS';
    } catch (_) {}
    return safe;
  }
  function start() {
    if (window[marker]) return;
    window[marker]=true;
    const l=RegisterCommBusListener();
    let ticket=null, busy=false;
    const normalizeReply=(q,s,status,stage,armed)=>({
      nonce:q.nonce, kind:tag, mode:s.mode, text:s.text, key4:s.key4, key10:s.key10,
      stockC172:s.stockC172, status, stage, armed
    });
    const send=(q,s,status,stage='',armed=false)=>{
      Promise.resolve(l.callSimConnect(replyName,JSON.stringify(normalizeReply(q,s,status,stage,armed))))
        .catch(e=>console.warn('RadioPad BARO Bridge reply failed',e));
    };
    const modeOK=s=>s.mode==='std'||s.mode==='numeric';
    const fresh=q=>Number.isFinite(q.deadline)&&q.deadline>=Date.now()&&q.deadline<=Date.now()+2200;
    l.on(query,raw=>{
      if(typeof raw!=='string'||raw.length>320)return;
      let q;
      try{q=JSON.parse(raw.replace(/\0+$/,'').trim());}catch(_){return;}
      if(!q||typeof q.nonce!=='string'||!/^[0-9a-f]{24}$/.test(q.nonce))return;
      const s=sample();
      if(q.op==='read'){send(q,s,'read');return;}
      if(q.op==='prepare'){
        ticket=null;
        if(!busy && fresh(q) && s.stockC172 && modeOK(s) && s.key4==='PFD OPT' &&
           s.key10!=='STD BARO' && typeof s.pfd.onInteractionEvent==='function'){
          ticket={id:q.nonce, expires:q.deadline, before:s};
          send(q,s,'prepared','ready',true);
        }else send(q,s,'blocked','needs stock C172 and main PFD menu');
        return;
      }
      if(q.op!=='toggle')return;
      if(busy||!ticket||q.ticket!==ticket.id||!fresh(q)||ticket.expires<Date.now()){
        send(q,s,'blocked','expired or missing one-use ticket');return;
      }
      const t=ticket;ticket=null;
      const basis=(now)=>now.stockC172 && now.pfd===t.before.pfd &&
        now.mode===t.before.mode && now.text===t.before.text;
      if(!basis(s)||s.key4!=='PFD OPT'||s.key10==='STD BARO'){
        send(q,s,'blocked','PFD or menu changed after prepare');return;
      }
      const until=Math.min(t.expires,q.deadline,Date.now()+1200);
      busy=true;
      const finish=(snap,status,stage)=>{busy=false;send(q,snap,status,stage);};
      const press=(p,i)=>p.onInteractionEvent(['AS1000_PFD_SOFTKEYS_'+i]);
      try{press(s.pfd,4);}catch(_){finish(sample(),'unconfirmed','PFD Opt dispatch');return;}
      const menuUntil=Date.now()+500;
      function waitMenu(){
        const now=sample();
        if(Date.now()>until||!basis(now)){finish(now,'blocked','STD key not sent: PFD changed or expired');return;}
        if(now.key10!=='STD BARO'||now.key4==='PFD OPT'){
          if(Date.now()>=menuUntil){finish(now,'blocked','STD key not sent: menu label not confirmed');return;}
          setTimeout(waitMenu,30);return;
        }
        try{press(now.pfd,10);}catch(_){finish(sample(),'unconfirmed','STD key dispatch');return;}
        const want=t.before.mode==='std'?'numeric':'std';
        function confirm(){
          const after=sample();
          if(!after.stockC172||after.pfd!==t.before.pfd||Date.now()>until){
            finish(after,'unconfirmed','mode transition not confirmed');return;
          }
          if(after.mode===want){finish(after,'toggled','PFD confirmed');return;}
          setTimeout(confirm,30);
        }
        setTimeout(confirm,30);
      }
      setTimeout(waitMenu,30);
    });
    console.log('RadioPad MSFS 2024 BARO Bridge 0.3.0 ready');
  }
  if(typeof RegisterCommBusListener==='function'){start();return;}
  if(typeof Include==='undefined'||typeof Include.addScript!=='function'){
    console.warn('RadioPad BARO Bridge: SDK script loader unavailable');return;
  }
  Include.addScript('/JS/Services/CommBus.js');
  let tries=0;
  const timer=setInterval(()=>{
    if(typeof RegisterCommBusListener==='function'){clearInterval(timer);start();}
    else if(++tries>=50){clearInterval(timer);console.warn('RadioPad BARO Bridge: CommBus unavailable');}
  },100);
})();
