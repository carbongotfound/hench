# Files open inside the window: video, sound, PDF, text and markdown. What Hench can't show still opens in its own program.
import subprocess,os,shutil,re,sys,threading
HERE=os.path.dirname(os.path.abspath(__file__))
from playwright.sync_api import sync_playwright
from common import hire
D='/tmp/hench-files'; shutil.rmtree(D,ignore_errors=True); H=D+'-home'; shutil.rmtree(H,ignore_errors=True); os.makedirs(H); O='/tmp/hench-pics/files'; shutil.rmtree(O,ignore_errors=True); os.makedirs(O)
F=D+'-in/'; shutil.rmtree(F,ignore_errors=True); os.makedirs(F)
subprocess.run(['ffmpeg','-v','error','-y','-f','lavfi','-i','testsrc2=s=960x540:d=6:r=24','-f','lavfi','-i','sine=d=6','-c:v','libvpx','-b:v','600k','-c:a','libvorbis',F+'clip.webm'],check=True)
subprocess.run(['ffmpeg','-v','error','-y','-f','lavfi','-i','sine=d=3',F+'beep.wav'],check=True)
open(F+'notes.md','w').write('# Trip\n\nBring **water** and:\n\n1. hats\n2. sun cream\n\n<img src=x onerror="document.title=1">\n'); open(F+'empty.txt','w').close(); open(F+'big.log','w').write(''.join(f'line {i} of a long log\n' for i in range(60000)))
open(F+'odd.mp4','wb').write(b'not a video'); open(F+'doc.pdf','wb').write(b'%PDF-1.4\n%%EOF'); open(F+'sheet.xlsx','wb').write(b'PK')
llm=subprocess.Popen([sys.executable,HERE+'/llm.py']); app=subprocess.Popen([os.environ.get('HENCH','/tmp/hench')],env={**os.environ,'HENCH_DATA':D,'HOME':H},stdout=subprocess.PIPE,text=True); url=re.search(r'http\S+',app.stdout.readline()).group(); threading.Thread(target=lambda:list(app.stdout),daemon=True).start()
bad=[]; opened=[]
def ok(c,w): print(('PASS ' if c else 'FAIL ')+w); c or bad.append(w)
try:
  with sync_playwright() as p:
    b=p.chromium.launch(); g=b.new_context(viewport={'width':1280,'height':820}).new_page(); g.on('pageerror',lambda e:(print('PAGE ERROR',e),bad.append(str(e)))); g.goto(url); g.wait_for_selector('.start input')
    g.route('**/api/open',lambda r:(opened.append(r.request.post_data_json),r.fulfill(json=None)))
    api=lambda path,v: g.evaluate("([p,v])=>import('/lib.js').then(l=>l.api(p,v))",[path,v])
    api('provider',{'do':'save','provider':{'name':'Local','kind':'openai','url':'http://127.0.0.1:9922/v1','model':'m'}}); api('config',{'set':{'user':'Sam'}}); hire(g,range(2)); g.reload(); g.wait_for_selector('.tile'); g.click('.tile >> nth=0')
    with g.expect_file_chooser() as fc: g.click('.comp button[title="Add files"]')
    fc.value.set_files([F+x for x in ('clip.webm','beep.wav','notes.md','empty.txt','big.log','odd.mp4','doc.pdf','sheet.xlsx')]); g.wait_for_timeout(1200); g.fill('.comp textarea','hello'); g.press('.comp textarea','Enter'); g.wait_for_selector('.vid'); g.wait_for_timeout(1500)
    g.locator('.vid').first.scroll_into_view_if_needed(); g.screenshot(path=O+'/chat.png'); shut=lambda:(g.click('dialog button[title=Close]'),g.wait_for_selector('dialog',state='detached'))
    ok(g.evaluate("(()=>{const a=document.querySelector('.vid').getBoundingClientRect(),b=document.querySelector('.vid video').getBoundingClientRect();return Math.abs(a.width-b.width)<4})()"),'its preview fills the box')
    g.locator('.vid').first.click(); g.wait_for_timeout(1500); v=g.evaluate("()=>{const v=document.querySelector('.view video');return [v.currentTime,v.paused,v.videoWidth,v.duration]}"); g.screenshot(path=O+'/video.png'); ok(v[0]>.4 and not v[1] and v[2]==960,f'a video plays in the window {v}')
    g.evaluate("document.querySelector('.view video').currentTime=5"); g.wait_for_timeout(500); ok(g.evaluate("document.querySelector('.view video').currentTime")>=5,'and can be skipped through'); g.evaluate("window.v=document.querySelector('.view video')"); shut(); g.wait_for_timeout(300); ok(g.evaluate('v.paused'),'closing it stops it')
    one=lambda n:(g.click(f'.file[title="{n}"]'),g.wait_for_timeout(500))
    one('beep.wav'); ok(g.evaluate("document.querySelector('.view audio').duration")>2.5,'sound plays'); shut()
    one('notes.md'); g.screenshot(path=O+'/notes.png'); ok(g.locator('.view .bub ol li').count()==2 and g.locator('.view .bub h1, .view .bub h2, .view .bub h3, .view .bub b').count()>0 and g.title()!='1' and not g.locator('.view .bub img').count(),'markdown reads like a page, and nothing in it runs'); shut()
    one('empty.txt'); ok('empty' in g.inner_text('.view .read'),'an empty file says so'); shut()
    one('big.log'); t=g.inner_text('.view .read'); ok('only the start' in t and 'line 100 ' in t and len(t)<600000,'a long file shows its start'); shut()
    g.locator('.vid').nth(1).click(); g.wait_for_selector('.view .cant'); g.screenshot(path=O+'/cant.png'); g.click('.view .cant .btn'); g.wait_for_timeout(200); ok(len(opened)==1,"a video that can't play offers its own app"); shut()
    r=g.request.get(url.split('/open')[0]+g.evaluate("()=>{return new URL(document.querySelector('.vid video').src).pathname+new URL(document.querySelector('.vid video').src).search}").replace('n=0','n=6')); ok(r.headers['content-type']=='application/pdf' and 'content-security-policy' not in r.headers and r.headers['x-content-type-options']=='nosniff','a PDF is only ever served as a PDF'); one('doc.pdf'); ok(g.locator('.view iframe').count()==1,'and opens in the window'); shut()
    one('sheet.xlsx'); ok(len(opened)==2 and not g.locator('dialog').count(),'a spreadsheet still opens in its own program')
    g.click('.file[title="notes.md"]',button='right'); g.click('.menu >> text=Open in its own app'); g.wait_for_timeout(200); ok(len(opened)==3,'the old way is one right click away')
    g.click('.pill >> text=Bot settings'); g.click('.subs >> text=Files'); g.wait_for_timeout(500); g.click('.chips >> text=Media'); g.wait_for_timeout(200); g.screenshot(path=O+'/library.png'); ok('clip.webm' in g.inner_text('.lib') and 'notes' not in g.inner_text('.lib'),'videos are under Media'); g.click('.lib >> text=clip.webm'); g.wait_for_timeout(500); ok(g.locator('.view video').count()==1,'and open from there'); shut()
    b.close()
finally: app.terminate(); llm.terminate()
print('FAILED:',bad)
