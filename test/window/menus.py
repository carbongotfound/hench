# Right-click: a link, marked text and the text boxes, the way the Windows window needs it. In a browser only the link gets our own menu.
import subprocess,os,re,sys,threading,shutil
HERE=os.path.dirname(os.path.abspath(__file__))
from playwright.sync_api import sync_playwright
from common import hire
O='/tmp/hench-pics/menus'; shutil.rmtree(O,ignore_errors=True); os.makedirs(O); D='/tmp/hench-menus'; H=D+'-home'; [shutil.rmtree(x,ignore_errors=True) for x in (D,H)]; os.makedirs(H); bad=[]
def ok(c,w): print(('PASS ' if c else 'FAIL ')+w); c or bad.append(w)
llm=subprocess.Popen([sys.executable,HERE+'/llm.py']); app=subprocess.Popen([os.environ.get('HENCH','/tmp/hench')],env={**os.environ,'HENCH_DATA':D,'HOME':H},stdout=subprocess.PIPE,text=True); url=re.search(r'http\S+',app.stdout.readline()).group(); threading.Thread(target=lambda:list(app.stdout),daemon=True).start()
try:
  with sync_playwright() as p:
    b=p.chromium.launch()
    def window(windows):
        c=b.new_context(viewport={'width':1360,'height':860},permissions=['clipboard-read','clipboard-write']); windows and c.add_init_script("window.henchWin=()=>{}"); g=c.new_page(); g.set_default_timeout(8000); g.on('pageerror',lambda e:(print('PAGE ERROR',e),bad.append(str(e)))); g.goto(url); return g
    g=window(True); g.wait_for_selector('.start input'); api=lambda path,v: g.evaluate("([p,v])=>import('/lib.js').then(l=>l.api(p,v))",[path,v])
    api('provider',{'do':'save','provider':{'name':'Local','kind':'openai','url':'http://127.0.0.1:9922/v1','model':'m'}}); api('config',{'set':{'user':'Sam'}}); hire(g,range(2)); g.reload(); g.click('.tile >> nth=0'); box=g.locator('.comp textarea')
    items=lambda: g.locator('.menu button').all_inner_texts(); pick=lambda t:(g.click(f'.menu button:text-is("{t}")'),g.wait_for_timeout(250)); clip=lambda: g.evaluate('navigator.clipboard.readText()')
    box.fill('send me the horror version'); box.press('Enter'); link=g.locator('.msg:not(.me) .bub a').first; link.wait_for(); g.wait_for_timeout(400)
    link.click(button='right'); ok(items()==['Open','Copy link'],f'a link has its menu {items()}'); g.screenshot(path=O+'/link.png'); pick('Copy link'); ok(clip()=='https://example.com/d/72abc#Key42','the whole link is copied, with what is after the #')
    g.locator('.msg:not(.me) .bub a').nth(1).click(button='right'); pick('Copy link'); ok(clip()=='https://example.com/page','a link with a name gives its address')
    g.locator('.msg:not(.me) .bub strong').first.dblclick(position={'x':8,'y':8}); g.locator('.msg:not(.me) .bub strong').first.click(button='right'); ok(items()==['Copy'],f'marked text can be copied {items()}'); pick('Copy'); ok(clip().strip()=='Here',f'just what is marked {clip()!r}')
    box.fill('one two'); box.click(button='right'); ok(items()==['Paste'],'nothing marked, only paste'); g.keyboard.press('Escape'); box.press('Control+a'); box.click(button='right'); ok(items()==['Cut','Copy','Paste'],f'a text box has all three {items()}'); pick('Cut'); ok(box.input_value()=='' and clip()=='one two','cut'); box.click(button='right'); pick('Paste'); box.click(button='right'); pick('Paste'); ok(box.input_value()=='one twoone two',f'paste, twice {box.input_value()!r}'); box.press('Control+z'); ok(box.input_value()=='one two','and it can be undone'); g.screenshot(path=O+'/box.png')
    g.evaluate("import('/forms.js').then(m=>m.settings('general'))"); f=g.locator('dialog input.in').first; f.wait_for(); f.press('Control+a'); f.click(button='right'); pick('Paste'); ok(f.input_value()=='one two','also in settings'); g.keyboard.press('Escape')
    g=window(False); link=g.locator('.msg:not(.me) .bub a').first; link.wait_for(); link.click(button='right'); ok(items()==['Open','Copy link'],'in a browser the link has it too'); g.keyboard.press('Escape'); g.locator('.comp textarea').click(button='right'); ok(items()==[],"and a text box keeps the browser's own menu")
    b.close()
finally: app.terminate(); llm.terminate()
print('FAILED:',bad)
