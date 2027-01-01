# A phone, the size of an iPhone 11 Pro and touch only: the way in over real https with a pretend Tailscale, every screen, and what a phone does differently.
# Not in here, only a real iPhone has them: the home screen, Apple's notifications, its keyboard and Safari itself (BROWSER=webkit comes closest).
import json,os,re,shutil,socket,ssl,subprocess,sys,threading,time
HERE=os.path.dirname(os.path.abspath(__file__))
from playwright.sync_api import sync_playwright
from common import hire,SLICED
O='/tmp/hench-pics/phone'; D='/tmp/hench-phone'
for x in (O,D): shutil.rmtree(x,ignore_errors=True); os.makedirs(x)
HOST='mini.localhost'; bad=[]
def ok(c,w): print(('PASS ' if c else 'FAIL ')+w); c or bad.append(w)
subprocess.run(['openssl','req','-x509','-newkey','rsa:2048','-nodes','-days','2','-subj','/CN='+HOST,'-addext','subjectAltName=DNS:'+HOST,'-keyout',D+'/key','-out',D+'/cert'],check=True,capture_output=True)
def tailscale(allowed):
    open(D+'/tailscale','w').write(f'''#!/bin/sh
[ "$1" = status ] && {{ echo '{{"BackendState":"Running","Self":{{"DNSName":"{HOST}."}},"CertDomains":["{HOST}"]}}'; exit; }}
{'[ "$1" = serve ] && echo "$@" > '+D+'/said; exit 0' if allowed else 'echo "To enable, visit:"; echo "  https://login.tailscale.com/f/serve?node=x"; exec sleep 30'}
'''); os.chmod(D+'/tailscale',0o755)
# what "tailscale serve" does: https on the outside, the phone door on the inside
class Road:
    def __init__(s): s.up=True; s.live=[]; threading.Thread(target=s.run,daemon=True).start()
    def run(s):
        c=ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER); c.load_cert_chain(D+'/cert',D+'/key'); l=socket.socket(); l.setsockopt(socket.SOL_SOCKET,socket.SO_REUSEADDR,1); l.bind(('127.0.0.1',4648)); l.listen(50)
        while True:
            a,_=l.accept(); threading.Thread(target=s.one,args=(c,a),daemon=True).start()
    def one(s,c,a):
        try:
            if not s.up: return a.close()
            a=c.wrap_socket(a,server_side=True); b=socket.create_connection(('127.0.0.1',int(re.search(r'127\.0\.0\.1:(\d+)',open(D+'/said').read())[1]))); s.live+=[a,b]
            def go(x,y):
                try:
                    while (d:=x.recv(65536)): y.sendall(d)
                except Exception: pass
                for z in (x,y):
                    try: z.shutdown(socket.SHUT_RDWR)
                    except Exception: pass
            threading.Thread(target=go,args=(b,a),daemon=True).start(); go(a,b)
        except Exception as e: print("road:",repr(e)[:160]); a.close()
    def cut(s):
        s.up=False
        for x in s.live:
            try: x.shutdown(socket.SHUT_RDWR)
            except Exception: pass
        s.live=[]
road=Road()
llm=subprocess.Popen([sys.executable,HERE+'/llm.py']); app=subprocess.Popen([os.environ.get('HENCH','/tmp/hench')]+['--serve','--hidden']*(sys.platform=='darwin'),env={**os.environ,'HENCH_DATA':D+'/data',**({} if sys.platform=='darwin' else {'HOME':D}), # without its own home a Mac has no keychain, and asks for one
    'HENCH_VOICE':HERE+'/voice_fake.py','HENCH_TAILSCALE':D+'/tailscale','HENCH_OPENED':D+'/opened'},stdout=subprocess.PIPE,text=True); url=re.search(r'http\S+',app.stdout.readline())[0]
threading.Thread(target=lambda:[0 for _ in app.stdout],daemon=True).start()
# Everything you can press has to be on the screen, or in something that scrolls to it, and big enough for a thumb.
FITS="""()=>{const top=document.querySelector('dialog[open]:last-of-type')||document.body,out=[]
 for(const e of top.querySelectorAll('button,input,textarea,select,a,h2,.x,p,.bub,.card')){if(top===document.body&&e.closest('dialog'))continue;const r=e.getBoundingClientRect(),s=getComputedStyle(e);if(!r.width||!r.height||r.width<2||s.visibility==='hidden')continue
  let side=false;for(let p=e.parentElement;p;p=p.parentElement){const o=getComputedStyle(p).overflowX;if((o==='auto'||o==='scroll')&&p.scrollWidth>p.clientWidth+1){side=!!p.closest('.bots,.set nav,.pre,.tbl');if(!side)out.push('scrolls sideways: '+(p.className||p.tagName));break}}
  if(!side&&(r.left<-1||r.right>innerWidth+1))out.push(`off the side: ${e.tagName}.${e.className} "${(e.textContent||e.placeholder||'').slice(0,24)}" ${Math.round(r.left)}..${Math.round(r.right)}`)
  if(/BUTTON|SELECT/.test(e.tagName)&&(r.height<34||r.width<28)&&!e.matches('.act,.switch,.other,.away-now,.sent')&&!e.closest('.dots,.maker .turns'))out.push(`too small: "${(e.ariaLabel||e.textContent).slice(0,24)}" ${Math.round(r.width)}x${Math.round(r.height)}`)
  if(/INPUT|TEXTAREA/.test(e.tagName)&&e.type!=='checkbox'&&parseFloat(s.fontSize)<16)out.push('an iPhone zooms in on '+(e.ariaLabel||e.placeholder||e.className))}
 return [...new Set(out)]}"""
PUSH="""Object.defineProperty(navigator,'standalone',{get:()=>window.__app??APP});if(window.PushManager){let sub=null;const make=o=>({endpoint:'https://push.invalid/x',options:{applicationServerKey:o.applicationServerKey.buffer},toJSON(){return {endpoint:this.endpoint,keys:{p256dh:'BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4',auth:'BTBZMqHH6r4Tts7J_aSIgg'}}},unsubscribe:async()=>{sub=null}})
 PushManager.prototype.subscribe=async o=>sub=make(o);PushManager.prototype.getSubscription=async()=>sub;let p='default';Object.defineProperty(Notification,'permission',{get:()=>p});Notification.requestPermission=async()=>p='granted'}"""
try:
  with sync_playwright() as p:
    err=lambda e:(print('PAGE ERROR',e),bad.append(str(e)))
    pc=p.chromium.launch().new_context(viewport={'width':1360,'height':860}).new_page(); pc.on('pageerror',err); pc.goto(url); pc.wait_for_selector('.start input')
    api=lambda path,v: pc.evaluate("([p,v])=>import('/lib.js').then(l=>l.api(p,v))",[path,v])
    api('here',{'set':{'name':'Mac mini','kind':'mini'}}); api('provider',{'do':'save','provider':{'name':'Local','kind':'openai','url':'http://127.0.0.1:9922/v1','model':'m'}}); api('config',{'set':{'user':'Sam'}}); hire(pc)
    # the computer's side of it
    tailscale(False); pc.click('.who-am-i'); pc.click('.ln:has-text("Add a phone") .btn'); pc.wait_for_selector('text=Open the page',timeout=9000); pc.wait_for_timeout(300); pc.screenshot(path=O+'/00-allow.png'); ok('private to your own devices' in pc.inner_text('dialog >> nth=-1'),'Tailscale wants a yes first, and Hench says where')
    tailscale(True); pc.click('text=Try again'); pc.wait_for_selector('.qr'); pc.wait_for_timeout(300); pc.screenshot(path=O+'/01-qr.png')
    try:
        import cv2
        link=cv2.QRCodeDetector().detectAndDecode(cv2.imread(O+'/01-qr.png'))[0]; ok(link.startswith(f'https://{HOST}:4648/phone?c='),'a camera can read it: '+link)
    except ImportError: link='https://'+HOST+':4648/phone?c='+pc.inner_text('dialog .mono').replace('-','')
    # the phone
    kind=getattr(p,os.environ.get('BROWSER','chromium')); b=kind.launch(args=['--ignore-certificate-errors','--no-proxy-server','--use-fake-device-for-media-stream','--use-fake-ui-for-media-stream'] if kind.name=='chromium' else [])
    UA='Mozilla/5.0 (iPhone; CPU iPhone OS 18_6 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.6 Mobile/15E148 Safari/604.1'
    look=dict(viewport={'width':375,'height':812},device_scale_factor=2,is_mobile=True,has_touch=True,user_agent=UA,ignore_https_errors=True,color_scheme='dark')
    n=[1]
    def S(g,name,check=True):
        g.wait_for_timeout(450); n[0]+=1; g.screenshot(path=f'{O}/{n[0]:02}-{name}.png')
        if check: # half a bot at the edge says there's more to swipe to
            f=g.evaluate(FITS)+[c for c in g.evaluate(SLICED) if not c.split(':')[0].endswith('in BODY')]; ok(not f,name+' fits'+(': '+' | '.join(f[:6]) if f else ''))
    saf=b.new_context(**look); saf.add_init_script(PUSH.replace('APP','false')); s=saf.new_page(); s.on('pageerror',err); s.goto(link); s.wait_for_selector('.steps3'); s.wait_for_timeout(600); S(s,'safari'); ok('/phone.webmanifest?c='+link[-8:] in s.content(),'the icon takes the code along'); s.close()
    ctx=b.new_context(**look); ctx.add_init_script(PUSH.replace('APP','true')); g=ctx.new_page(); g.on('pageerror',err)
    if kind.name=='chromium': ctx.new_cdp_session(g).send('Emulation.setSafeAreaInsetsOverride',{'insets':{'top':44,'bottom':34}}) # the notch and the bar at the bottom
    g.goto(f'https://{HOST}:4648/phone'); g.wait_for_selector('.name'); g.wait_for_timeout(500); S(g,'code'); g.fill('.name','WRNG-CDEE'); g.tap('text=Let me in'); g.wait_for_selector('text=wrong, used or too old'); ok(True,'a wrong code stays out')
    g.goto(link); g.wait_for_selector('.tile',timeout=9000); pc.wait_for_timeout(500); ok('iPhone is in' in pc.inner_text('body'),'the computer says it came in'); ok(g.url.rstrip('/')==f'https://{HOST}:4648','it goes straight to the app')
    can=g.evaluate("'PushManager' in window&&'Notification' in window&&'serviceWorker' in navigator"); print('can get notifications:',can) # a test browser from WebKit may not have them
    if can: g.wait_for_selector('.nudge'); S(g,'ping'); g.tap('.nudge >> text=Turn on'); g.wait_for_timeout(600); ok(g.locator('.nudge').count()==0,'notifications on')
    pc.click('.who-am-i') if not pc.locator('.set').count() else 0; pc.wait_for_timeout(300); pc.screenshot(path=O+'/05-devices.png'); ok(('Gets notifications' if can else 'iPhone') in pc.inner_text('.set'),'the computer lists it: '+repr(pc.locator('.ln:has-text("iPhone")').first.inner_text())); pc.keyboard.press('Escape')
    g.wait_for_timeout(3500); S(g,'hello')
    ok(g.evaluate("document.activeElement.tagName")!='TEXTAREA','the keyboard stays down until you want it')
    def say(t): g.fill('.comp textarea',t); g.tap('.send')
    idle=lambda:(g.wait_for_function("()=>!document.querySelector('.busy, .line button[title^=Stop]')",timeout=25000),g.wait_for_timeout(300))
    say('compare two cheap keyboards'); g.wait_for_timeout(700); S(g,'working'); idle(); S(g,'answer'); ok('wins at $39' in g.inner_text('.log'),'it answers')
    g.tap('.msg:not(.me) .bub >> nth=-1'); g.wait_for_timeout(200); ok(g.locator('.msg.tap .tools').count()==1 and g.evaluate("getComputedStyle(document.querySelector('.msg.tap .tools')).opacity")=='1','a tap on a message shows its buttons'); S(g,'tools'); g.tap('.msg.tap .tools [aria-label=More]'); g.wait_for_timeout(200); S(g,'message-menu'); g.touchscreen.tap(200,300); g.wait_for_timeout(200); ok(g.locator('.menu').count()==0,'and a tap next to a menu closes it')
    g.press('.comp textarea','Enter'); g.fill('.comp textarea','one\ntwo'); g.press('.comp textarea','Enter'); ok(g.input_value('.comp textarea')=='one\ntwo\n','Enter makes a new line, the button sends'); g.fill('.comp textarea','')
    say('tidy up the junk folder'); g.wait_for_selector('.card.open',timeout=15000); S(g,'card'); g.tap('.card.open >> text=No'); idle()
    # switching, and holding a finger on a bot
    g.tap('.tile >> nth=2'); g.wait_for_timeout(400); S(g,'other-bot'); ok(g.evaluate("document.querySelector('.tile.on').dataset.id===document.querySelectorAll('.tile')[2].dataset.id"),'one tap switches')
    q=g.locator('.tile >> nth=1').bounding_box(); x,y=q['x']+30,q['y']+50
    g.evaluate("""async([x,y])=>{const e=document.elementFromPoint(x,y),t={clientX:x,clientY:y},f=(k,l)=>e.dispatchEvent(Object.assign(new Event(k,{bubbles:true,cancelable:true}),{touches:l}));f('touchstart',[t]);await new Promise(o=>setTimeout(o,560));window.__end=f('touchend',[])}""",[x,y])
    ok(g.locator('.menu').count()==1 and g.evaluate('__end')==False,'holding a finger on a bot opens its menu, and letting go is not a tap'); S(g,'bot-menu'); g.touchscreen.tap(12,400); g.wait_for_timeout(200)
    g.evaluate("document.querySelector('.bots').scrollLeft=9999"); S(g,'end-of-the-hill'); g.evaluate("document.querySelector('.bots').scrollLeft=0")
    g.tap('.tile >> nth=0'); g.wait_for_timeout(300)
    # every page
    for t in ['Routines','Bot settings','Knows','Files','Usage']: g.tap(f'main .tabs button:text-is("{t}")'); S(g,t.lower().replace(' ','-'))
    g.tap('.pill .tabs button:text-is("Routines")'); g.tap('.gr header .act >> nth=0'); S(g,'new-routine'); g.evaluate("document.querySelectorAll('dialog').forEach(d=>d.close())"); g.tap('.pill .tabs button:text-is("Chat")')
    g.tap('.foot [aria-label^=Settings]')
    for t in ['General','Devices','AI models','Bot','Permissions','Vault','Report a bug','Dictation']:
        g.tap(f'.set nav button:text-is("{t}")'); S(g,'set-'+t.lower().replace(' ','-'))
        if t=='General':
            ok(not re.search('Quit|Ctrl|Open at login|Check now',g.inner_text('.set')),"nothing about a computer you're not at")
            if can: g.locator('text=Send one').scroll_into_view_if_needed(); S(g,'set-general-2'); g.tap('text=Send one'); g.wait_for_selector('.note:has-text("push.invalid")',timeout=20000); ok(True,'a notification that fails says why: '+g.inner_text('.note'))
        if t=='Devices': ok('This one' in g.inner_text('.set') and 'Mac mini' in g.inner_text('.set') and g.locator('text=Add a phone').count()==0,'its own devices page')
    g.tap('.closer'); g.wait_for_timeout(200)
    g.tap('.foot [aria-label^=Connect]'); S(g,'apps'); g.evaluate("document.querySelectorAll('dialog').forEach(d=>d.close())")
    g.tap('.foot [aria-label^=Search]'); S(g,'search'); g.evaluate("document.querySelectorAll('dialog').forEach(d=>d.close())")
    for name,js in [('new-bot',"import('/forms.js').then(m=>{m.newBot()})"),('group',"import('/forms.js').then(m=>{m.newGroup()})"),('ask',"import('/lib.js').then(m=>{m.confirmBox('Delete Guv?','Its chat, memory, routines and own files go away for good.','Delete')})"),('news',"import('/news.js').then(m=>{m.tellNews()})"),('vault-add',"import('/forms.js').then(m=>{m.bringMemory(null,()=>{})})")]:
        g.evaluate(js); S(g,name); g.evaluate("document.querySelectorAll('dialog').forEach(d=>d.close())")
    # The keyboard, the way an iPhone does it from the home screen: everything that says how tall the window is shrinks, and the page gets shoved up.
    KB="""([h,off])=>{const v=visualViewport,set=(o,k,x)=>x===null?delete o[k]:Object.defineProperty(o,k,{get:()=>x,configurable:true});set(window,'innerHeight',h);set(v,'height',h);set(v,'offsetTop',off);set(v,'pageTop',off);v.dispatchEvent(new Event('resize'));v.dispatchEvent(new Event('scroll'))}"""
    IS="[document.querySelector('.comp').getBoundingClientRect().bottom,document.querySelector('.rail').getBoundingClientRect().height,document.body.getBoundingClientRect().top]"
    for off in (0,336):
        g.tap('.comp textarea'); g.evaluate(KB,[476,off]); g.wait_for_timeout(300); r=g.evaluate(IS); ok(abs(r[0]-off-476)<=1 and r[1]==0 and r[2]==off,f'keyboard up, page shoved by {off}: the message box sits right on it {r}'); g.screenshot(path=O+f'/90-keyboard-{off}.png',clip={'x':0,'y':off,'width':375,'height':476})
        g.evaluate("window.moved=0;window.__s=window.scrollTo;window.scrollTo=(...a)=>{moved++;__s(...a)}")
        g.fill('.comp textarea','hey'); g.tap('.send'); g.wait_for_timeout(250); r=g.evaluate(IS); ok(g.evaluate("document.activeElement.tagName!=='TEXTAREA'&&!document.documentElement.classList.contains('kb')") and r==[812,r[1],0] and r[1]>100,f'sending puts the keyboard away, and the message box goes back to the bottom {r}')
        g.evaluate("moved=0"); g.evaluate(KB,[700,24]); g.wait_for_timeout(700); r=g.evaluate(IS); ok(r[0]==812 and r[2]==0 and g.evaluate('moved')>0,f'also when the phone still says it is short and shoved up {r}'); g.evaluate("window.scrollTo=__s"); g.evaluate(KB,[None,None]); idle(); ok('hey' in g.inner_text('.log .msg.me >> nth=-1'),'and it was sent')
    # The whole screen from the home screen: only real page content that tall gets it (WebKit bug 301108), so nothing it stands in may be fixed. No test browser runs from a home screen, so its rules are switched on by hand.
    r=g.evaluate("""()=>{const m=[...document.styleSheets].flatMap(s=>[...s.cssRules]).filter(r=>r.conditionText?.includes('display-mode: standalone')),e=document.createElement('style');e.textContent=m.flatMap(r=>[...r.cssRules].map(x=>x.cssText)).join('');document.head.append(e);const o=[m.length,getComputedStyle(document.documentElement).height,document.body.offsetHeight,getComputedStyle(document.body).position,document.documentElement.scrollHeight];e.remove();return o}"""); ok(r==[1,'812px',812,'absolute',812],'the page itself is as tall as the screen %s'%r)
    # talking: the phone records, the computer writes
    if kind.name=='chromium': # only this one has a pretend microphone
        g.wait_for_timeout(400); g.fill('.comp textarea','hey'); g.tap('.comp [aria-label=Talk]'); g.wait_for_selector('.note:has-text("Pick a model first")'); g.wait_for_selector('.set h2:has-text("Dictation")'); ok(g.input_value('.comp textarea')=='hey','without a model it says so, opens the page for it and keeps what you typed'); S(g,'talk-no-model')
        g.tap('.ln:has-text("Base") .btn'); g.wait_for_selector('.ln:has-text("Base") .pct'); g.wait_for_selector('.ln:has-text("Base") >> text=In use',timeout=9000); ok('Tap the microphone' in g.inner_text('.set'),'the model comes, and it says what to do next'); g.tap('.closer')
        g.tap('.comp [aria-label=Talk]'); g.wait_for_timeout(1900); S(g,'talking'); ok(g.locator('.comp textarea').count()==0 and g.evaluate("Math.max(...[...document.querySelectorAll('.bars i')].map(i=>i.offsetHeight))")>5,'the bars move with your voice')
        g.tap('[aria-label="Done talking"]'); g.wait_for_selector('text=Writing it down'); S(g,'writing-it-down'); g.wait_for_selector('.comp textarea'); ok(g.input_value('.comp textarea')=='hey Tell Snoop to check the mail.','it goes behind what was typed: '+g.input_value('.comp textarea')); S(g,'said')
        told=open(D+'/data/voice/told').read(); w=json.loads([l for l in told.splitlines() if '"wav"' in l][-1]); ok(w[1:4]==[16000,1,2] and 1<w[4]<4,f'the recording arrives the way the engine wants it {w}'); ok(not [f for f in os.listdir('/tmp') if f.startswith('hench-said-')],'and is gone after')
        g.fill('.comp textarea',''); g.tap('.comp [aria-label=Talk]'); g.wait_for_timeout(500); g.tap('.comp [aria-label=Cancel]'); g.wait_for_timeout(900); ok(g.input_value('.comp textarea')=='' and open(D+'/data/voice/told').read().count('"wav"')==1,'cancel sends nothing')
        ok('hotkeys can only' in g.evaluate("import('/lib.js').then(l=>l.api('voice',{do:'on',on:true})).catch(e=>e.message)"),"a phone can't switch on the computer's hotkeys")
    # light mode
    api('config',{'set':{'theme':'light'}}); g.wait_for_timeout(500); S(g,'light'); g.tap('.foot [aria-label^=Settings]'); S(g,'light-settings'); g.tap('.closer'); api('config',{'set':{'theme':'dark'}})
    # Tailscale goes off and comes back
    g.evaluate("navigator.serviceWorker.ready.then(()=>1)"); g.wait_for_timeout(800); road.cut(); g.wait_for_timeout(1500); ok(g.locator('.lost').count()==0,'a short gap says nothing'); g.wait_for_selector('.lost',timeout=15000); g.wait_for_timeout(700); S(g,'lost'); ok('Is Tailscale on here' in g.inner_text('.lost'),'then it says what to look at: '+g.inner_text('.lost'))
    if kind.name=='chromium': # elsewhere its worker doesn't trust a certificate from a test
        try: g.reload(timeout=9000)
        except Exception as e: print('reload:',str(e)[:80])
        g.wait_for_timeout(500); ok("Can't reach your crew" in g.inner_text('body'),'opened without a connection, it says so too'); S(g,'offline',False)
    road.up=True; g.wait_for_selector('.tile',timeout=20000); ok(True,'and comes back by itself')
    g.evaluate("navigator.serviceWorker?.ready.then(()=>1)") if can else 0; g.goto(link); g.wait_for_selector('.tile',timeout=9000); ok(g.url.rstrip('/').endswith(':4648'),'the icon still carries its old code and just opens the app')
    # removed on the computer
    pc.click('.who-am-i'); pc.click('[aria-label="Remove iPhone"]'); pc.click('dialog >> text="Remove"'); g.wait_for_selector('.door',timeout=12000); ok(True,'removed: it stands outside again'); g.wait_for_timeout(500); S(g,'outside'); pc.screenshot(path=O+'/99-after.png')
    b.close()
except Exception:
    try: print('THE PHONE SHOWS',g.url,repr(g.inner_text('body')[:600]))
    except Exception: pass
    raise
finally: app.terminate(); llm.terminate()
print('FAILED:',bad)
