# SPDX-FileCopyrightText: 2026/2027 StefBee33
# SPDX-License-Identifier: GPL-3.0-or-later
# See LICENSE and LICENSE-NOTICE.md.

import os,json,base64,subprocess,re,threading,zipfile,tempfile,sys,time,statistics
from http.server import BaseHTTPRequestHandler,ThreadingHTTPServer
from urllib.parse import urlsplit,parse_qs
from playwright.sync_api import sync_playwright,expect
prefix='sim/cockpit2/radios/actuators/'
ns=[prefix+n for n in ('com1_frequency_hz_833','com1_standby_frequency_hz_833','com2_frequency_hz_833','com2_standby_frequency_hz_833','nav1_frequency_hz','nav1_standby_frequency_hz','nav2_frequency_hz','nav2_standby_frequency_hz')]+['sim/aircraft/view/acf_ICAO','sim/aircraft/view/acf_relative_path']
ns += [prefix+n for n in ('audio_selection_com1','audio_selection_com2','audio_com_selection','audio_selection_com_auto')]
xpdr_ns=[prefix+'transponder_code',prefix+'transponder_mode']
ident_ref='sim/cockpit2/radios/indicators/transponder_id'
ident_command='sim/transponder/transponder_ident'
ident_active=0
dme_names=[prefix+'DME_slave_source',prefix+'dme_frequency_hz','sim/cockpit2/radios/indicators/dme_nav_id','sim/cockpit2/radios/indicators/dme_has_dme','sim/cockpit2/radios/indicators/dme_dme_distance_nm']
dme_test=os.environ.get('DME_TEST')=='1'
baro_test=os.environ.get('BARO_TEST')=='1'
baro_refs=['sim/cockpit2/gauges/actuators/barometer_setting_in_hg_pilot','sim/cockpit2/gauges/actuators/barometer_setting_is_std_pilot']
std_command='sim/instruments/barometer_std'
baro_pressure,baro_std=30.56,0
commands=['sim/radios/'+n+'_standy_flip' for n in ('com1','com2','nav1','nav2')]
b64=lambda s:base64.b64encode(s.encode()).decode()
v=[122800,121500,121500,122800,10840,10810,11395,10820,b64('C172'),b64('Aircraft/Laminar Research/Cessna 172 SP/Cessna_172SP_G1000.acf'),1,0.001,1,0,6,0,1234,1]
dme_mode=0
dme_freq=10840
writes=[]
fail=False
bench=os.environ.get('MODE_BENCH')=='1'
auto=os.environ.get('AUTO_SIM')=='1'
caps_status=200
slow_poll=threading.Event()
poll_started=threading.Event()
release_poll=threading.Event()
class H(BaseHTTPRequestHandler):
 def log_message(self,*a):pass
 def reply(self,x,n=200):
  b=json.dumps({'data':x}).encode();self.send_response(n);self.send_header('Content-Length',str(len(b)));self.end_headers();self.wfile.write(b)
 def do_GET(self):
  u=urlsplit(self.path)
  if u.path=='/api/capabilities':
   b=json.dumps({'api':{'versions':['v1','v3']},'x-plane':{'version':'12.4.4'}}).encode()
   self.send_response(caps_status);self.send_header('Content-Length',str(len(b)));self.end_headers();self.wfile.write(b);return
  if u.query:
   cmd=u.path.endswith('/commands');ls=commands if cmd else ns
   if parse_qs(u.query)['filter[name]']==xpdr_ns:
    return self.reply([dict(id=47+i,name=n,value_type='int') for i,n in enumerate(xpdr_ns)])
   if parse_qs(u.query)['filter[name]']==[ident_ref]:
    return self.reply([dict(id=62,name=ident_ref,value_type='int')])
   if parse_qs(u.query)['filter[name]']==[ident_command]:
    return self.reply([dict(id=111,name=ident_command)])
   if parse_qs(u.query)['filter[name]']==dme_names:
    return self.reply([dict(id=49+i,name=n,value_type=['int','int','data','int','float'][i]) for i,n in enumerate(dme_names)] if dme_test else [])
   if parse_qs(u.query)['filter[name]']==baro_refs:
    return self.reply([dict(id=60+i,name=n,value_type=['float','int'][i]) for i,n in enumerate(baro_refs)] if baro_test else [])
   if parse_qs(u.query)['filter[name]']==[std_command]:
    return self.reply([dict(id=110,name=std_command)] if baro_test else [])
   assert parse_qs(u.query)['filter[name]']==ls
   return self.reply([dict(id=(101+i) if cmd else (31+i+(2 if i>=10 else 0)),name=n,value_type='data' if not cmd and i in (8,9) else 'int') for i,n in enumerate(ls)])
  id=int(u.path.split('/')[-2])
  if id==62:return self.reply(ident_active)
  if id in (60,61):return self.reply([baro_pressure,baro_std][id-60])
  i=id-31
  if i==0 and slow_poll.is_set():
   slow_poll.clear();poll_started.set()
   if not release_poll.wait(2):raise AssertionError('mock poll not released')
  if bench: time.sleep(.025)
  if i>=18:
   id,dist={10840:('SPL',1.7),11395:('AMS',2.87)}.get(dme_freq,('',0))
   return self.reply([dme_mode,dme_freq,b64(id),int(bool(id)),dist][i-18])
  self.reply(v[i])
 def do_PATCH(self):
  global dme_mode,dme_freq,baro_pressure
  if self.path.endswith('/60/value'):
   assert baro_test and not baro_std
   baro_pressure=json.loads(self.rfile.read(int(self.headers['Content-Length'])))['data']
   writes.append(('baro',baro_pressure));return self.reply(None)
  i=int(self.path.split('/')[-2])-31
  assert i in (1,3,5,7,12,13,14,16,17,18)
  n=json.loads(self.rfile.read(int(self.headers['Content-Length'])))['data']
  writes.append(('set',i,n))
  if fail:return self.reply(None,409)
  if i==18:
   dme_mode=n
   if n!=2:dme_freq=v[4+n*2]
   return self.reply(None)
  if i==14:
   v[12+i-14]=1
   if n==7: v[13]=1
   else: v[13]=0
   if n==7: v[12]=0 # force restoration on forward switch, too
  v[i]=n;self.reply(None)
 def do_POST(self):
  global dme_freq,baro_pressure,baro_std,ident_active
  if self.path.endswith("/111/activate"):
   assert json.loads(self.rfile.read(int(self.headers["Content-Length"])))=={"duration":0}
   assert v[17] in (2,3) and ident_active==0
   ident_active=1;writes.append(("ident",));return self.reply(None)
  if self.path.endswith('/110/activate'):
   assert baro_test
   assert json.loads(self.rfile.read(int(self.headers['Content-Length'])))=={'duration':0}
   baro_std=1-baro_std
   baro_pressure=29.92125 if baro_std else 30.61
   writes.append(('std',));return self.reply(None)
  i=(int(self.path.split('/')[-2])-101)*2
  assert json.loads(self.rfile.read(int(self.headers['Content-Length'])))=={'duration':0}
  writes.append(('swap',i));v[i],v[i+1]=v[i+1],v[i]
  if i==4+dme_mode*2 and dme_mode!=2:dme_freq=v[i]
  self.reply(None)
srv=ThreadingHTTPServer(('127.0.0.1',8086),H);threading.Thread(target=srv.serve_forever,daemon=True).start()
p=subprocess.Popen([sys.argv[1] if len(sys.argv)>1 else './trial-linux','-sim','auto' if auto else 'xp'],stdout=subprocess.PIPE,stderr=subprocess.PIPE,text=True)
try:
 url=next(s.strip() for s in iter(p.stdout.readline,'') if s.startswith('http://'))
 with sync_playwright() as pw:
  b=pw.chromium.launch(executable_path=os.environ.get('CHROMIUM','/tmp/chromium'),args=['--no-sandbox','--disable-gpu','--single-process'])
  page=b.new_page();page.goto(url)
  page.on('dialog',lambda d:d.accept())
  # Chromium headless defaults to Num Lock off. Send the on-state key/code pair.
  cdp=page.context.new_cdp_session(page)
  def digit(k):
   for state in ('keyDown','keyUp'):
    cdp.send('Input.dispatchKeyEvent',dict(type=state,code='Numpad'+k,key=k,windowsVirtualKeyCode=96+int(k),isKeypad=True))
  rows=page.locator('.row')
  status=page.locator('#status')
  expect(rows.nth(1)).to_contain_text('122.800')
  if os.environ.get('COM833_TEST')=='1':
   page.get_by_role('button',name='Arm',exact=True).click()
   expect(page.get_by_role('button',name='Disarm')).to_be_enabled()
   com=rows.nth(0).locator('.num')
   for k in '122820':digit(k)
   page.keyboard.press('NumpadEnter')
   expect(com.last).to_have_class('num rejected')
   assert not writes
   for k in '122815':digit(k)
   page.keyboard.press('NumpadEnter')
   expect(com.last).to_have_text('122.815')
   for k in '132980':digit(k)
   page.keyboard.press('NumpadAdd')
   expect(com.first).to_have_text('132.980')
   expect(com.last).to_have_text('122.800')
   assert writes==[('set',1,122815),('set',1,132980),('swap',0)],writes
   print('PASS: 8.33 kHz Enter and + through the browser and X-Plane API; invalid channel sends no write.')
   b.close();sys.exit(0)
  if baro_test:
   q=page.locator('.baro-row')
   expect(q).to_contain_text('BARO')
   left,right=q.locator('.num').first,q.locator('.num').last
   expect(left).to_have_text('30.56 inHg')
   expect(right).to_have_text('1035 hPa')
   page.get_by_role('button',name='Arm',exact=True).click()
   expect(page.get_by_role('button',name='Disarm')).to_be_enabled()
   q.click()
   digit('4')
   page.keyboard.press('NumpadAdd')
   expect(right).to_have_text('4 hPa')
   expect(right).to_have_class(re.compile('rejected'))
   assert not writes
   page.keyboard.press('Backspace')
   for k in '1013':digit(k)
   page.keyboard.press('NumpadAdd')
   expect(left).to_have_text('1013 hPa')
   expect(right).to_have_text('29.91 inHg')
   expect(q.locator('.baro-status')).to_have_text('')
   assert len(writes)==1 and abs(writes[0][1]*33.863886667-1013)<.001
   for k in '9229':digit(k)
   page.keyboard.press('NumpadEnter')
   expect(right).to_have_text('9229 inHg')
   expect(right).to_have_class(re.compile('rejected'))
   assert len(writes)==1
   digit('2')
   expect(right).to_have_text('2 inHg')
   for k in '922':digit(k)
   expect(right).to_have_text('2922 inHg')
   assert len(writes)==1
   for _ in range(4): page.keyboard.press('Backspace')
   for k in '9229':digit(k)
   page.keyboard.press('NumpadEnter')
   page.keyboard.press('Backspace')
   expect(right).to_have_text('922 inHg')
   for _ in range(3): page.keyboard.press('Backspace')
   expect(right).to_have_text('29.91 inHg')
   assert len(writes)==1
   page.keyboard.press('NumpadSubtract')
   assert len(writes)==1
   page.keyboard.down('NumpadSubtract')
   expect(q.locator('.hold-led')).to_be_visible(timeout=1400)
   assert len(writes)==1
   page.keyboard.up('NumpadSubtract')
   expect(q.locator('.baro-status')).to_have_text('STD')
   label=q.locator('.radio-name').bounding_box()
   std=q.locator('.baro-status').bounding_box()
   assert std['y'] >= label['y']+label['height']-1 and abs(std['x']-label['x'])<=1, (label,std)

   expect(right).to_have_text('29.92 inHg')
   assert writes[-1]==('std',)
   page.keyboard.press('NumpadSubtract')
   assert len(writes)==2
   page.keyboard.down('NumpadSubtract')
   expect(q.locator('.hold-led')).to_be_visible(timeout=1400)
   assert len(writes)==2
   page.keyboard.up('NumpadSubtract')
   expect(q.locator('.baro-status')).to_have_text('')
   expect(right).to_have_text('30.61 inHg')
   assert writes[1:]==[('std',),('std',)]
   assert writes[1:]==[('std',),('std',)]
   for k in '1020':digit(k)
   page.keyboard.press('NumpadEnter')
   expect(right).to_have_text('1020 inHg')
   expect(right).to_have_class(re.compile('rejected'))
   page.keyboard.press('NumpadAdd')
   expect(right).not_to_have_text('1020 hPa')
   expect(right).to_have_text(re.compile(r'^\d{3,4} hPa$'))
   expect(right).not_to_have_class(re.compile('editing|rejected'))
   assert len(writes)==3, writes
   confirmed=right.inner_text()
   page.keyboard.press('NumpadEnter')
   expect(right).to_have_text(confirmed)
   assert len(writes)==3
   for k in '1020':digit(k)
   page.keyboard.press('NumpadEnter')
   expect(right).to_have_text('1020 hPa')
   expect(right).not_to_have_class(re.compile('editing'))
   assert len(writes)==4 and abs(writes[-1][1]*33.863886667-1020)<.001
   b.close();print('PASS: BARO browser entry, confirmed unit swap, STD toggle on release both ways, simulator-owned restored pressure');sys.exit(0)
  if dme_test:
   dme=page.locator('.dme-row')
   expect(dme).to_contain_text('SPL 1.7 NM')
   mode=dme.locator('#dme-mode')
   rx=rows.nth(0).locator('.rx-on')
   def green_mode(name):
    expect(mode).to_have_text(name)
    expect(mode).to_have_css('color',rx.evaluate('el => getComputedStyle(el).color'))
   green_mode('NAV1')
   page.get_by_role('button',name='Arm',exact=True).click()
   expect(page.get_by_role('button',name='Disarm')).to_be_enabled()
   dme.click()
   page.keyboard.press('NumpadAdd')
   expect(dme).to_contain_text('AMS 2.9 NM')
   green_mode('NAV2')
   assert writes==[('set',18,1)]
   page.keyboard.press('NumpadSubtract')
   green_mode('HOLD')
   assert writes==[('set',18,1),('set',18,2)]
   page.keyboard.press('NumpadSubtract')
   expect(status).to_contain_text('mode unchanged')
   page.keyboard.press('NumpadAdd')
   expect(status).to_contain_text('Long-press minus to disengage DME HOLD.')
   assert writes==[('set',18,1),('set',18,2)]
   page.keyboard.press('NumpadDivide')
   expect(page.locator('.selected')).to_contain_text('NAV2')
   page.keyboard.press('NumpadAdd')
   expect(rows.nth(3).locator('.num').first).to_have_text('108.20')
   expect(dme).to_contain_text('AMS 2.9 NM')
   page.keyboard.press('NumpadMultiply')
   expect(page.locator('.selected')).to_contain_text('DME')
   led=dme.locator('.hold-led')
   page.keyboard.down('NumpadSubtract')
   page.wait_for_timeout(300)
   assert not led.is_visible()
   expect(led).to_be_visible(timeout=1400)
   assert writes[-1]==('swap',6)
   page.keyboard.up('NumpadSubtract')
   expect(led).to_be_hidden()
   expect(dme.locator('#dme-mode')).to_have_text('NAV2')
   assert writes==[('set',18,1),('set',18,2),('swap',6),('set',18,1)],writes
   page.keyboard.down('NumpadSubtract')
   expect(led).to_be_visible(timeout=1400)
   assert writes[-1]==('set',18,1)
   page.keyboard.up('NumpadSubtract')
   green_mode('HOLD')
   assert writes[-1]==('set',18,2)
   page.keyboard.press('NumpadSubtract')
   expect(status).to_contain_text('mode unchanged')
   assert len(writes)==5
   page.keyboard.down('NumpadSubtract')
   expect(led).to_be_visible(timeout=1400)
   page.keyboard.up('NumpadSubtract')
   green_mode('NAV2')
   assert writes[-1]==('set',18,1) and len(writes)==6

   b.close();print('PASS: live-style DME pair, dedicated HOLD station, safe plus and repeated tap, independent 900 ms release and readback');sys.exit(0)
  if bench:
   page.get_by_role('button',name='Arm',exact=True).click()
   expect(page.get_by_role('button',name='Disarm')).to_be_enabled()
   rows.nth(4).click()
   durations=[]
   for mode in ('ON','ALT','GND','STBY','ON','ALT','GND','STBY'):
    start=time.monotonic()
    page.keyboard.press('NumpadAdd')
    expect(rows.nth(4).locator('.num').last).to_have_text(mode)
    durations.append(round(1000*(time.monotonic()-start)))
   print('25 ms/mock GET; XPDR mode press to confirmed UI, milliseconds:',durations,'median',statistics.median(durations),flush=True)
   b.close();sys.exit(0)
  page.keyboard.press('NumpadAdd');assert not writes
  if auto:
   expect(page.locator('#sim')).to_contain_text('X-Plane 12')
   page.get_by_role('button',name='Arm',exact=True).click()
   expect(page.get_by_role('button',name='Disarm')).to_be_enabled()
   digit('1')
   expect(rows.nth(0).locator('.num').last).to_have_text('1')
   caps_status=403
   expect(page.locator('#sim-picker')).to_be_visible(timeout=5000)
   expect(page.locator('#entry')).to_have_text('')
   expect(page.get_by_role('button',name='Arm',exact=True)).to_be_disabled()
   page.keyboard.press('NumpadEnter')
   assert not writes
   caps_status=200
   pick=page.locator('#sim-picker button').nth(1)
   expect(pick).to_be_enabled(timeout=5000)
   expect(page.locator('#sim-picker')).to_be_visible()
   pick.click()
   expect(page.get_by_role('button',name='Arm',exact=True)).to_be_enabled()
   page.get_by_role('button',name='Arm',exact=True).click()
   expect(page.get_by_role('button',name='Disarm')).to_be_enabled()
   page.keyboard.down('NumpadSubtract')
   expect(rows.nth(0).locator('.hold-led')).to_be_visible()
   caps_status=403
   expect(page.locator('#sim-picker')).to_be_visible(timeout=5000)
   page.keyboard.up('NumpadSubtract')
   expect(rows.nth(0).locator('.hold-led')).to_be_hidden()
   assert not writes
   print('PASS: auto-select one, disconnect cancels digits and armed session, require explicit reselection, no held action carried over.')
   b.close();sys.exit(0)
  page.get_by_role('button',name='Arm',exact=True).click()
  expect(page.get_by_role('button',name='Disarm')).to_be_enabled()
  page.keyboard.press('NumpadMultiply')
  assert 'COM2' in page.locator('.selected').inner_text()
  # Main keys remain unhandled, even when their characters match keypad keys.
  page.evaluate("""() => {
   window.mainKeys = [];
   for(const t of ['keydown','keyup'])
    document.addEventListener(t,e=>window.mainKeys.push([e.code,e.defaultPrevented]));
  }""")
  def main_key(key,code,vk):
   for state in ('keyDown','keyUp'):
    cdp.send('Input.dispatchKeyEvent',dict(type=state,code=code,key=key,windowsVirtualKeyCode=vk,isKeypad=False))
  page.keyboard.press('Backspace')
  for key,code,vk in [('0','Digit0',48),('9','Digit9',57),('/','Digit7',55),('*','BracketRight',221),('+','BracketRight',221),('-','Slash',191),('Enter','Enter',13),('Escape','Escape',27)]:
   main_key(key,code,vk)
  assert len(page.evaluate('window.mainKeys'))==18
  assert not any(c for _,c in page.evaluate('window.mainKeys'))
  assert 'COM2' in page.locator('.selected').inner_text()
  assert not writes
  for k in '123459':digit(k)
  main_key('Escape','Escape',27)
  main_key('Enter','Enter',13)
  assert not writes
  com2=rows.nth(1).locator('.num')
  page.keyboard.press('NumpadSubtract')
  page.keyboard.press('NumpadSubtract',delay=480)
  expect(com2.last).to_have_text('123459')
  expect(com2.last).to_have_class('num editing')
  expect(com2.first).to_have_text('121.500')
  expect(rows.nth(0).locator('.num').last).to_have_text('121.500')
  assert not writes
  page.keyboard.press('Backspace')
  expect(com2.last).to_have_text('12345')
  digit('0')
  page.keyboard.press('NumpadEnter')
  expect(rows.nth(1)).to_contain_text('123.450')
  expect(com2.last).to_have_class('num')
  assert writes==[('set',3,123450)]
  def hold_next_poll():
   release_poll.clear();poll_started.clear();slow_poll.set()
   assert poll_started.wait(3)
  hold_next_poll()
  page.keyboard.press('NumpadAdd')
  expect(status).to_have_text('Waiting for current simulator data…',timeout=800)
  page.keyboard.press('NumpadAdd')
  assert writes==[('set',3,123450)]
  release_poll.set()
  expect(rows.nth(1).locator('.num').first).to_have_text('123.450')
  assert writes==[('set',3,123450),('swap',2)]
  hold_next_poll()
  page.keyboard.press('NumpadAdd')
  expect(status).to_have_text('Waiting for current simulator data…',timeout=800)
  page.evaluate("window.dispatchEvent(new Event('blur'))")
  release_poll.set()
  expect(status).to_contain_text('Change not sent')
  assert len(writes)==2
  hold_next_poll()
  page.keyboard.press('NumpadAdd')
  expect(status).to_have_text('Waiting for current simulator data…',timeout=800)
  v[0]=121700
  release_poll.set()
  expect(status).to_contain_text('Change not sent')
  assert len(writes)==2
  page.keyboard.press('NumpadMultiply');page.keyboard.press('NumpadMultiply')
  nav2=rows.nth(3).locator('.num')
  digit('1')
  expect(nav2.last).to_have_text('1')
  page.keyboard.press('NumpadDivide')
  expect(nav2.last).to_have_text('108.20')
  page.keyboard.press('NumpadMultiply')
  for k in '122':digit(k)
  page.keyboard.press('NumpadEnter')
  expect(page.locator('#entry')).to_have_text('Rejected NAV2 standby: 122')
  expect(nav2.last).to_have_text('122')
  expect(nav2.last).to_have_class('num rejected')
  expect(status).to_contain_text('Nothing sent')
  page.keyboard.press('NumpadAdd')
  assert len(writes)==2
  page.keyboard.press('NumpadDivide')
  expect(page.locator('.selected')).to_contain_text('NAV1')
  expect(page.locator('#entry')).to_have_text('')
  page.keyboard.press('NumpadMultiply')
  expect(nav2.last).to_have_text('108.20')
  for k in '122':digit(k)
  page.keyboard.press('NumpadEnter')
  expect(page.locator('#entry')).to_have_text('Rejected NAV2 standby: 122')
  page.keyboard.press('NumpadMultiply')
  expect(page.locator('.selected')).to_contain_text('XPDR')
  expect(page.locator('#entry')).to_have_text('')
  page.keyboard.press('NumpadDivide')
  expect(nav2.last).to_have_text('108.20')
  assert len(writes)==2
  for k in '11453':digit(k)
  expect(page.locator('#entry')).to_have_text('Editing NAV2 standby: 11453')
  expect(nav2.last).to_have_text('11453')
  expect(nav2.last).to_have_class('num editing')
  page.keyboard.press('NumpadSubtract')
  expect(nav2.last).to_have_text('11453')
  assert len(writes)==2
  page.keyboard.press('NumpadEnter')
  expect(page.locator('#entry')).to_have_text('Rejected NAV2 standby: 11453')
  assert len(writes)==2
  page.keyboard.press('Backspace')
  expect(page.locator('#entry')).to_have_text('Editing NAV2 standby: 1145')
  hold_next_poll()
  page.keyboard.press('NumpadAdd')
  expect(status).to_have_text('Waiting for current simulator data…',timeout=800)
  release_poll.set()
  expect(nav2.last).to_have_text('113.95')
  expect(nav2.last).to_have_class('num')
  expect(nav2.first).to_have_text('114.50')
  assert writes[-2:]==[('set',7,11450),('swap',6)]
  v[0]=121700
  expect(rows.nth(0).locator('.num').first).to_have_text('121.700')
  v[9]=b64('Aircraft/Unsupported.acf')
  expect(page.locator('#sim')).to_contain_text('No current data')
  before=len(writes);page.keyboard.press('NumpadAdd');assert len(writes)==before
  v[9]=b64('Aircraft/Laminar Research/Cessna 172 SP/Cessna_172SP_G1000.acf')
  expect(page.get_by_role('button',name='Arm',exact=True)).to_be_enabled()
  page.get_by_role('button',name='Arm',exact=True).click()
  expect(page.get_by_role('button',name='Disarm')).to_be_enabled()
  page.keyboard.press('NumpadMultiply')
  assert 'XPDR' in page.locator('.selected').inner_text()
  page.keyboard.press('NumpadMultiply')
  assert 'COM1' in page.locator('.selected').inner_text()
  page.keyboard.press('NumpadMultiply')
  def cut():return list(writes)
  before=cut()
  page.keyboard.press('NumpadSubtract')
  expect(rows.nth(1).locator('.rx-on')).to_have_text('RX')
  assert writes[len(before):]==[('set',13,1)]
  page.keyboard.press('NumpadSubtract')
  expect(rows.nth(1).locator('.rx-on')).to_have_count(0)
  assert writes[len(before):]==[('set',13,1),('set',13,0)]
  before=cut()
  indicator=rows.nth(1).locator('.hold-led')
  page.keyboard.down('NumpadSubtract')
  page.wait_for_timeout(125)
  assert not indicator.is_visible()
  assert writes==before
  expect(indicator).to_be_visible(timeout=1400)
  assert writes==before
  page.keyboard.down('NumpadSubtract')
  page.keyboard.up('NumpadSubtract')
  expect(indicator).to_be_hidden()
  expect(rows.nth(1).locator('.mic-on')).to_have_text('MIC')
  expect(rows.nth(0).locator('.rx-on')).to_have_text('RX')
  assert writes[len(before):]==[('set',14,7),('set',12,1)],writes
  before=cut()
  page.keyboard.down('NumpadSubtract')
  expect(indicator).to_be_visible(timeout=1400)
  page.evaluate("window.dispatchEvent(new Event('blur'))")
  page.keyboard.up('NumpadSubtract')
  expect(indicator).to_be_hidden()
  expect(rows.nth(1).locator('.mic-on')).to_have_text('MIC')
  assert writes==before
  page.keyboard.press('NumpadDivide')
  page.keyboard.press('NumpadSubtract',delay=460)
  expect(rows.nth(0).locator('.mic-on')).to_have_text('MIC')
  expect(rows.nth(1).locator('.rx-on')).to_have_text('RX')
  assert writes[len(before):]==[('set',14,6),('set',13,1)]
  before=cut()
  for k in '1235':digit(k)
  page.keyboard.press('NumpadSubtract',delay=450)
  expect(rows.nth(0).locator('.num').last).to_have_text('1235')
  assert writes==before
  page.keyboard.press('NumpadAdd')
  expect(rows.nth(0).locator('.num').first).to_have_text('123.500')
  expect(rows.nth(0).locator('.num').last).to_have_text('121.700')
  assert writes[len(before):]==[('set',1,123500),('swap',0)],writes
  page.keyboard.press('NumpadDivide')
  xpdr=rows.nth(4).locator('.num')
  expect(xpdr.first).to_have_text('1234')
  expect(xpdr.last).to_have_text('STBY')
  before=cut()
  page.keyboard.press('NumpadSubtract')
  assert writes==before
  digit('8')
  expect(xpdr.first).to_have_class('num rejected')
  expect(status).to_contain_text('0–7')
  page.keyboard.press('NumpadEnter')
  assert writes==before
  digit('7')
  expect(xpdr.first).to_have_text('7')
  expect(xpdr.first).to_have_class('num editing')
  expect(xpdr.last).to_have_text('STBY')
  page.keyboard.press('NumpadAdd')
  page.keyboard.press('NumpadSubtract')
  expect(xpdr.first).to_have_class('num editing')
  expect(xpdr.first).to_have_text('7')
  assert writes==before
  page.keyboard.press('NumpadEnter')
  expect(xpdr.first).to_have_text('7000')
  expect(xpdr.last).to_have_text('STBY')
  assert writes[len(before):]==[('set',16,7000)]
  before=cut()
  for k in '0421':digit(k)
  page.keyboard.press('NumpadSubtract',delay=480)
  expect(xpdr.first).to_have_class('num editing')
  assert writes==before
  page.keyboard.press('NumpadEnter')
  expect(xpdr.first).to_have_text('0421')
  expect(xpdr.last).to_have_text('STBY')
  assert writes[len(before):]==[('set',16,421)]
  before=cut()
  for name in ('ON','ALT','GND','STBY'):
   page.keyboard.press('NumpadAdd')
   expect(xpdr.last).to_have_text(name)
   expect(xpdr.first).to_have_text('0421')
  assert writes[len(before):]==[('set',17,n) for n in (2,3,5,1)]
  before=cut()
  hold_next_poll()
  page.keyboard.press('NumpadAdd')
  expect(status).to_have_text('Waiting for current simulator data…',timeout=800)
  v[17]=3
  release_poll.set()
  expect(status).to_contain_text('Change not sent')
  expect(xpdr.last).to_have_text('ALT')
  assert writes==before
  # Short press is harmless, long press only sends after release.
  page.keyboard.press('NumpadSubtract')
  assert writes==before
  page.keyboard.down('NumpadSubtract')
  expect(rows.nth(4).locator('.hold-led')).to_have_class(re.compile('hold-lit'))
  assert writes==before
  page.keyboard.up('NumpadSubtract')
  expect(rows.nth(4).locator('.ident-status')).to_have_text('IDENT')
  expect(xpdr.first).to_have_text('0421')
  expect(xpdr.last).to_have_text('ALT')
  assert writes==before+[('ident',)]
  before=cut()
  page.keyboard.press('NumpadSubtract',delay=700)
  assert writes==before
  ident_active=0
  expect(rows.nth(4).locator('.ident-status')).to_have_text('')
  digit('1')
  page.keyboard.press('NumpadAdd')
  page.keyboard.press('NumpadSubtract')
  expect(xpdr.first).to_have_text('1')
  expect(xpdr.last).to_have_text('ALT')
  assert writes==before
  v[16]=420
  expect(xpdr.first).to_have_text('0420')
  expect(status).to_contain_text('Entry cleared')
  page.keyboard.press('NumpadDivide')
  fail=True
  for k in '1156':digit(k)
  page.keyboard.press('NumpadEnter')
  expect(status).to_contain_text('change not confirmed')
  assert writes[-1]==('set',7,11560)
  b.close()
 print('PASS: hold LED waits for threshold, lights before transmission, clears on release and on focus loss. PASS: XPDR inline, implicit error recovery, zero padding, four modes, stale-command cancellation and independent writes. PASS: focused keypad, read-only on open, arm, change COM2/NAV2, native swaps, external readback, unsupported-aircraft disarm and failed-write reporting. Delayed poll: one swap or commit, no duplicate; focus loss and stale values cancel. Invalid NAV is shown as rejected; typing replaces it and Backspace edits it. In-place standby editing, rejection, cancellation and confirmed readback passed.')
finally:
 p.terminate();p.wait(timeout=3);srv.shutdown()
