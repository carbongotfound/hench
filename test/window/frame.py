import subprocess,os,re,shutil,threading
from playwright.sync_api import sync_playwright
from common import hire
D='/tmp/hench-frame'; shutil.rmtree(D,ignore_errors=True); shutil.rmtree(D+'-h',ignore_errors=True); os.makedirs(D+'-h')
app=subprocess.Popen([os.environ.get('HENCH','/tmp/hench')],env={**os.environ,'HENCH_DATA':D,'HOME':D+'-h'},stdout=subprocess.PIPE,text=True); url=re.search(r'http\S+',app.stdout.readline()).group(); threading.Thread(target=lambda:list(app.stdout),daemon=True).start()
try:
  with sync_playwright() as p:
    b=p.chromium.launch(); c=b.new_context(viewport={'width':1919,'height':1033}); c.add_init_script("window.henchCalls=[];window.henchWin=(k)=>henchCalls.push(k)"); g=c.new_page(); g.set_default_timeout(6000); g.on('pageerror',lambda e:print('ERR',e)); g.goto(url); g.wait_for_selector('.start input'); hire(g)
    g.click('.tile >> nth=2'); g.mouse.move(900,600); g.wait_for_timeout(2500); g.screenshot(path='/tmp/fr1.png')
    g.evaluate('henchCalls.length=0'); g.mouse.click(1200,80); print('drag on the lineup:',g.evaluate('henchCalls')); g.evaluate('henchCalls.length=0'); g.mouse.click(1200,300); print('not in the chat:',g.evaluate('henchCalls'))
    g.locator('.tile').nth(1).hover(); g.wait_for_timeout(600); g.screenshot(path='/tmp/fr2.png',clip={'x':0,'y':0,'width':700,'height':300}); g.click('.spot'); g.wait_for_timeout(200); g.screenshot(path='/tmp/fr3.png',clip={'x':500,'y':0,'width':700,'height':300}); g.keyboard.press('Escape')
    g.locator('.tile').nth(1).hover(); g.wait_for_timeout(500); [(g.evaluate("import('/app.js').then(m=>m.drawRail())"),g.mouse.move(130+i,90),g.wait_for_timeout(450)) for i in range(3)]; print('hover cards on screen (1 at most):',g.locator('.hover').count()); assert g.locator('.hover').count()<2; g.mouse.move(900,600)
    # dragging by hand
    c1,c2=[g.evaluate("s=>{const r=document.querySelector(s).getBoundingClientRect();return [r.top+r.height/2,r.right,r.bottom]}",x) for x in ('.box','.send')]; print('send button, off the middle by',c2[0]-c1[0],'gaps',c1[1]-c2[1],c1[2]-c2[2]); assert abs(c2[0]-c1[0])<.6 and abs((c1[1]-c2[1])-(c1[2]-c2[2]))<.6
    n=lambda:[x.get_attribute('aria-label') for x in g.locator('.tile').all()]; print(n()); g.drag_and_drop('.tile[aria-label=Whim]','.tile[aria-label=Kludge]',target_position={'x':8,'y':50}); g.wait_for_timeout(400); print(n())
    g.set_viewport_size({'width':700,'height':640}); g.wait_for_timeout(500); g.screenshot(path='/tmp/fr4.png'); b.close()
finally: app.terminate()
