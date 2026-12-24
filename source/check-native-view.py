# SPDX-FileCopyrightText: 2026/2027 StefBee33
# SPDX-License-Identifier: GPL-3.0-or-later
# See LICENSE and LICENSE-NOTICE.md.

"""Browser view stream regression: a stalled simulator read must not stall input feedback."""
import json, os, queue, threading
from http.server import BaseHTTPRequestHandler,ThreadingHTTPServer
from pathlib import Path
from playwright.sync_api import sync_playwright,expect
page_html=Path(__file__).with_name('ui.html').read_bytes()
frames=queue.Queue()
stream=threading.Event()
release=threading.Event()
reads=[]
base=dict(enabled=True,preview=True,active=True,row=0,digits='',rejected=False,hold=False,reason='')
class H(BaseHTTPRequestHandler):
 def log_message(self,*a):pass
 def do_GET(self):
  if self.path=='/':
   self.send_response(200);self.send_header('Content-Type','text/html');self.end_headers();self.wfile.write(page_html)
  elif self.path=='/radio':
   reads.append(1)
   if len(reads)>1:release.wait(5)
   self.send_response(200);self.send_header('Content-Type','application/json');self.end_headers()
   try:self.wfile.write(json.dumps(dict(ready=True,armed=True,epoch=1,sim='X-Plane 12',radio=[122800,121500,121500,122800,108400,108100,113950,108200],native=base,baro=dict(valid=True,pressure=29.92,canWrite=True,canStd=True),dme=dict(valid=True,mode=2,resume=0,rf=[dict(freq=108400,id='SPL',nm=1.7)]))).encode())
   except OSError:pass # Closing the browser aborts the deliberately stalled mock read.
  elif self.path=='/native-view':
   self.send_response(200);self.send_header('Content-Type','application/x-ndjson');self.end_headers()
   stream.set()
   while True:
    msg=frames.get()
    if msg is None:break
    try:self.wfile.write((json.dumps(msg)+'\n').encode());self.wfile.flush()
    except OSError:break
srv=ThreadingHTTPServer(('127.0.0.1',0),H)
threading.Thread(target=srv.serve_forever,daemon=True).start()
try:
 with sync_playwright() as pw:
  b=pw.chromium.launch(executable_path=os.environ.get('CHROMIUM','/tmp/chromium'),args=['--no-sandbox','--disable-gpu','--single-process'])
  page=b.new_page()
  page.goto(f'http://127.0.0.1:{srv.server_port}/#'+('a'*64))
  assert stream.wait(3)
  frames.put(dict(base,row=1,digits='1234'))
  expect(page.locator('.selected')).to_contain_text('COM2',timeout=2000)
  expect(page.locator('.selected .num.editing')).to_have_text('1234')
  frames.put(dict(base,active=False,row=1))
  expect(page.locator('.selected')).to_have_count(0)
  frames.put(dict(base,row=1,digits='1234'))
  expect(page.locator('.selected .num.editing')).to_have_text('1234')
  page.wait_for_timeout(750)
  assert len(reads)>=2 and not release.is_set()
  for i,name in ((0,'COM1'),(1,'COM2'),(4,'XPDR'),(5,'DME'),(6,'BARO')):
   row=page.locator('.row').filter(has=page.locator('.radio-label',has_text=name))
   led=row.locator('.radio-name .hold-led')
   frames.put(dict(base,row=i,hold=True))
   expect(led).to_be_visible(timeout=500)
   a=row.locator('.radio-label').bounding_box()
   bdot=led.bounding_box()
   assert bdot['x']>a['x']+a['width'] and abs((bdot['y']+bdot['height']/2)-(a['y']+a['height']/2))<=2,(name,a,bdot)
   assert row.locator('.audio-marks .hold-led').count()==0
   frames.put(dict(base,row=i,hold=False))
   expect(led).to_be_hidden(timeout=500)
  b.close()
 print('PASS: cursor, preserved edits and both LED edges render while simulator readback is blocked')
finally:
 release.set()
 frames.put(None)
 srv.shutdown()
