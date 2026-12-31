import subprocess,os,re,shutil,threading,sys
from playwright.sync_api import sync_playwright
D='/tmp/hench-first'; shutil.rmtree(D,ignore_errors=True); shutil.rmtree(D+'-h',ignore_errors=True); os.makedirs(D+'-h/.local/bin'); O='/tmp/hench-pics/first'; os.makedirs(O,exist_ok=True)
# a stand-in for Claude Code, so the "found it" path shows
open(D+'-h/.local/bin/claude','w').write('#!/bin/sh\necho \'{"type":"result","subtype":"success","result":"hi","usage":{"input_tokens":5,"output_tokens":2}}\'\n'); os.chmod(D+'-h/.local/bin/claude',0o755)
app=subprocess.Popen([os.environ.get('HENCH','/tmp/hench')],env={**os.environ,'HENCH_DATA':D,'HOME':D+'-h','PATH':D+'-h/.local/bin:'+os.environ['PATH']},stdout=subprocess.PIPE,text=True); url=re.search(r'http\S+',app.stdout.readline()).group(); threading.Thread(target=lambda:list(app.stdout),daemon=True).start(); bad=[]
def ok(c,w): print(('PASS ' if c else 'FAIL ')+w); c or bad.append(w)
try:
  with sync_playwright() as p:
    b=p.chromium.launch(); g=b.new_context(viewport={'width':1360,'height':860}).new_page(); g.set_default_timeout(7000); g.on('pageerror',lambda e:(print('ERR',e),bad.append(str(e)))); g.goto(url); g.wait_for_selector(".start .name"); 
    g.evaluate("import('/lib.js').then(l=>l.api('here',{set:{name:'Mac mini',kind:'mini'}}))"); g.reload()
    g.wait_for_selector('.start .name'); g.wait_for_timeout(1900); g.screenshot(path=O+'/f1.png')
    g.fill('.name','Sam'); g.press('.name','Enter'); g.wait_for_timeout(1500); g.screenshot(path=O+'/f2.png'); g.wait_for_selector('.eats'); g.wait_for_timeout(1300); g.screenshot(path=O+'/f3.png')
    g.click('.eats >> text=School'); g.click('.eats >> text=Code'); g.wait_for_timeout(1600); g.mouse.move(5,5); g.screenshot(path=O+'/f4.png'); ok(g.inner_text('.floor .go')=='Hire these 2','hire button counts'); g.click('.floor .go'); g.wait_for_timeout(2200); g.screenshot(path=O+'/f5.png')
    print(g.inner_text('.floor')); g.click('.floor button.go' if g.locator('.floor button.go').count() else 'text=Later'); g.wait_for_timeout(1500); g.screenshot(path=O+'/f6.png'); g.wait_for_selector('.arriving',state='attached',timeout=9000)
    off=g.evaluate('''new Promise(done=>{ let last; const look=()=>{ const own=[...document.querySelectorAll('.start .one canvas')].map(c=>c.getBoundingClientRect()); if(!own.length) return done(Math.max(...last)); last=own.map((r,i)=>{ const t=document.querySelectorAll('.tile canvas')[i]?.getBoundingClientRect(); return t?Math.hypot(r.x-t.x,r.y-t.y)+Math.abs(r.width-t.width):999 }); requestAnimationFrame(look) }; look() })'''); ok(off<4,'everyone walks to their own spot, off by %.1f px'%off); ok(g.locator('.arriving').count()==0,'the first run cleans up'); g.wait_for_selector('.start',state='detached',timeout=9000); g.wait_for_timeout(3200); g.screenshot(path=O+'/f7.png'); print(g.inner_text('.log'))
    ok(g.locator('.news').count()==0 and g.evaluate('!!localStorage.newsRead'),'no news on a first run')
    ok(g.locator('.tile').count()==3,'three hired'); s=g.evaluate("import('/lib.js').then(l=>l.api('state'))"); print(s['facts'],[x['name'] for x in s['config']['providers']])
    b.close()
finally: app.terminate()
print('FAILED:',bad)
