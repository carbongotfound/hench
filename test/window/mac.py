# macOS's two switches on a linked Mac: the card, going on by itself, the picture in the chat, and Settings, Permissions.
import subprocess,os,re,sys,threading,shutil,io,base64
HERE=os.path.dirname(os.path.abspath(__file__))
from playwright.sync_api import sync_playwright
from common import hire,SLICED
from PIL import Image,ImageDraw,ImageFont
O='/tmp/hench-pics/mac'; shutil.rmtree(O,ignore_errors=True); os.makedirs(O); bad=[]
def ok(c,w): print(('PASS ' if c else 'FAIL ')+w); c or bad.append(w)
i=Image.new('RGB',(1000,620),'#f6f5f1'); d=ImageDraw.Draw(i); f=lambda n: ImageFont.truetype(HERE+'/../../ui/sans.ttf',n)
d.rectangle((0,0,1000,52),fill='#e9e7e1'); d.rectangle((0,52,260,620),fill='#edebe5'); [d.ellipse((20+k*26,19,34+k*26,33),fill=c) for k,c in enumerate(('#ff5f57','#febc2e','#28c840'))]
d.rounded_rectangle((14,72,246,132),10,fill='#f7d774'); d.text((28,80),'Shopping',font=f(19),fill='#222'); d.text((28,104),'Milk, eggs, coffee',font=f(15),fill='#665'); d.text((300,84),'Shopping',font=f(34),fill='#222'); [d.text((300,150+k*40),'•  '+t,font=f(23),fill='#333') for k,t in enumerate(('Milk','Eggs','Coffee'))]
b=io.BytesIO(); i.save(b,'JPEG'); pic=base64.b64encode(b.getvalue()).decode()
def hand(name,*on):
    D=f'/tmp/mac-{name}-hand/'; shutil.rmtree(D,ignore_errors=True); os.makedirs(D); [open(D+k,'w') for k in on]
    open(D+'hand','w').write(f'''#!/usr/bin/env python3
import sys,json,os,time
on=lambda k: os.path.exists({D!r}+k)
if len(sys.argv)>1:
    if sys.argv[1]=='--allow': open({D!r}+'asked-'+sys.argv[2],'w')
    print(json.dumps({{'hands':on('hands'),'eyes':on('eyes')}})); sys.exit()
eyes=on('eyes')
for l in sys.stdin:
    q=json.loads(l); d=q['do']; d=='peek' and open({D!r}+'side','w').write(str(q.get('x',0))); d=='see' and eyes and time.sleep(14); d=='peek' and open({D!r}+'peeks','a').write('x'); need={{'see':None if eyes else 'eyes','peek':None,'idle':None}}.get(d,None if on('hands') else 'hands')
    print(json.dumps({{'text':'no','need':need}} if need else {{'text':'Picture 1000x620','pic':{pic!r},'pid':7}} if d=='see' else {{'pic':{pic!r},'px':.42,'py':.55}} if d=='peek' else {{'text':'ok','idle':99999,'pid':7}}),flush=True)
'''); os.chmod(D+'hand',0o755); return D
llm=subprocess.Popen([sys.executable,HERE+'/llm.py']); apps=[]
def run(name,**env):
    D=f'/tmp/mac-{name}'; H=D+'-home'; [shutil.rmtree(x,ignore_errors=True) for x in (D,H)]; os.makedirs(H)
    a=subprocess.Popen([os.environ.get('HENCH','/tmp/hench')],env={**os.environ,'HENCH_DATA':D,'HOME':H,**env},stdout=subprocess.PIPE,text=True); apps.append(a); url=re.search(r'http\S+',a.stdout.readline()).group(); threading.Thread(target=lambda:list(a.stdout),daemon=True).start(); return url
try:
  with sync_playwright() as p:
    b=p.chromium.launch(); mini,air=hand('mini','hands','eyes'),hand('air'); um=run('mini',HENCH_MESH='127.0.0.1',HENCH_SCREEN=mini+'hand'); ua=run('air',HENCH_SCREEN=air+'hand')
    m,a=[b.new_context(viewport={'width':1360,'height':860},device_scale_factor=1.5).new_page() for _ in 'ma']
    for g in (m,a): g.on('pageerror',lambda e:(print('PAGE ERROR',e),bad.append(str(e)))); g.route('**/api/state',lambda r:(lambda x:r.fulfill(response=x,body=x.text().replace('"os":"linux"','"os":"darwin"')))(r.fetch()))
    api=lambda g,path,v: g.evaluate("([p,v])=>import('/lib.js').then(l=>l.api(p,v))",[path,v]); shot=lambda n:(m.wait_for_timeout(350),m.screenshot(path=f'{O}/{n}.png'))
    m.goto(um); m.wait_for_selector('.start input'); api(m,'here',{'set':{'name':'Mac mini','kind':'mini'}}); api(m,'provider',{'do':'save','provider':{'name':'Local','kind':'openai','url':'http://127.0.0.1:9922/v1','model':'m'}}); api(m,'config',{'set':{'user':'Sam','screen':'on'}}); hire(m,range(3))
    a.goto(ua); a.wait_for_selector('.start input'); api(a,'here',{'set':{'name':'MacBook Air','kind':'laptop'}}); m.click('.who-am-i'); m.click('text=Get a code'); m.wait_for_selector('.code .big'); api(a,'join',{'text':'127.0.0.1','id':m.inner_text('.code .big')}); m.wait_for_timeout(1200); m.evaluate("0"); m.reload(); m.wait_for_selector('.tile'); m.click('.tile >> nth=0')
    m.fill('.comp textarea','put my shopping list in notes on my macbook'); m.press('.comp textarea','Enter'); m.wait_for_selector('.card.mac.open'); shot('1-card')
    t=m.inner_text('.card.mac'); ok('MacBook Air' in t and m.locator('.card.mac .btn:text-is("Open")').count()==2,'one card with both switches')
    m.click('.card.mac .btn.go'); m.wait_for_timeout(400); ok(os.path.exists(air+'asked-hands') and not os.path.exists(mini+'asked-hands'),'Open shows the switch on the MacBook, not on the mini')
    open(air+'hands','w'); m.wait_for_selector('.card.mac .yes'); shot('2-half'); ok(m.locator('.card.mac .btn:text-is("Open")').count()==1,'the first one gets its tick by itself')
    m.evaluate("import('/forms.js').then(m=>m.settings('rules'))"); m.wait_for_function("()=>document.querySelectorAll('dialog .yes').length===2"); m.locator('dialog .gr >> nth=1').scroll_into_view_if_needed(); shot('3-settings'); ok(m.locator('dialog .btn:text-is("Open")').count()==1,'Settings shows both Macs')
    open(air+'eyes','w'); m.wait_for_function("()=>!document.querySelector('dialog .yes ~ .btn') && document.querySelectorAll('dialog .yes').length===2 && ![...document.querySelectorAll('dialog .btn')].some(b=>b.textContent==='Open')",timeout=6000); ok(True,'and notices the last switch'); m.click('dialog .closer')
    m.wait_for_selector('.glass img',timeout=9000); m.wait_for_timeout(1300); shot('6-watching'); peeks=lambda:os.path.getsize(air+'peeks'); ok('Guv on MacBook Air' in m.inner_text('.eye') and m.locator('.glass .av').is_visible() and peeks()>1,'the MacBook can be watched live, with the bot at the pointer')
    m.click('.eye .btn:text-is("Hide")'); m.wait_for_timeout(600); n=peeks(); m.wait_for_timeout(1300); ok(peeks()==n and not m.locator('.glass').count(),'hidden: no more pictures are taken'); m.click('.eye .btn:text-is("Watch")')
    m.wait_for_selector('.glass img'); s=m.evaluate("import('/lib.js').then(l=>l.api('watch',(([chat,id])=>({chat,id}))(document.querySelector('.eye').dataset.key.split('|'))))"); cut=[]
    for x,y in ((0,0),(1,0),(0,1),(1,1)): m.unroute('**/api/watch'); m.route('**/api/watch',lambda r,_,x=x,y=y:r.fulfill(json={**s,'x':x,'y':y})); m.wait_for_timeout(1300); cut+=m.evaluate(SLICED)
    m.unroute('**/api/watch'); ok(not cut,f'and the bot stays whole in every corner of the picture {cut}')
    m.wait_for_selector('.pic img',timeout=24000); m.wait_for_selector('text=The shopping list is in Notes'); m.wait_for_timeout(700); shot('4-done'); ok(m.locator('.eye').count()==0,'and it goes when the job is done'); ok(m.locator('.card.open').count()==0 and 'Switched on' in m.inner_text('.card.mac'),'went on without anyone saying go, and showed the picture')
    api(m,'config',{'set':{'theme':'light'}}); m.wait_for_timeout(400); shot('5-light'); m.fill('.comp textarea','put my shopping list in notes on my macbook'); m.press('.comp textarea','Enter'); m.wait_for_selector('.glass img',timeout=9000); m.wait_for_timeout(900); shot('7-light'); cut=[]
    ok(m.locator('.eye .btn:text-is("Full screen")').count()==0 and m.locator('.eye .ptr').is_visible(),'the mouse is there too, and no full screen button')
    m.click('.eye .glass'); m.wait_for_selector('.wide .glass img'); small=m.locator('.log .eye img').bounding_box(); m.wait_for_timeout(1400); v=m.viewport_size; i=m.locator('.wide .glass img').bounding_box(); q=m.locator('.wide .eye').bounding_box(); shot('8-big')
    ok(i['width']>1.5*small['width'] and q['x']>=12 and q['y']>=12 and q['x']+q['width']<=v['width']-12 and q['y']+q['height']<=v['height']-12 and m.evaluate("!document.fullscreenElement"),f'a click on the picture makes the card big, inside the window {i}')
    p,av=m.locator('.wide .ptr').bounding_box(),m.locator('.wide .av canvas').bounding_box(); f=m.evaluate("import('/lib.js').then(l=>l.api('watch',(([chat,id])=>({chat,id}))(document.querySelector('.eye').dataset.key.split('|'))))"); ok(abs(p['x']+6-i['x']-f['x']*i['width'])<3 and abs(p['y']+3-i['y']-f['y']*i['height'])<3 and p['x']+12<av['x']+av['width']/2,'the mouse is exactly where it is over there, the bot next to it')
    for x,y in ((0,0),(1,1)): m.unroute('**/api/watch'); m.route('**/api/watch',lambda r,_,x=x,y=y:r.fulfill(json={**s,'x':x,'y':y})); m.wait_for_timeout(1300); cut+=m.evaluate(SLICED)
    m.unroute('**/api/watch'); m.wait_for_timeout(1200); ok(int(open(air+'side').read())==2000,'with a sharper picture'); m.keyboard.press('Escape'); m.wait_for_selector('.wide',state='detached'); m.click('.eye .glass'); m.click('.wide .glass'); m.wait_for_selector('.wide',state='detached'); m.wait_for_timeout(1300); ok(m.locator('.eye .glass img').count()==1 and int(open(air+'side').read())==0,'Esc or another click makes it small, and the bot goes on')
    ok(not cut,f'and the bot is whole in there too {cut}'); m.click('.eye .btn:text-is("Stop")'); m.wait_for_function("()=>!document.querySelector('.eye, .busy')",timeout=4000); ok(True,'Stop stops the bot')
    # the MacBook is off: nothing to switch on there
    os.remove(air+'hands'); os.remove(air+'eyes'); apps[1].terminate(); m.wait_for_function("()=>import('/app.js').then(async x=>{await x.load();return x.st.computers.some(c=>!c.online)})",timeout=30000)
    m.evaluate("import('/forms.js').then(m=>m.settings('rules'))"); m.wait_for_selector('dialog >> text=Not connected right now',timeout=6000); m.locator('dialog .gr >> nth=1').scroll_into_view_if_needed(); shot('9-off'); ok(m.locator('dialog .btn:text-is("Open")').count()==0 and 'MacBook Air' in m.inner_text('dialog') and m.locator('dialog .yes').count()==1,'a Mac that is off shows no switches')
    b.close()
finally: [x.terminate() for x in apps]; llm.terminate()
print('FAILED:',bad)
