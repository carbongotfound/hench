# The login card: email and password with the vault toggle, a code, and what it leaves behind.
import subprocess,os,re,sys,threading,shutil,json
HERE=os.path.dirname(os.path.abspath(__file__))
from playwright.sync_api import sync_playwright
from common import hire
O='/tmp/hench-pics/login'; shutil.rmtree(O,ignore_errors=True); os.makedirs(O); D='/tmp/hench-login'; H=D+'-home'; [shutil.rmtree(x,ignore_errors=True) for x in (D,H)]; os.makedirs(H); bad=[]
def ok(c,w): print(('PASS ' if c else 'FAIL ')+w); c or bad.append(w)
open(H+'/hand','w').write(f'''#!/usr/bin/env python3
import sys,json
at=''
for l in sys.stdin:
    q=json.loads(l); d=q['do']; at=q.get('at') or at; d=='type' and open({H!r}+'/typed','a').write(at+'='+q['text']+';')
    print(json.dumps({{'app':'Google Chrome','window':'Sign in','site':['https://studio.example.com/login'],'role':'edit','name':at,'secret':at=='pass','pid':7}} if d=='what' else {{'text':'ok','idle':99999,'pid':7}}),flush=True)
'''); os.chmod(H+'/hand',0o755)
llm=subprocess.Popen([sys.executable,HERE+'/llm.py']); app=subprocess.Popen([os.environ.get('HENCH','/tmp/hench')],env={**os.environ,'HENCH_DATA':D,'HOME':H,'HENCH_SCREEN':H+'/hand'},stdout=subprocess.PIPE,text=True); url=re.search(r'http\S+',app.stdout.readline()).group(); threading.Thread(target=lambda:list(app.stdout),daemon=True).start()
typed=lambda: open(H+'/typed').read() if os.path.exists(H+'/typed') else ''
try:
  with sync_playwright() as p:
    b=p.chromium.launch(); g=b.new_context(viewport={'width':1360,'height':860},device_scale_factor=1.5).new_page(); g.on('pageerror',lambda e:(print('PAGE ERROR',e),bad.append(str(e))))
    g.goto(url); g.wait_for_selector('.start input'); api=lambda path,v: g.evaluate("([p,v])=>import('/lib.js').then(l=>l.api(p,v))",[path,v]); shot=lambda n:(g.wait_for_timeout(450),g.screenshot(path=f'{O}/{n}.png'))
    api('here',{'set':{'name':'Mac mini','kind':'mini'}}); api('provider',{'do':'save','provider':{'name':'Local','kind':'openai','url':'http://127.0.0.1:9922/v1','model':'m'}}); api('config',{'set':{'user':'Sam','screen':'on'}}); hire(g,range(3)); g.reload(); g.wait_for_selector('.tile'); g.click('.tile >> nth=0')
    ask=lambda:(g.fill('.comp textarea','get the new videos up'),g.press('.comp textarea','Enter'),g.wait_for_selector('.card.login',timeout=9000)); card=lambda s: g.locator('.card.login '+s)
    idle=lambda:(g.wait_for_function("()=>!document.querySelector('.busy, .line button[title^=Stop]')",timeout=15000),g.wait_for_timeout(300))
    def code():
        g.wait_for_selector('.card.login:has-text("Code for")'); ok(card('.switch').count()==0 and card('input').count()==1,'a code is one box, and is never kept')
    done=lambda:(card('input').fill('482913'),card('.btn.go').click(),g.wait_for_selector("text=You're in",timeout=9000))
    ask(); shot('1-card'); t=g.inner_text('.card.login'); ok('Sign in to studio.example.com' in t and 'Google Chrome on Mac mini' in t,'the card says which website, and where'); ok(g.evaluate("document.querySelector('.card.login input[type=password]')!==null") and card('.switch').get_attribute('aria-checked')=='true','password dots, and saving is on')
    card('.btn.go').click(); g.wait_for_timeout(200); ok(card('input').count()==2,'nothing goes without a password')
    card('.switch').click(); card('input >> nth=0').fill('sam@mail.com'); card('input >> nth=1').fill('hunter2-secret'); ok('Forgotten' in g.inner_text('.card.login'),'off: it says it gets forgotten'); shot('2-once'); g.press('.card.login input[type=password]','Enter'); code(); shot('3-code'); done(); shot('4-done')
    ok(typed()=='mail=sam@mail.com;pass=hunter2-secret;code=482913;',f'all three were typed into their boxes {typed()}'); ok('hunter2' not in subprocess.run(['grep','-r','hunter2',D],capture_output=True,text=True).stdout,"the password isn't in any file"); ok('hunter2' not in g.content(),'or anywhere in the window')
    ask2=lambda:(g.fill('.comp textarea','get the new videos up'),g.press('.comp textarea','Enter'),g.wait_for_selector('.card.login.open',timeout=9000))
    ask2(); o=g.locator('.card.login.open'); ok(o.locator('input[type=password]').count()==1,'used once means it asks again'); o.locator('input >> nth=0').fill('sam@mail.com'); o.locator('input >> nth=1').fill('hunter2-secret'); o.locator('.btn.go').click(); g.wait_for_selector('.card.login.open:has-text("Code for")'); g.locator('.card.login.open .btn:text-is("Not now")').click(); idle()
    ask2(); ok('Code for' in g.inner_text('.card.login.open'),'saved: next time only the code is asked for'); ok('hunter2' not in subprocess.run(['grep','-r','hunter2',D],capture_output=True,text=True).stdout,'and saved means locked')
    g.press('.comp textarea','Escape'); idle(); g.wait_for_timeout(300); ok(g.locator('.card.login.open').count()==0,'stopping closes the card')
    g.evaluate("import('/forms.js').then(m=>m.settings('vault'))"); g.wait_for_timeout(700); shot('5-vault'); g.click('dialog .closer'); api('config',{'set':{'theme':'light'}}); ask2(); shot('6-light')
    b.close()
finally: app.terminate(); llm.terminate()
print('FAILED:',bad)
