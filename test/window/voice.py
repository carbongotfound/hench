# Dictation in Settings, with a pretend HenchVoice (voice_fake.py). The real one gets its turn on GitHub's Mac and Windows, in test/voice.py.
import json,os,re,shutil,subprocess,sys,time
HERE=os.path.dirname(os.path.abspath(__file__))
from playwright.sync_api import sync_playwright
from common import hire
O='/tmp/hench-pics/voice'; D='/tmp/hench-voice'
for x in (O,D): shutil.rmtree(x,ignore_errors=True); os.makedirs(x)
bad=[]; FAKE='^[^ ]*python3? .*/voice_fake'
def ok(c,w): print(('PASS ' if c else 'FAIL ')+w); c or bad.append(w)
os.makedirs(D+'/dictation'); open(D+'/dictation/settings.json','w').write('{"words":"Duckable"}') # from when it was an app of its own
start=lambda:subprocess.Popen([os.environ.get('HENCH','/tmp/hench')],env={**os.environ,'HENCH_DATA':D+'/data','HOME':D,'XDG_CONFIG_HOME':D,'HENCH_VOICE':HERE+'/voice_fake.py'},stdout=subprocess.PIPE,text=True)
running=lambda:subprocess.run(['pgrep','-af',FAKE],capture_output=True,text=True).stdout.strip()
told=lambda:[json.loads(l) for l in open(D+'/data/voice/told')]
llm=subprocess.Popen([sys.executable,HERE+'/llm.py']); app=start(); url=re.search(r'http\S+',app.stdout.readline())[0]
try:
  with sync_playwright() as p:
    g=p.chromium.launch().new_context(viewport={'width':1360,'height':860}).new_page(); g.on('pageerror',lambda e:(print('PAGE ERROR',e),bad.append(str(e)))); g.goto(url); g.wait_for_selector('.start input')
    api=lambda path,v: g.evaluate("([p,v])=>import('/lib.js').then(l=>l.api(p,v))",[path,v])
    api('provider',{'do':'save','provider':{'name':'Local','kind':'openai','url':'http://127.0.0.1:9922/v1','model':'m'}}); api('config',{'set':{'user':'Sam'}}); hire(g)
    S=lambda n:(g.wait_for_timeout(300),g.screenshot(path=f'{O}/{n}.png'))
    ok(running()=='','nothing runs until somebody wants it'); ok(g.locator('.comp [aria-label=Talk]').count()==0,'no microphone button where there are hotkeys')
    g.click('.foot [aria-label^=Settings]'); g.click('.set nav button:text-is("Dictation")'); g.wait_for_selector('text=Speech model'); S('1-off'); t=g.inner_text('.set'); ok('Downloads Large v3 turbo first, 574 MB' in t and 'Keys' not in t,'off: it says what it would download')
    ok('Duckable' in open(D+'/data/voice/settings.json').read(),'settings of the app it was come along')
    g.click('.switch >> nth=0'); g.wait_for_selector('.ln .pct'); S('2-getting'); g.wait_for_selector('text=In use',timeout=9000); g.wait_for_timeout(300); t=g.inner_text('.set'); ok('Your Mac has to allow it' in t and 'Hey Guv' in t,'on, and it says what is still missing'); S('3-on')
    g.click('.ln:has-text("has to allow") .btn'); g.wait_for_timeout(400); ok('has to allow' not in g.inner_text('.set'),'allowed: that line goes'); g.click('.ln:has-text("Hey Guv") .switch'); g.wait_for_timeout(300); g.select_option('.sel','b'); g.wait_for_timeout(300); g.click('.ln:has-text("Talk and send") .btn'); g.click('.ln:has-text("Words it") .btn'); g.wait_for_timeout(400)
    x=told(); ok(all(y in x for y in (['wake',True],['mic','b'],['open','hotkey-send'],['open','words'])),'every control reaches it'); ok('stays on and waits' in g.inner_text('.set'),'it says when the microphone stays on'); g.evaluate("document.querySelector('.set > section').scrollTop=9999"); S('4-rest')
    g.click('.set nav button:text-is("General")'); g.wait_for_timeout(1500); n=len(told()); g.wait_for_timeout(1500); ok(len(told())==n and 'Your name' in g.inner_text('.set'),'another page: it stops asking and stays there')
    subprocess.run(['pkill','-f',FAKE]); g.wait_for_timeout(11500); ok('--on' in running(),'it comes back by itself after a crash')
    app.terminate(); app.wait(); time.sleep(.5); ok(running()=='','it goes when Hench goes')
    app=start(); url=re.search(r'http\S+',app.stdout.readline())[0]; time.sleep(1); ok('--on' in running(),'and starts with Hench again')
    g.goto(url); g.wait_for_selector('.foot'); g.click('.foot [aria-label^=Settings]'); g.click('.set nav button:text-is("Dictation")'); g.wait_for_selector('text=Without keys'); g.click('.switch >> nth=0'); g.wait_for_timeout(700); ok('--on' not in running() and 'Without keys' not in g.inner_text('.set'),'off again'); S('5-off-again')
finally: app.terminate(); llm.terminate()
print('FAILED:',bad)
