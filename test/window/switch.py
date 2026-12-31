# Switching bots: one click is enough and shows right away, also over a slow link and while a bot works, and never opens Rename.
# BROWSER=webkit runs it in what the Mac's window is made of.
import subprocess,os,shutil,re,sys
HERE=os.path.dirname(os.path.abspath(__file__))
from playwright.sync_api import sync_playwright
from common import hire
D='/tmp/hench-switch'; shutil.rmtree(D,ignore_errors=True); H=D+'-home'; shutil.rmtree(H,ignore_errors=True); os.makedirs(H); O='/tmp/hench-pics/switch'; shutil.rmtree(O,ignore_errors=True); os.makedirs(O)
llm=subprocess.Popen([sys.executable,HERE+'/llm.py']); app=subprocess.Popen([os.environ.get('HENCH','/tmp/hench')]+['--serve','--hidden']*(sys.platform=='darwin'),env={**os.environ,'HENCH_DATA':D,'HOME':H},stdout=subprocess.PIPE,text=True); url=re.search(r'http\S+',app.stdout.readline())[0]
bad=[]
def ok(c,w): print(('PASS ' if c else 'FAIL ')+w); c or bad.append(w)
try:
  with sync_playwright() as p:
    b=getattr(p,os.environ.get('BROWSER','chromium')).launch(); g=b.new_page(viewport={'width':1280,'height':820}); g.on('pageerror',lambda e:(print('PAGE ERROR',e),bad.append(str(e)))); g.goto(url); g.wait_for_timeout(1200)
    api=lambda path,v: g.evaluate("([p,v])=>import('/lib.js').then(l=>l.api(p,v))",[path,v])
    api('here',{'set':{'name':'MacBook Air','kind':'laptop'}}); api('provider',{'do':'save','provider':{'name':'Local','kind':'openai','url':'http://127.0.0.1:9922/v1','model':'m'}}); api('config',{'set':{'user':'Sam','setup':True}}); hire(g,range(5))
    ids=[x['id'] for x in g.evaluate("import('/lib.js').then(l=>l.api('state'))")['bots']]; names=g.locator('.tile b').all_inner_texts()
    for i,id in enumerate(ids): api('send',{'chat':id,'text':f'hello number {i}'})
    g.wait_for_timeout(1500)
    # the main computer is somewhere else: every chat takes 0.6 seconds to come, or never comes while window.dead is on
    g.add_init_script("{const f=window.fetch; window.fetch=async(u,o)=>{if(/api\\/chat\\//.test(u.url||u))await new Promise(r=>window.dead?0:setTimeout(r,600)); return f(u,o)}}")
    g.reload(); g.wait_for_selector('.tile'); g.wait_for_timeout(200)
    now="()=>[document.querySelector('.tile.on')?.dataset.id,document.querySelector('.pill h1')?.textContent,document.querySelector('.comp textarea')?.getAttribute('aria-label'),[...document.querySelectorAll('.msg.me .bub')].map(e=>e.textContent).join()]"
    at=lambda i: g.evaluate("id=>{const r=document.querySelector(`.tile[data-id='${id}']`).getBoundingClientRect();return [r.x+r.width/2,r.y+r.height/2]}",ids[i])
    def right(i,full=False): s=g.evaluate(now); return s[:3]==[ids[i],names[i],'Message '+names[i]] and (s[3].startswith(f'hello number {i}') or not full and not s[3])
    renames=lambda: g.locator('dialog[open]').count()
    def press(i,hold=0): g.mouse.move(*at(i)); g.mouse.down(); hold and g.wait_for_timeout(hold); g.mouse.up()
    press(2); g.wait_for_timeout(60); ok(right(2),f'one click shows the other bot at once {g.evaluate(now)}'); g.wait_for_timeout(900); ok(right(2,True),'and its chat comes after')
    g.wait_for_timeout(2600); press(1); g.wait_for_timeout(900); press(2); g.wait_for_timeout(60); ok(right(2,True),'a chat that was open before is there at once')
    g.wait_for_timeout(800); hits=0
    for i in (0,3,1,4,2,0,1,3): press(i); g.wait_for_timeout(70); hits+=right(i)
    ok(hits==8,f'fast switching, {hits} of 8 at once'); g.wait_for_timeout(1500); ok(right(3,True),'and it ends on the last one, with its own chat')
    x=at(1); g.mouse.dblclick(*x); g.wait_for_timeout(1200); ok(right(1,True) and not renames(),'clicking twice switches and opens nothing'); renames() and g.keyboard.press('Escape')
    # while a bot works its line changes all the time, and the bots are drawn again. A slow press has to survive that.
    for i in (1,4): api('send',{'chat':ids[i],'text':'my downloads folder is a mess, sort it out'})
    g.wait_for_timeout(500); hits=0; stir="setInterval(()=>import('/app.js').then(a=>a.drawRail()),40)"; t=g.evaluate(stir)
    order=(0,3,1,4,2,0,4,1,3,2)
    for i in order: press(i,110); g.wait_for_timeout(70); hits+=right(i)
    ok(hits==len(order),f'while two bots work, {hits} of {len(order)} clicks switched at once'); ok(not renames(),'and still no Rename'); g.screenshot(path=O+'/working.png')
    g.evaluate('t=>clearInterval(t)',t); g.mouse.move(640,500); g.wait_for_timeout(300); ok(g.locator(f'.tile[data-id="{ids[2]}"].on').count()==1 and g.evaluate("document.querySelectorAll('.tile').length")==5,'the bots are drawn again after the press')
    # the recording from the MacBook: a bot works, the line hangs, and someone clicks the other one a few times
    g.wait_for_timeout(900); g.evaluate('window.dead=true'); api('send',{'chat':ids[3],'text':'said meanwhile'}); g.wait_for_timeout(1500)
    for i in (3,3,3,4,4,0,0,2,3): press(i); g.wait_for_timeout(60); hits=right(i,True); hits or ok(False,f'bot {i} with a dead line')
    ok(right(3,True) and 'said meanwhile' in g.inner_text('.log') and not renames(),'with a dead line every bot still opens, with its newest messages'); g.screenshot(path=O+'/dead.png'); g.evaluate('window.dead=false')
    # what's sent before the chat came is still there after
    press(0); g.fill('.comp textarea','sent early'); g.press('.comp textarea','Enter'); g.wait_for_timeout(1500); ok(g.locator('.msg.me:has-text("sent early")').count()==1,'a message sent before the chat came stays, once')
    # dragging still works, and Rename is in the menu
    first=g.locator('.tile').first.get_attribute('data-id'); g.drag_and_drop(f'.tile[data-id="{ids[3]}"]',f'.tile[data-id="{first}"]',target_position={'x':6,'y':40}); g.wait_for_timeout(700); ok(g.locator('.tile').first.get_attribute('data-id')==ids[3],'a bot can still be dragged')
    press(1); g.wait_for_timeout(100); ok(right(1),'and a click after that switches'); g.wait_for_timeout(700)
    g.click(f'.tile[data-id="{ids[1]}"]',button='right'); g.click('.menu >> text=Rename'); g.fill('dialog input','Scout'); g.click('dialog button.go'); g.wait_for_timeout(500); ok('Scout' in g.inner_text('.rail'),'Rename is in the menu')
    press(0); g.wait_for_timeout(60); ok(right(0),'and a click after that switches too')
    b.close()
finally: app.terminate(); llm.terminate()
print('FAILED:',bad)
