# The same screens in two versions: python3 tour.py /tmp/hench-old old | python3 tour.py /tmp/hench new
import subprocess,os,re,shutil,threading,sys,json
HERE=os.path.dirname(os.path.abspath(__file__))
from playwright.sync_api import sync_playwright
from common import hire
BIN,WHO=sys.argv[1:3]; new=WHO=='new'; W,H=1440,900
D='/tmp/hench-tour-'+WHO; shutil.rmtree(D,ignore_errors=True); shutil.rmtree(D+'-h',ignore_errors=True); os.makedirs(D+'-h'); O='/tmp/hench-pics/tour-'+WHO; shutil.rmtree(O,ignore_errors=True); os.makedirs(O)
os.makedirs(D+'-h/w',exist_ok=True)
llm=subprocess.Popen([sys.executable,HERE+'/llm.py']); app=subprocess.Popen([BIN],env={**os.environ,'HENCH_DATA':D,'HOME':D+'-h'},stdout=subprocess.PIPE,text=True); url=re.search(r'http\S+',app.stdout.readline()).group(); threading.Thread(target=lambda:list(app.stdout),daemon=True).start()
try:
  with sync_playwright() as p:
    b=p.chromium.launch(); g=b.new_context(viewport={'width':W,'height':H},device_scale_factor=2).new_page(); g.set_default_timeout(8000); g.on('pageerror',lambda e:print('ERR',e))
    g.route('**/api/icon*',lambda r:r.fulfill(content_type='image/svg+xml',body='<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16"><rect width="16" height="16" fill="#888"/></svg>'))
    api=lambda path,v: g.evaluate("([p,v])=>import('/lib.js').then(l=>l.api(p,v))",[path,v]); S=lambda: g.evaluate("import('/lib.js').then(l=>l.api('state'))")
    shot=lambda n: (g.wait_for_timeout(350),g.screenshot(path=f'{O}/{n}.png'))
    g.goto(url); g.wait_for_selector('.start input'); g.wait_for_timeout(300)
    api('here',{'set':{'name':'Mac mini','kind':'mini'}}); api('provider',{'do':'save','provider':{'name':'Local','kind':'openai','url':'http://127.0.0.1:9922/v1','model':'m'}}); api('config',{'set':{'user':'Sam'}})
    hire(g); ids={x['name']:x['id'] for x in S()['bots']}
    if not new: g.evaluate("0"); g.reload(); g.wait_for_selector('.tile')
    g.click('.tile[aria-label=Guv]'); g.mouse.move(700,400); g.wait_for_timeout(2600); shot('hello')
    idle=lambda: (g.wait_for_timeout(500),g.wait_for_function("()=>!document.querySelector('.busy')",timeout=20000),g.wait_for_timeout(300))
    say=lambda t: (g.fill('.comp textarea',t),g.press('.comp textarea','Enter'))
    say('compare two cheap keyboards'); idle(); say('every weekday at 8 tell me what is due'); idle()
    say('my downloads folder is a mess, sort it out'); g.wait_for_selector('.sweep'); g.wait_for_timeout(700); g.mouse.move(700,300); shot('working'); idle(); g.mouse.move(300,860); g.wait_for_timeout(2500); shot('chat')
    for x in ('Has a test on Thursday','Prefers short answers with the number first','Works on Windows, the Mac mini runs the bots'): api('fact',{'do':'save','text':x,'chat':ids['Guv'],'on':False})
    for l,u in (('GitHub','sam@mail.com'),('School portal','sam.k'),('Bookshop','sam')): api('vault',{'text':'x'*20,'set':{'label':l,'user':u,'site':''}})
    fake='python3 '+HERE+'/mcp_fake.py '
    for n,c in (('Gmail',fake+'Gmail'),('Shop',fake+'Shop')): i=api('app',{'do':'save','app':{'name':n,'cmd':c}}); api('app',{'do':'test','app':{'id':i}})
    g.reload(); g.wait_for_selector('.msg'); g.wait_for_timeout(600)
    if new:
        g.click('.pill .tabs >> text=Bot settings'); shot('setup'); g.click('.subs >> text=Knows'); shot('knows'); g.click('.subs >> text=Files'); shot('files'); g.click('.pill .tabs >> text=Routines'); shot('routines'); g.click('.pill .tabs >> text=Chat')
    say('mail sara about friday'); g.wait_for_selector('.card.open'); g.wait_for_timeout(500); shot('card'); g.click('.card.open button >> text=No'); idle()
    g.evaluate("import('/apps.js').then(m=>m.apps())"); g.wait_for_timeout(500); shot('apps'); g.click('dialog .closer')
    for t in ('general','vault'): g.evaluate(f"import('/forms.js').then(m=>m.settings('{t}'))"); shot('set-'+t); g.click('dialog .closer')
    g.evaluate("import('/forms.js').then(m=>m.newBot())"); g.fill('.maker input','Dibs'); shot('maker'); g.keyboard.press('Escape')
    api('bot',{'id':ids['Guv'],'set':{'pinned':True}})
    for n in ('Noggin','Blurb'): api('bot',{'id':ids[n],'set':{'section':'School'}})
    api('bot/do',{'id':ids['Snoop'],'do':'unread'}); g.reload(); g.wait_for_selector('.msg'); g.wait_for_timeout(500); shot('sections')
    api('config',{'set':{'theme':'light'}}); g.reload(); g.wait_for_selector('.msg'); g.wait_for_timeout(500); shot('light')
    g.set_viewport_size({'width':760,'height':680}); g.wait_for_timeout(300); shot('narrow')
    b.close()
finally: app.terminate(); llm.terminate()
