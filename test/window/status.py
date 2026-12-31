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
    # your own messages: copy, a selection you can see, and buttons that stay with a long one
    g.keyboard.press('Escape'); g.evaluate("navigator.clipboard.writeText=async t=>{window.copied=t}"); g.fill('.comp textarea','\n'.join(f'line {i} of what I want' for i in range(70))); g.press('.comp textarea','Enter'); g.wait_for_function("()=>!document.querySelector('.busy')"); g.wait_for_timeout(500)
    me=g.locator('.msg.me').last; box=g.locator('.log').evaluate_handle("e=>{while(e&&e.scrollHeight<=e.clientHeight+1||getComputedStyle(e).overflowY==='visible')e=e.parentElement;return e}"); me.evaluate("(m,s)=>{s.scrollTop+=m.getBoundingClientRect().top+500}",box); g.wait_for_timeout(300); g.mouse.move(5,600); bb=me.locator('.bub').bounding_box(); g.mouse.move(bb['x']+60,600); g.wait_for_timeout(300); g.screenshot(path=O+'/mine.png')
    t=me.locator('.tools').bounding_box(); ok(bb['y']<0 and 150<t['y']<900,f"the buttons stay in sight on a long message of yours (it starts at {int(bb['y'])}, they're at {int(t['y'])})"); me.locator('button[title=Copy]').click(); g.wait_for_timeout(200); ok(g.evaluate('copied').startswith('line 0 of') and g.evaluate('copied').endswith('line 69 of what I want'),'and Copy copies all of it')
    c=me.locator('.bub p').first.evaluate("e=>[getComputedStyle(e,'::selection').backgroundColor,getComputedStyle(e.closest('.bub')).backgroundColor,getComputedStyle(e,'::selection').color]"); ok(c[0]!=c[1] and c[2]==c[1],f'selected text of yours can be seen {c}')
    g.click('.tile >> nth=0',button='right'); g.wait_for_selector('.menu'); g.evaluate("document.hasFocus=()=>false; dispatchEvent(new Event('blur'))"); g.wait_for_timeout(1500); ok(g.locator('.menu').count()==0,'an open menu closes when you go to another window')
    look="()=>{const c=[...document.querySelectorAll('.av canvas')].sort((a,b)=>b.clientWidth-a.clientWidth)[0];return [c.toDataURL(),document.querySelector('.snow')?.style.backgroundPosition||'']}"
    crew,snow=map(set,zip(*[(g.wait_for_timeout(300),g.evaluate(look))[1] for _ in range(8)])); ok(len(crew)>1 and (len(snow)>4 or not g.evaluate("document.documentElement.classList.contains('winter')")),f'still moves while another window has the focus ({len(crew)} poses, {len(snow)} snow steps)')
    id=g.evaluate("import('/lib.js').then(l=>l.api('state'))")['bots'][0]['id']; api('routine',{'chat':id,'do':'save','set':{'name':'Build check','do':'Say hello','when':'weekdays 08:00'}}); rid=[x['id'] for x in g.evaluate("import('/lib.js').then(l=>l.api('state'))")['routines']][0]; api('routine',{'id':rid,'do':'test'}); g.wait_for_selector('.who:has-text("Routine:")',timeout=9000); t=g.locator('.who:has-text("Routine:")').last.inner_text(); g.wait_for_function("()=>!document.querySelector('.busy')"); g.locator('.msg').last.screenshot(path=O+'/routine.png'); ok(t=='Routine: Build check','a routine says its name: '+t)
    api('routine',{'id':rid,'do':'delete'}); g.reload(); g.wait_for_selector('.who:has-text("Routine:")'); ok(g.locator('.who:has-text("Routine:")').last.inner_text()=='Routine: Build check','and keeps it once the routine is gone')
    c=g.context.new_cdp_session(g); c.send('Performance.enable'); busy=lambda:{m['name']:m['value'] for m in c.send('Performance.getMetrics')['metrics']}['TaskDuration']; n=busy(); g.wait_for_timeout(5000); print('busy without focus: %.1f%% of a core'%((busy()-n)/5*100))
    # a question while it works: answered right away, and the job goes on and still ends with its result
    idle="()=>!document.querySelector('.busy')"; g.wait_for_function(idle); n=g.locator('text=Want me to bin').count(); g.fill('.comp textarea','my downloads folder is a mess again, sort it out'); g.press('.comp textarea','Enter'); g.wait_for_selector('.sweep:has-text("Looking")'); g.fill('.comp textarea','whats the video again'); g.press('.comp textarea','Enter')
    try: g.wait_for_selector("text=It's the one about keyboards.",timeout=1500); ok(g.locator('.busy').count()==1,'a question is answered while the job goes on')
    except Exception: ok(False,'a question is answered while the job goes on')
    g.wait_for_timeout(400); g.screenshot(path=O+'/aside.png'); g.wait_for_function(idle,timeout=20000); ok(g.locator('text=Want me to bin').count()==n+1 and g.locator("text=It's the one about keyboards.").count()==1,'the job ends with its result, and the answer comes once')
    # an AI that sends a blank line and then thinks: still the three dots, no empty message with the bot cut off next to it
    g.set_viewport_size({'width':1100,'height':700}); g.fill('.comp textarea','think it over'); g.press('.comp textarea','Enter'); g.wait_for_timeout(1700)
    g.fill('.comp textarea','one\n\nthree'); g.wait_for_timeout(300); g.screenshot(path=O+'/blank.png')
    ok(g.locator('.busy .dots').count()==1 and not g.evaluate("[...document.querySelectorAll('.msg')].some(e=>!e.offsetHeight)"),'a blank line is no message yet'); g.wait_for_selector('text=Keep the small one'); g.wait_for_function(idle); g.wait_for_timeout(300)
    # every key in a message of more than one line used to slide the end of the chat behind the message box
    g.focus('.comp textarea'); g.keyboard.type(' four'); g.wait_for_timeout(300); short=g.evaluate("(s=>s.scrollHeight-s.scrollTop-s.clientHeight)(document.querySelector('.scroll'))"); ok(short<2,f'typing more than one line keeps the end of the chat in sight ({short:.0f} short)'); g.fill('.comp textarea','')
    b.close()
finally: app.terminate(); llm.terminate()
print('FAILED:',bad)
