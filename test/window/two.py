# Two real copies: a host and a device, both through their windows.
import json,subprocess,os,re,sys,threading,shutil,time
HERE=os.path.dirname(os.path.abspath(__file__))
from playwright.sync_api import sync_playwright
from common import hire
O='/tmp/hench-pics/two'; shutil.rmtree(O,ignore_errors=True); os.makedirs(O)
llm=subprocess.Popen([sys.executable,HERE+'/llm.py']); apps=[]; out={}
def run(name,**env):
    D=f'/tmp/two-{name}'; H=f'/tmp/two-{name}-home'; [shutil.rmtree(x,ignore_errors=True) for x in (D,H)]; os.makedirs(H)
    return again(name,**env)
def again(name,**env):
    a=subprocess.Popen([os.environ.get('HENCH','/tmp/hench')],env={**os.environ,'HENCH_DATA':f'/tmp/two-{name}','HOME':f'/tmp/two-{name}-home',**env},stdout=subprocess.PIPE,text=True); apps.append(a); url=re.search(r'http\S+',a.stdout.readline()).group(); out[name]=[]
    threading.Thread(target=lambda:[out[name].append(l) for l in a.stdout],daemon=True).start(); return a,url
bad=[]
def ok(c,w): print(('PASS ' if c else 'FAIL ')+w); c or bad.append(w)
try:
  with sync_playwright() as p:
    b=p.chromium.launch(); err=lambda e:(print('PAGE ERROR',e),bad.append(str(e)))
    A,ua=run('mini',HENCH_MESH='127.0.0.1'); W,uw=run('pc',HENCH_OPENED='/tmp/two-opened')
    m=b.new_context(viewport={'width':1360,'height':860}).new_page(); w=b.new_context(viewport={'width':1360,'height':860}).new_page()
    for g in (m,w): g.on('pageerror',err)
    # a picture of real names and systems, which a Linux test machine can't have
    def dress(g,me): g.route('**/api/state',lambda r:(lambda x:r.fulfill(response=x,body=x.text().replace('"os":"linux"','"os":"darwin"',1)) if x.status==200 else r.fulfill(response=x))(r.fetch()))
    dress(m,0); dress(w,1)
    S=lambda g,n:(g.wait_for_timeout(350),g.screenshot(path=f'{O}/{n}.png'))
    m.goto(ua); m.wait_for_selector('.start input'); S(m,'01-start')
    m.evaluate("import('/lib.js').then(l=>l.api('here',{set:{name:'Mac mini',kind:'mini'}}))"); m.reload(); m.wait_for_selector('.start input')
    m.evaluate("import('/lib.js').then(async l=>{await l.api('provider',{do:'save',provider:{name:'Local',kind:'openai',url:'http://127.0.0.1:9922/v1',model:'big-model',cheap:'small-model'}});await l.api('config',{set:{user:'Sam'}})})"); hire(m,range(3))
    ok(m.locator('text=Share').count()==0,'no Share button'); S(m,'03-host')
    w.goto(uw); w.wait_for_selector('.start input'); w.evaluate("import('/lib.js').then(l=>l.api('here',{set:{name:'Windows PC',kind:'desktop'}}))"); w.reload(); w.wait_for_selector('.other')
    m.click('.who-am-i'); S(m,'04-devices'); m.click('text=Get a code'); m.wait_for_selector('.code .big'); S(m,'05-code'); code=m.inner_text('.code .big')
    w.click('.other'); w.wait_for_timeout(300); S(w,'06-join'); w.fill('dialog input >> nth=0','127.0.0.1'); w.fill('dialog input >> nth=1','WRNG-CDEE'); w.click('dialog button.go'); w.wait_for_function("()=>/wrong or old/.test(document.body.innerText)",timeout=8000); ok('wrong or old code' in w.inner_text('body'),'wrong code refused')
    w.fill('dialog input >> nth=1',code); w.click('dialog button.go'); w.wait_for_selector('.tile',timeout=15000); m.wait_for_timeout(700)
    ok('is linked' in m.inner_text('body'),'host says it linked'); S(m,'07-linked'); m.keyboard.press('Escape'); 
    w.evaluate("0"); w.reload(); w.wait_for_selector('.tile'); w.wait_for_timeout(900); S(w,'08-device'); ok('Windows PC' in w.inner_text('.foot') and 'On Mac mini' in w.inner_text('.foot'),'device name in the booth')
    # Updates on a linked computer. Its own Hench is pretended, since a test copy has nothing to download.
    fake={}; did=[]
    def here(r): r.fulfill(json={**r.fetch().json(),**fake})
    def upd(r):
        do=r.request.post_data_json['do']; did.append(do)
        if fake.get('updateErr'): return r.fulfill(status=400,json={'error':fake['updateErr']})
        if do=='check': fake['update']='9.9.9'
        r.fulfill(json={'ready':fake.get('update','')})
    w.route('**/api/here',here); w.route('**/api/update',upd); back=lambda:(w.evaluate("window.dispatchEvent(new Event('focus'))"),w.wait_for_timeout(500))
    ok(w.locator('.upd').count()==0,'no update button when nothing is new')
    fake['version']='0.0.9'; back(); S(w,'08b-update'); ok(w.locator('.upd').count()==1 and w.locator('.nudge').count()==1 and did==['check'],'older than its main computer: fetches the update and asks %s'%did); back(); ok(did==['check'],'never installs by itself')
    w.click('.nudge >> text=Later'); back(); ok(w.locator('.nudge').count()==0 and w.locator('.upd').count()==1,'Later hides the question, the button stays')
    w.click('.upd'); w.wait_for_timeout(700); ok(did==['check','now'],'yes installs it %s'%did)
    # both have one waiting: the main one goes first and waits for its bot
    did.clear(); nxt={'ready':'9.9.9','yes':False,'err':''}; one={'x':{'chat':'','bot':'','state':'thinking'}}; runs=[]; w.evaluate("delete localStorage.updateLater")
    def state(r): j=r.fetch().json(); j['next']=nxt; j['runs']=runs; r.fulfill(json=j)
    def main(r): did.append('main'); nxt['yes']=True; r.fulfill(json=None)
    w.route('**/api/state',state); w.route('**/api/update/main',main); guv=w.evaluate("import('/app.js').then(m=>m.st.bots[0].id)"); runs.append({'chat':guv,'bot':guv,'state':'Sorting files','tool':''}); w.evaluate("import('/app.js').then(async m=>{await m.load();await m.freshHere()})"); w.wait_for_timeout(300); S(w,'08c-ask'); w.click('.nudge button.go'); w.wait_for_timeout(500); S(w,'08c-waits')
    ok(did==['main'] and 'As soon as Guv is done' in w.inner_text('.nudge'),'both: the main computer first, once its bot is done %s'%did)
    S(w,'08e-installing'); w.click('.nudge .shut'); back(); ok(w.locator('.nudge').count()==0,'the popup can be closed while it waits')
    nxt.update(ready='',yes=False); runs.clear(); w.evaluate("import('/app.js').then(async m=>{await m.load();await m.freshHere()})"); w.wait_for_timeout(500); ok(did==['main','now'],'then this one, also with the popup closed %s'%did); w.unroute('**/api/state'); w.unroute('**/api/update/main'); fake.pop('version')
    # what it says about which computer, and that one yes is enough
    V=json.loads(w.evaluate("import('/lib.js').then(l=>l.api('here')).then(JSON.stringify)"))['hostVersion']; nxt={'ready':'','yes':False,'err':''}; runs.clear(); w.route('**/api/state',state); w.route('**/api/update/main',main); anew=lambda:(w.evaluate("import('/app.js').then(async m=>{await m.load();await m.freshHere()})"),w.wait_for_timeout(500)); pop=lambda:w.inner_text('.nudge') if w.locator('.nudge').count() else ''
    w.evaluate("delete localStorage.updateLater; delete localStorage.installing"); did.clear(); fake.clear(); fake.update(version=V); nxt['ready']=V; anew(); ok(pop()=='' and w.locator('.upd').count()==0,'both have it already: old news about the main one is no reason to ask %r %s'%(pop(),w.locator('.upd').all_inner_texts()))
    fake.update(version='0.0.9',update=V); nxt['ready']=''; anew(); S(w,'08f-only-here'); ok('still has 0.0.9' in pop() and 'Mac mini already has' in pop(),'only this one is behind, and it says so: %r'%pop())
    fake.update(version='9.9.9',update='',hostVersion='0.0.9'); nxt['ready']='9.9.9'; anew(); S(w,'08g-only-main'); ok('Mac mini can get 9.9.9' in pop() and 'already has it' in pop(),'only the main one is behind: %r'%pop())
    fake.update(version='0.0.9'); slow=[1]
    def upd2(r):
        do=r.request.post_data_json['do']; did.append(do)
        if do=='check' and slow: slow.pop(); return r.fulfill(status=400,json={'error':"couldn't reach GitHub"})
        if do=='check': fake['update']='9.9.9'
        r.fulfill(json={'ready':fake.get('update','')})
    w.unroute('**/api/update'); w.route('**/api/update',upd2); anew(); did.clear(); w.click('.nudge button.go'); w.wait_for_timeout(600); ok(did==['check','main'],'its own download failed, the main one goes ahead %s'%did)
    nxt.update(ready='',yes=False); fake.update(hostVersion='9.9.9'); anew(); t=pop(); w.evaluate("window.dispatchEvent(new Event('focus'))"); w.wait_for_timeout(900); ok('Install' not in t.split() and did[-2:]==['check','now'],'then this one gets it without asking again: %r %s'%(t,did))
    w.unroute('**/api/update'); w.route('**/api/update',upd); w.unroute('**/api/state'); w.unroute('**/api/update/main'); fake.clear(); w.evaluate("delete localStorage.installing")
    did.clear(); fake['version']='0.0.9'; fake.update(update='',updateErr='GitHub wants a key first, because the code is private'); back(); S(w,'08c-stuck'); w.click('text=Can\'t update'); S(w,'08d-page'); ok('Mac mini has version' in w.inner_text('dialog') and 'let Mac mini in' in w.inner_text('dialog'),'says why it cannot update')
    w.click('text=Check now'); w.wait_for_timeout(400); ok(w.locator('dialog >> text=Check now').count()==1,'the check button comes back after a failed check')
    w.keyboard.press('Escape'); w.unroute('**/api/here'); w.unroute('**/api/update'); back()
    # the menu
    q=w.locator('.tile').nth(1).bounding_box(); menus=lambda:w.locator('.menu').count(); w.mouse.move(q['x']+30,q['y']+70); w.mouse.down(button='right'); w.wait_for_timeout(200); w.mouse.move(q['x']+26,q['y']+66); w.mouse.up(button='right'); w.wait_for_timeout(200); S(w,'08e-menu')
    ok(menus()==1 and w.locator('.menu').get_attribute('popover')=='manual','the menu stays after letting go'); w.keyboard.press('Escape'); ok(menus()==0,'Esc closes it')
    w.locator('.tile').nth(1).click(button='right'); w.locator('.tile').nth(0).click(button='right'); w.wait_for_timeout(150); ok(menus()==1,'one menu at a time'); w.mouse.click(600,500); ok(menus()==0,'pressing elsewhere closes it')
    w.click('.tile >> nth=0'); w.wait_for_timeout(300)
    def say(g,t): g.fill('.comp textarea',t); g.press('.comp textarea','Enter')
    def idle(g): g.wait_for_function("()=>!document.querySelector('.busy, .line button[title^=Stop]')",timeout=20000); g.wait_for_timeout(200)
    say(w,'compare two cheap keyboards'); w.wait_for_timeout(500); S(w,'09-working'); idle(w); S(w,'10-answer'); ok('wins at $39' in w.inner_text('.log'),'the host answered')
    ok('wins at $39' in m.inner_text('.log') or m.locator('.tile').count()>0,'both windows live')
    say(w,'tidy up the junk folder'); w.wait_for_selector('.card.open'); w.wait_for_timeout(500); S(w,'11-waiting'); w.press('.comp textarea','Escape'); idle(w)
    say(w,'slow please'); w.wait_for_timeout(1200); S(w,'12-talking'); w.press('.comp textarea','Escape'); idle(w)
    # rename right where the name is
    w.click('.who-am-i',button='right'); w.fill('dialog input','Gaming rig'); w.click('dialog button.go'); w.wait_for_timeout(1500); ok('Gaming rig' in w.inner_text('.foot'),'renamed'); m.wait_for_timeout(300); m.click('.who-am-i'); m.wait_for_timeout(500); ok('Gaming rig' in m.inner_text('dialog'),'host knows the new name'); S(m,'13-host-devices'); m.keyboard.press('Escape')
    w.click('.who-am-i'); S(w,'14-device-devices'); w.keyboard.press('Escape')
    # the host goes to sleep and comes back
    A.terminate(); A.wait(); w.wait_for_selector('.lost',timeout=9000); w.wait_for_timeout(1300); S(w,'15-asleep'); w.reload(); w.wait_for_selector('.away'); w.wait_for_timeout(900); S(w,'16-away')
    again('mini',HENCH_MESH='127.0.0.1'); w.wait_for_selector('.tile',timeout=40000); ok(True,'came back by itself'); w.wait_for_timeout(1500)
    say(w,'show me code')
    try: w.wait_for_selector('.bub pre',timeout=12000)
    except Exception: S(w,'99-stuck'); print(w.evaluate("fetch('/api/state').then(r=>r.json()).then(s=>JSON.stringify([s.runs,s.last]))"))
    ok(w.locator('.bub pre').count()>0,'works again after the host returned')
    print('RAM MB',[int(open(f'/proc/{a.pid}/statm').read().split()[1])*4096//10**6 for a in apps if a.poll() is None]); b.close()
finally: [a.terminate() for a in apps]; llm.terminate()
print('FAILED:',bad)
