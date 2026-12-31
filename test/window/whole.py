# No bot is ever cut off: every frame of every bot stays on its grid, and nothing on any screen slices one, at every scaling.
import subprocess,os,shutil,re,sys,threading
HERE=os.path.dirname(os.path.abspath(__file__))
from playwright.sync_api import sync_playwright
from common import hire,SLICED
D='/tmp/hench-whole'; H=D+'-home'; shutil.rmtree(D,ignore_errors=True); shutil.rmtree(H,ignore_errors=True); os.makedirs(H); O='/tmp/hench-pics/whole'; shutil.rmtree(O,ignore_errors=True); os.makedirs(O)
llm=subprocess.Popen([sys.executable,HERE+'/llm.py']); app=subprocess.Popen([os.environ.get('HENCH','/tmp/hench')],env={**os.environ,'HENCH_DATA':D,'HOME':H},stdout=subprocess.PIPE,text=True); url=re.search(r'http\S+',app.stdout.readline()).group(); threading.Thread(target=lambda:list(app.stdout),daemon=True).start()
bad=[]
def ok(c,w): print(('PASS ' if c else 'FAIL ')+w); c or bad.append(w)
try:
  with sync_playwright() as p:
    b=p.chromium.launch(); keep=None
    for r in (1,1.25,1.5,1.75,2,2.5,3):
        g=b.new_context(viewport={'width':1536,'height':824},device_scale_factor=r,storage_state=keep).new_page(); g.set_default_timeout(8000); g.on('pageerror',lambda e:(print('PAGE ERROR',e),bad.append(str(e)))); g.goto(url if not keep else '/'.join(url.split('/')[:3])+'/')
        api=lambda path,v: g.evaluate("([p,v])=>import('/lib.js').then(l=>l.api(p,v))",[path,v]); cut=set(); seen=0
        def look(where):
            global seen
            g.wait_for_timeout(250); seen=seen+g.locator('.av canvas').count(); cut.update(where+': '+x for x in g.evaluate(SLICED))
        if not keep:
            g.wait_for_selector('.start input'); g.wait_for_timeout(2500); look('first run')
            n=g.evaluate("""async()=>{const {frame,ACTS,BITS,COUNT}=await import('/avatar.js'),bad=[];let n=0
             const moves=[...Object.entries(ACTS).map(([k,f])=>[k,140,f]),...Object.entries(BITS).map(([k,[n,f]])=>[k,n,f]),['walking',2,i=>[{step:[1,0],up:1,lean:.8},{step:[0,1],lean:.8}][i]]]
             for(let shape=0;shape<COUNT.shape;shape++)for(let face=0;face<COUNT.face;face++)for(let top=0;top<COUNT.top;top++)for(const [k,m,f] of moves)for(let i=0;i<m;i++){n++;if(frame({shape,face,top},f(i,{shape,face,top})).cut)bad.push(`${k} ${shape}/${top} ${i}`)}
             return [n,bad.length,bad.slice(0,5)]}"""); ok(n[0]>4e5 and not n[1],f'every bot, face, hat and move is drawn whole {n}')
            api('here',{'set':{'name':'Mac mini','kind':'mini'}}); api('provider',{'do':'save','provider':{'name':'Local','kind':'openai','url':'http://127.0.0.1:9922/v1','model':'m'}}); api('config',{'set':{'user':'Sam'}}); hire(g); keep=g.context.storage_state(); keep['origins'].append({'origin':'/'.join(url.split('/')[:3]),'localStorage':[{'name':'newsRead','value':'99'}]})
        g.wait_for_selector('.tile'); g.mouse.move(700,400)
        for i in range(8): g.click(f'.tile >> nth={i}'); look('hello')
        g.click('.tile >> nth=0'); g.wait_for_timeout(500); g.fill('.comp textarea','my downloads folder is a mess, sort it out'); g.press('.comp textarea','Enter'); g.wait_for_selector('.sweep'); look('busy'); g.locator('.busy').evaluate("e=>e.scrollIntoView()"); q=g.locator('.busy').bounding_box(); g.screenshot(path=f'{O}/busy-{r}.png',clip={'x':q['x']-84,'y':q['y']-34,'width':330,'height':84})
        # the same place with every bot and every state it can be in
        for act in ('thinking','talking','typing','lens','pencil','waiting','cheer','sad','asleep'):
            g.evaluate("""async act=>{const {avatar,COUNT,COLORS}=await import('/avatar.js');window.all=[];for(let shape=0;shape<COUNT.shape;shape++)all.push(avatar({shape,face:0,top:shape%COUNT.top,color:COLORS[shape]},act));document.querySelector('.busy').append(...all)}""",act); g.wait_for_timeout(60)
            cut.update(f'busy, {act}: '+x for x in g.evaluate(SLICED)); g.evaluate("all.forEach(a=>a.remove())")
        g.wait_for_function("()=>!document.querySelector('.busy')",timeout=20000); look('chat')
        g.fill('.comp textarea','@'); look('mention'); g.fill('.comp textarea','')
        for t in ('Bot settings','Routines','Usage','Chat'): g.click(f'.pill .tabs >> text={t}'); look(t)
        for f in ("import('/forms.js').then(m=>{m.newBot()})","import('/forms.js').then(m=>{m.newGroup()})","import('/apps.js').then(m=>{m.apps()})","import('/news.js').then(m=>{m.tellNews()})","import('/forms.js').then(m=>{m.settings('general')})"): g.evaluate(f); g.wait_for_selector('dialog[open]'); look(f); g.evaluate("document.querySelectorAll('dialog[open]').forEach(d=>d.close())")
        g.set_viewport_size({'width':760,'height':640}); look('small window')
        ok(not cut and seen>200,f'at {int(r*100)}% nothing cuts a bot off, {seen} looked at {sorted(cut)}'); g.close()
    b.close()
finally: app.terminate(); llm.terminate()
print('FAILED:',bad)
