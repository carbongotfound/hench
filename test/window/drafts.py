# What you typed, attached or were replying to stays with its bot, and a message from another bot stands on your side with its name.
import subprocess,os,shutil,re,sys,threading,time,base64
HERE=os.path.dirname(os.path.abspath(__file__))
from playwright.sync_api import sync_playwright
from common import hire
from PIL import Image
D='/tmp/hench-drafts'; H=D+'-home'; shutil.rmtree(D,ignore_errors=True); shutil.rmtree(H,ignore_errors=True); os.makedirs(H); O='/tmp/hench-pics/drafts'; shutil.rmtree(O,ignore_errors=True); os.makedirs(O)
for n,c in (('one','#e8574c'),('two','#4b8df8')): Image.new('RGB',(320,200),c).save(f'{H}/{n}.png')
open(H+'/notes.txt','w').write('hi')
llm=subprocess.Popen([sys.executable,HERE+'/llm.py']); BIN=os.environ.get('HENCH','/tmp/hench')
def start():
    a=subprocess.Popen([BIN],env={**os.environ,'HENCH_DATA':D,'HOME':H},stdout=subprocess.PIPE,text=True); u=re.search(r'http\S+',a.stdout.readline()).group(); threading.Thread(target=lambda:list(a.stdout),daemon=True).start(); return a,u
app,url=start(); bad=[]
def ok(c,w): print(('PASS ' if c else 'FAIL ')+w); c or bad.append(w)
try:
  with sync_playwright() as p:
    b=p.chromium.launch(); g=b.new_context(viewport={'width':1536,'height':824}).new_page(); g.set_default_timeout(8000); g.on('pageerror',lambda e:(print('PAGE ERROR',e),bad.append(str(e))))
    g.goto(url); g.wait_for_selector('.start input'); api=lambda path,v: g.evaluate("([p,v])=>import('/lib.js').then(l=>l.api(p,v))",[path,v]); state=lambda: g.evaluate("import('/lib.js').then(l=>l.api('state'))")
    api('provider',{'do':'save','provider':{'name':'Local','kind':'openai','url':'http://127.0.0.1:9922/v1','model':'m'}}); api('config',{'set':{'user':'Sam'}}); hire(g)
    names=[x['name'] for x in state()['bots']]; box=lambda: g.locator('.comp textarea'); to=lambda n:(g.click(f'.tile >> nth={n}'),g.wait_for_timeout(450))
    def attach(*f):
        with g.expect_file_chooser() as c: g.click('.comp [aria-label="Add files"]')
        c.value.set_files([f'{H}/{x}' for x in f])
    chips=lambda: g.locator('.comp .chip').evaluate_all("c=>c.map(x=>x.title)"); seen=lambda: g.locator('.comp .chip img').evaluate_all("i=>i.every(x=>x.complete&&x.naturalWidth===320)")
    to(0); attach('one.png','two.png','notes.txt'); g.wait_for_timeout(300); box().fill('look at these two'); to(1)
    ok(box().input_value()=='' and chips()==[],'the next bot starts empty'); box().fill('something else'); to(0) # well within the pause that saves
    ok(box().input_value()=='look at these two' and chips()==['one.png','two.png','notes.txt'] and seen(),f'text, pictures and file are back {chips()}'); g.locator('.comp').screenshot(path=O+'/back.png')
    to(1); ok(box().input_value()=='something else' and chips()==[],'and the other one kept its own'); to(0)
    g.wait_for_timeout(1000); g.reload(); g.wait_for_selector('.comp .chip'); g.wait_for_timeout(400); ok(box().input_value()=='look at these two' and len(chips())==3 and seen(),'still there after opening the window again')
    app.terminate(); app.wait(); app,url=start(); g.goto(url); g.wait_for_selector('.comp .chip'); g.wait_for_timeout(500); ok(box().input_value()=='look at these two' and len(chips())==3 and seen(),'and after a restart')
    g.locator('.comp .chip >> nth=0').locator('button').click(); g.wait_for_timeout(1000); to(1); to(0); g.wait_for_timeout(300); ok(chips()==['two.png','notes.txt'] and seen(),f'one taken off stays off, the rest still shows {chips()}')
    # a slow upload belongs to the bot it was meant for
    g.route('**/api/upload*',lambda r:(time.sleep(.9),r.continue_())); to(2); attach('one.png'); to(1); g.wait_for_timeout(1300); ok(chips()==[],'a picture still copying doesn\'t land with the next bot'); to(2); ok(chips()==['one.png'],'but where it was dropped'); g.unroute('**/api/upload*')
    # sending
    to(0); g.route('**/api/send',lambda r:r.abort()); box().press('Enter'); g.wait_for_timeout(400); ok(box().input_value()=='look at these two' and len(chips())==2,'nothing is lost when sending fails'); g.unroute('**/api/send')
    box().press('Enter'); g.wait_for_function("()=>document.querySelector('.msg.me')"); g.wait_for_timeout(300); ok(box().input_value()=='' and chips()==[],'sent, so the box is empty'); g.wait_for_function("()=>!document.querySelector('.busy')",timeout=20000); g.wait_for_timeout(900); to(1); to(0); ok(box().input_value()=='' and chips()==[],'and stays empty'); x=state()['bots'][0]; ok(not x['draft'] and not x.get('attached'),'on disk too')
    m=g.locator('.msg.me').last; m.hover(); m.locator('button[title=Reply]').click(); box().fill('about this'); to(1); ok(g.locator('.comp .top').count()==0,'no reply to someone else\'s message'); to(0); ok(g.locator('.comp .top').count()==1 and box().input_value()=='about this','what you were replying to is back'); g.click('.comp [aria-label="Cancel reply"]'); box().fill('')
    # another bot
    guv=names.index('Guv'); snoop=names.index('Snoop'); to(guv); box().fill('compare two cheap keyboards'); box().press('Enter'); g.wait_for_selector('.sent',timeout=15000); g.wait_for_function("()=>!document.querySelector('.busy')",timeout=20000); to(snoop); g.wait_for_selector('.msg.by')
    by=g.locator('.msg.by').first; r=by.bounding_box(); log=g.locator('.log').bounding_box(); own=g.locator('.msg:not(.me):not(.intro)').last.bounding_box()
    ok('Guv' in by.locator('.who').inner_text() and by.locator('.who canvas').count()==1,'it says which bot asks'); ok(r['x']+r['width']>own['x']+own['width'] and r['x']>own['x']+100,'on your side'); box().fill('and one of mine'); box().press('Enter'); g.wait_for_function("()=>document.querySelector('.msg.me:not(.by)')"); g.wait_for_function("()=>!document.querySelector('.busy')",timeout=20000); g.wait_for_timeout(300)
    col=lambda s:g.locator(s+' .bub').first.evaluate("e=>getComputedStyle(e).backgroundColor"); ok(col('.msg.by')==col('.msg:not(.me)')!=col('.msg.me:not(.by)'),'only your own words have the colour'); g.screenshot(path=O+'/asked.png')
    b.close()
finally: app.terminate(); llm.terminate()
print('FAILED:',bad)
