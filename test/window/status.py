# The status line: dots, then the bot's own words, never a command. Pictures for the comparison with the video.
import subprocess,os,shutil,re,sys,threading
HERE=os.path.dirname(os.path.abspath(__file__))
from playwright.sync_api import sync_playwright
from common import hire
D='/tmp/hench-status'; shutil.rmtree(D,ignore_errors=True); H=D+'-home'; shutil.rmtree(H,ignore_errors=True); os.makedirs(H); O='/tmp/hench-pics/status'; shutil.rmtree(O,ignore_errors=True); os.makedirs(O)
llm=subprocess.Popen([sys.executable,HERE+'/llm.py']); app=subprocess.Popen([os.environ.get('HENCH','/tmp/hench')],env={**os.environ,'HENCH_DATA':D,'HOME':H},stdout=subprocess.PIPE,text=True); url=re.search(r'http\S+',app.stdout.readline()).group(); threading.Thread(target=lambda:list(app.stdout),daemon=True).start()
bad=[]
def ok(c,w): print(('PASS ' if c else 'FAIL ')+w); c or bad.append(w)
try:
  with sync_playwright() as p:
    b=p.chromium.launch(); g=b.new_context(viewport={'width':1920,'height':1032},record_video_dir=O,record_video_size={'width':1920,'height':1032}).new_page(); g.on('pageerror',lambda e:(print('PAGE ERROR',e),bad.append(str(e)))); g.goto(url); g.wait_for_selector('.start input')
    # favicons can't be fetched in the sandbox, so stand in for them
    g.route('**/api/icon*',lambda r:r.fulfill(content_type='image/svg+xml',body='<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16"><rect width="16" height="16" rx="4" fill="#888"/></svg>'))
    api=lambda path,v: g.evaluate("([p,v])=>import('/lib.js').then(l=>l.api(p,v))",[path,v])
    api('here',{'set':{'name':'Mac mini','kind':'mini'}}); api('provider',{'do':'save','provider':{'name':'Local','kind':'openai','url':'http://127.0.0.1:9922/v1','model':'m'}}); api('config',{'set':{'user':'Sam'}})
    hire(g,range(3)); g.reload(); g.wait_for_selector('.tile'); g.click('.tile >> nth=0'); g.mouse.move(1500,500); g.wait_for_timeout(500)
    g.evaluate("""()=>{window.seen=[];const t=()=>{const b=document.querySelector('.busy');const s=!b?'':b.querySelector('.dots')?'dots':b.textContent;if(s!==seen.at(-1))seen.push(s);requestAnimationFrame(t)};t()}""")
    import time; t0=time.time(); g.fill('.comp textarea','my downloads folder is a mess, sort it out'); g.press('.comp textarea','Enter')
    g.wait_for_selector('.dots'); g.wait_for_timeout(150); g.screenshot(path=O+'/1.png'); g.wait_for_selector('.sweep'); g.wait_for_timeout(700); g.screenshot(path=O+'/2.png')
    for i in range(12): g.wait_for_timeout(130); g.locator('.busy').screenshot(path=f'{O}/s{i:02d}.png')
    g.wait_for_selector('text=Want me to bin'); g.wait_for_function("()=>!document.querySelector('.busy')"); g.wait_for_timeout(500); g.mouse.move(700,500); g.screenshot(path=O+'/3.png')
    seen=g.evaluate('seen'); print(seen); ok([x for x in seen if x][:4]==['dots','Looking through Downloads','Reading the invoices','Sorting your files'],'status line runs in order')
    t=g.inner_text('.log'); ok('sleep' not in t and 'steps' not in t and 'Ran ' not in t,'no commands left in the chat')
    g.locator('.msg:not(.me)').last.hover(); g.locator('.msg:not(.me) >> nth=-1 >> button[title=More]').click(); g.click('text=What it did'); g.wait_for_timeout(300); g.screenshot(path=O+'/4.png'); ok('Ran sleep 2' in g.inner_text('dialog'),'the details are still there under More')
    b.close()
finally: app.terminate(); llm.terminate()
print('FAILED:',bad)
