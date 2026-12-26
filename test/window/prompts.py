# Every prompt a bot can show, through the real window, plus pictures of the main screens.
import subprocess,os,shutil,re,sys,threading,json
HERE=os.path.dirname(os.path.abspath(__file__))
from playwright.sync_api import sync_playwright
from common import hire
D='/tmp/hench-prompts'; shutil.rmtree(D,ignore_errors=True); H='/tmp/hench-prompts-home'; shutil.rmtree(H,ignore_errors=True); os.makedirs(H); os.makedirs('/tmp/hench-e2e-junk',exist_ok=True)
O='/tmp/hench-pics/prompts'; shutil.rmtree(O,ignore_errors=True); os.makedirs(O)
llm=subprocess.Popen([sys.executable,HERE+'/llm.py']); app=subprocess.Popen([os.environ.get('HENCH','/tmp/hench')],env={**os.environ,'HENCH_DATA':D,'HOME':H},stdout=subprocess.PIPE,text=True); url=re.search(r'http\S+',app.stdout.readline()).group(); threading.Thread(target=lambda:list(app.stdout),daemon=True).start()
bad=[]; os.path.exists('/tmp/shop.log') and os.remove('/tmp/shop.log')
def ok(c,w): print(('PASS ' if c else 'FAIL ')+w); c or bad.append(w)
try:
  with sync_playwright() as p:
    b=p.chromium.launch(); g=b.new_context(viewport={'width':1360,'height':860},device_scale_factor=2).new_page(); g.on('pageerror',lambda e:(print('PAGE ERROR',e),bad.append(str(e))))
    g.goto(url); g.wait_for_selector('.start input'); g.wait_for_timeout(900); g.screenshot(path=f'{O}/start.png')
    api=lambda path,v: g.evaluate("([p,v])=>import('/lib.js').then(l=>l.api(p,v))",[path,v])
    api('here',{'set':{'name':'Mac mini','kind':'mini'}}); api('provider',{'do':'save','provider':{'name':'Local','kind':'openai','url':'http://127.0.0.1:9922/v1','model':'m'}}); api('config',{'set':{'user':'Sam'}})
    hire(g,[0,1,2,3,6])
    for n in ('Gmail','Shop'): print(n,api('app',{'do':'save','app':{'name':n,'cmd':f'{sys.executable} {HERE}/mcp_fake.py {n}'}}))
    g.evaluate("0"); g.reload(); g.wait_for_selector('.tile'); g.click('.tile >> nth=0'); g.wait_for_timeout(900); g.screenshot(path=f'{O}/home.png')
    say=lambda t:(g.fill('.comp textarea',t),g.press('.comp textarea','Enter'))
    idle=lambda:(g.wait_for_function("()=>!document.querySelector('.busy, .line button[title^=Stop]')",timeout=15000),g.wait_for_timeout(250))
    def prompt(name,text,after,full=False):
        say(text); g.wait_for_selector('.card.open',timeout=9000); g.wait_for_timeout(500)
        if full: g.screenshot(path=f'{O}/full-{name}.png')
        g.locator('.card.open').screenshot(path=f'{O}/{name}.png'); after(); idle()
    btn=lambda t: lambda: g.click(f'.card.open button:text-is("{t}")')
    prompt('send','mail sara about moving friday to 3',btn('Send'),True); ok('Sent to Sara' in g.inner_text('.log'),'sent after OK')
    n=g.locator('.card').count(); say('mail sara about friday at 3 and send it'); g.wait_for_timeout(1200); idle(); ok(g.locator('.card').count()==n and g.inner_text('.log').count('Sent to Sara')==2,'no card when the user already said send it')
    prompt('buy','order the $39 keyboard',btn('Buy'),True); ok(g.locator('text=Always allow').count()==0,'buying has no always'); prompt('push','ship it',btn('No')); prompt('delete','tidy up the junk folder',btn('Delete')); ok(not os.path.exists('/tmp/hench-e2e-junk'),'deleted after OK')
    prompt('risky','what is my server called',btn('No')); prompt('instructions','from now on only talk in one line',btn('Save')); prompt('question','ask me a question',btn('75%'))
    prompt('password','what is the weather',lambda:(g.fill('.card.open input','abc123'),g.click('.card.open button:text-is("Save")')))
    n=g.locator('.card').count(); say('tidy up the junk folder'); g.wait_for_selector('.card.open'); g.press('.comp textarea','Escape'); idle(); g.wait_for_timeout(400)
    say('mail sara about lunch'); g.wait_for_selector('.card.open:has-text("Gmail")'); say('yes'); idle(); ok(g.inner_text('.log').count('Sent to Sara')==3,'typing yes sends it'); far=lambda: g.evaluate("()=>{const s=document.querySelector('.scroll');return s.scrollHeight-s.scrollTop-s.clientHeight}"); ok(far()<3,'the chat follows along'); g.mouse.move(600,500); g.mouse.wheel(0,-500); g.wait_for_timeout(300); ok(far()>300,'scrolling up lets go'); g.click('.down button'); g.wait_for_timeout(700); ok(far()<3,'and the arrow goes back')
    say('order the $39 keyboard'); g.wait_for_selector('.card.open'); say('ok'); g.wait_for_timeout(800); ok(open('/tmp/shop.log').read().count('checkout')==1 and g.locator('.card.open').count()==1 and 'needs the Buy button' in g.inner_text('body'),'a typed ok does not buy (shop got 1 order, card still open, points at the button)'); say('no'); idle(); ok(g.locator('.card.open').count()==0,'a typed no closes it')
    g.keyboard.press('Control+n'); g.wait_for_timeout(500); g.screenshot(path=f'{O}/create.png'); g.click('dialog button[title=Close]')
    for t in ('devices','rules'): g.evaluate(f"import('/forms.js').then(m=>m.settings('{t}'))"); g.wait_for_timeout(700); g.screenshot(path=f'{O}/set-{t}.png'); g.click('dialog .closer')
    g.evaluate("import('/lib.js').then(l=>l.api('config',{set:{theme:'light'}}))"); g.wait_for_timeout(500); g.screenshot(path=f'{O}/light.png'); say('order the $39 keyboard'); g.wait_for_selector('.card.open'); g.wait_for_timeout(900); g.screenshot(path=f'{O}/light-wait.png'); b.close()
finally: app.terminate(); llm.terminate()
print('FAILED:',bad)
