# Learning, knowledge per bot, sections and the vault, through the real window.
import subprocess,os,shutil,re,sys,threading,json,time
HERE=os.path.dirname(os.path.abspath(__file__))
from playwright.sync_api import sync_playwright
from common import hire
D='/tmp/hench-know'; shutil.rmtree(D,ignore_errors=True); H=D+'-home'; shutil.rmtree(H,ignore_errors=True); os.makedirs(H); O='/tmp/hench-pics/know'; shutil.rmtree(O,ignore_errors=True); os.makedirs(O)
os.makedirs(D); json.dump({'session':{'used':.34,'resets':int(time.time()+7000)*1000},'week':{'used':.88,'resets':int(time.time()+2.6*864e2)*1000},'t':int(time.time()*1000)},open(D+'/plan.json','w'))
open('/tmp/boiler notes.md','w').write('The boiler resets when you hold the green valve for nine seconds.\n')
llm=subprocess.Popen([sys.executable,HERE+'/llm.py']); app=subprocess.Popen([os.environ.get('HENCH','/tmp/hench')],env={**os.environ,'HENCH_DATA':D,'HOME':H},stdout=subprocess.PIPE,text=True); url=re.search(r'http\S+',app.stdout.readline()).group(); threading.Thread(target=lambda:list(app.stdout),daemon=True).start()
bad=[]
def ok(c,w): print(('PASS ' if c else 'FAIL ')+w); c or bad.append(w)
try:
  with sync_playwright() as p:
    b=p.chromium.launch(); g=b.new_context(viewport={'width':1360,'height':860},device_scale_factor=2).new_page(); g.set_default_timeout(6000); g.on('pageerror',lambda e:(print('PAGE ERROR',e),bad.append(str(e)))); g.goto(url); g.wait_for_selector('.start input')
    api=lambda path,v: g.evaluate("([p,v])=>import('/lib.js').then(l=>l.api(p,v))",[path,v]); S=lambda: g.evaluate("import('/lib.js').then(l=>l.api('state'))")
    api('here',{'set':{'name':'Mac mini','kind':'mini'}}); api('provider',{'do':'save','provider':{'name':'Local','kind':'openai','url':'http://127.0.0.1:9922/v1','model':'m'}}); api('config',{'set':{'user':'Sam'}})
    hire(g,range(8)); g.wait_for_timeout(300)
    names=lambda: [x.get_attribute('aria-label') for x in g.locator('.rail .tile').all()]
    ok(g.locator('.rail .main, .rail hr').count()==0 and len(names())>=6,'no star, no pin: '+','.join(names())); g.screenshot(path=O+'/rail0.png')
    # a bot's links into Hench, and how full the plan is
    g.fill('.comp textarea','how do i link my pc?'); g.keyboard.press('Enter'); g.wait_for_selector('.bub .place'); g.wait_for_timeout(900); g.screenshot(path=O+'/place.png')
    g.click('.bub .place >> text=Devices'); g.wait_for_timeout(300); ok(g.inner_text('dialog h2')=='Devices','a link in a message opens that place in Settings'); g.keyboard.press('Escape'); g.click('.bub .place >> text=Setup'); g.wait_for_timeout(300); ok(g.locator('.in-page [aria-label=Instructions]').count()==1,'and one to the bot\'s own settings'); g.click('text=Chat')
    g.click('.tabs >> text=Usage'); g.wait_for_timeout(400); g.screenshot(path=O+'/usage.png'); ok(g.locator('.limit').count()==0,'no Claude, no warning'); t=g.inner_text('.in-page .bx >> nth=0'); ok('34%' in t and '88%' in t and 'Almost full' in t and 'token' not in g.inner_text('.in-page').lower() and 'Daily limit for routines' in g.inner_text('.in-page'),'the Usage tab shows how full the plan is'); g.click('.tabs >> text=Chat'); g.evaluate("import('/forms.js').then(m=>m.settings())"); g.wait_for_timeout(300); ok('Usage' not in g.inner_text('dialog nav'),'and Settings no longer does'); g.keyboard.press('Escape')
    old=S()['config']['default']; cl=api('provider',{'do':'save','provider':{'name':'Claude Code','kind':'claude-cli'}}); api('config',{'set':{'default':cl if isinstance(cl,str) else [x['id'] for x in S()['config']['providers'] if x['kind']=='claude-cli'][0]}}); g.wait_for_selector('.limit'); g.wait_for_timeout(300); g.screenshot(path=O+'/limit.png')
    t=g.inner_text('.limit'); ok('88% of your weekly limit is used' in t and 'Starts over' in t,'warns above the message box: '+t.replace('\n',' ')); g.click('.limit >> text=See limits'); g.wait_for_timeout(200); ok('Weekly limit' in g.inner_text('.in-page'),'and opens the limits'); g.click('.tabs >> text=Chat')
    g.click('.limit [aria-label="Hide this"]'); g.evaluate("import('/app.js').then(m=>m.redraw())"); g.wait_for_timeout(200); ok(g.locator('.limit').count()==0,'closed, it stays away'); api('config',{'set':{'default':old}}); g.wait_for_timeout(300)
    # reporting a bug: on GitHub, or by a bot that shows it first
    went=[]; g.route('**/api/open',lambda r:(went.append(r.request.post_data_json['text']),r.fulfill(json=None))); bug=lambda:(g.evaluate("import('/forms.js').then(m=>m.settings('bug'))"),g.wait_for_timeout(300))
    bug(); g.click('dialog >> text=Open GitHub'); g.wait_for_timeout(200); ok(not went,'an empty report goes nowhere'); g.fill('dialog textarea','Search closes by itself\nI pressed Enter twice & it was gone'); g.keyboard.press('Escape'); bug(); ok('Enter twice' in g.input_value('dialog textarea'),'closing the page keeps what you typed'); g.screenshot(path=O+'/bug.png'); g.click('dialog button.go >> text=Open GitHub'); g.wait_for_timeout(300)
    ok(len(went)==1 and went[0].startswith('https://github.com/carbongotfound/hench/issues/new?title=Search+closes+by+itself&body=') and 'twice+%26+it' in went[0] and 'Hench+0.' in went[0] and g.locator('dialog').count()==0,'opens GitHub filled in: '+str(went))
    bug(); g.fill('dialog textarea','Search closes by itself'); g.click('dialog >> text=Ask Guv'); g.wait_for_selector('.card.open'); g.wait_for_timeout(500); g.screenshot(path=O+'/bugbot.png'); ok('gh issue create' in g.input_value('.card.open textarea'),'or a bot writes it, and asks before it posts'); g.press('.comp textarea','Escape'); g.wait_for_timeout(800); g.unroute('**/api/open')
    # vault
    g.evaluate("import('/forms.js').then(m=>m.settings('vault'))"); g.wait_for_timeout(300); g.screenshot(path=O+'/vault0.png'); g.click('.vempty button')
    i=g.locator('dialog:last-of-type input'); i.nth(0).fill('GitHub'); i.nth(1).fill('sam@mail.com'); i.nth(2).fill('hunter2-secret'); i.nth(3).fill('https://github.com/login'); g.wait_for_timeout(200); g.screenshot(path=O+'/vault1.png'); g.click('dialog:last-of-type button.go'); g.wait_for_timeout(400)
    for l,u in (('School portal','sam.k'),('OpenAI key',''),('Bookshop','sam')): api('vault',{'text':'x'*20,'set':{'label':l,'user':u,'site':''}})
    g.keyboard.press('Escape'); g.evaluate("import('/app.js').then(m=>m.load())"); g.wait_for_timeout(200); g.evaluate("import('/forms.js').then(m=>m.settings('vault'))"); g.wait_for_timeout(500); g.screenshot(path=O+'/vault2.png')
    t=g.inner_text('dialog .bx'); ok('GitHub' in t and 'sam@mail.com' in t and 'hunter2' not in g.content() and 'GITHUB' not in t,'vault reads like a list of logins'); g.click('dialog .closer')
    # sections
    g.locator('.tile').nth(1).click(button='right'); g.click('.menu >> text=Move to section'); g.click('.menu >> text=New section'); g.fill('dialog input','School'); g.locator('dialog .cast button').nth(6).click(); g.wait_for_timeout(200); g.screenshot(path=O+'/sec0.png'); g.click('dialog button.go'); g.wait_for_timeout(500)
    ok(g.locator('div.sec').count()==1 and names()[-1]=='Noggin','a section with two bots: '+','.join(names()))
    g.locator('.tile[aria-label=Blurb]').drag_to(g.locator('.tile[aria-label=Noggin]'),target_position={'x':70,'y':50}); g.wait_for_timeout(500); ok(names()[-1]=='Blurb' and [x for x in S()['bots'] if x['name']=='Blurb'][0]['section']=='School','dragging a bot into it')
    g.evaluate("0"); g.evaluate("import('/app.js').then(m=>m.redraw())"); g.wait_for_timeout(300); g.locator('div.sec').hover(); g.wait_for_timeout(200); g.screenshot(path=O+'/sec1.png'); n=len(names()); g.click('div.sec .x'); g.wait_for_timeout(200); ok(len(names())==n-3,'folds away'); g.screenshot(path=O+'/sec2.png'); g.click('div.sec .x')
    g.locator('div.sec').click(button='right'); g.click('.menu >> text=Edit section'); g.fill('dialog input','Study'); g.click('dialog button.go'); g.wait_for_timeout(500); ok('Study' in g.inner_text('div.sec'),'renames'); g.locator('div.sec').click(button='right'); g.click('.menu >> text=Remove section'); g.wait_for_timeout(500); ok(g.locator('div.sec').count()==0 and len(names())==n,'removing it keeps the bots')
    g.evaluate("0"); g.evaluate("import('/app.js').then(m=>m.putIn('School',[]))")
    ids={x['name']:x['id'] for x in S()['bots']}
    for x in ('Guv','Whim'): g.evaluate("([i])=>import('/app.js').then(m=>m.botSet(i,{pinned:true}))",[ids[x]])
    g.wait_for_timeout(300); r=g.locator('.tile.big').nth(1).bounding_box(); ok(g.locator('.tile.big').count()==2 and abs(r['width']-r['height'])<6 and r['width']>100,'pinned bots are big squares'); g.screenshot(path=O+'/pin0.png'); g.evaluate("0"); g.evaluate("import('/app.js').then(m=>m.redraw())"); g.wait_for_timeout(300); g.screenshot(path=O+'/pin1.png'); g.evaluate("0"); g.evaluate("import('/app.js').then(m=>m.redraw())")
    # knowledge
    g.click('.tile[aria-label=Kludge]'); g.wait_for_timeout(300); k=[x for x in S()['bots'] if x['name']=='Kludge'][0]['id']
    for x in ('Projects live in D:\\code and use pnpm, not npm.','Never touch the main branch directly.'): api('fact',{'do':'save','text':x,'chat':k,'on':False})
    g.evaluate("import('/app.js').then(async m=>{await m.load();m.openPage('knowledge')})"); g.wait_for_timeout(300)
    with g.expect_file_chooser() as fc: g.click('text=Add files')
    fc.value.set_files('/tmp/boiler notes.md'); g.wait_for_selector('text=Only Kludge reads this'); g.wait_for_timeout(2600); g.screenshot(path=O+'/know.png'); ok('boiler notes.md' in g.inner_text('.page'),'gave it a file')
    g.evaluate("import('/app.js').then(m=>m.openPage(''))"); g.click('.tile[aria-label=Snoop]'); g.wait_for_timeout(300); g.evaluate("import('/app.js').then(m=>m.openPage('knowledge'))"); g.wait_for_timeout(400); t=g.inner_text('.page'); ok('pnpm' not in t and 'boiler' not in t,"another bot doesn't know any of it")
    # a memory from another AI, for this one bot: pasted or as the file it sent
    g.click('.rail .tile >> nth=1'); g.click('.tabs >> text=Bot settings'); g.click('.subs >> text=Knows'); g.wait_for_timeout(400); cur=g.evaluate("import('/app.js').then(m=>m.st.cur)"); who=[x for x in S()['bots'] if x['id']==cur][0]; g.screenshot(path=O+'/bring0.png'); g.click('.in-page button:text-is("Bring")'); g.wait_for_timeout(400); g.screenshot(path=O+'/bring1.png')
    say=g.inner_text('dialog .rowbox'); ok('RULES' in say and 'FACTS' in say and g.locator('dialog button.go').is_disabled(),'says what to send to the other bot, and nothing to add yet')
    fill=lambda t: g.fill('dialog textarea',t)
    fill('RULES\n- Never post before I say yes.\nFACTS\n- 2026-09-01: the channel passed 1000 subs'); open('/tmp/hench-memory.md','w').write('FACTS\n- Sam films on Fridays\n'); pasted=g.input_value('dialog textarea'); fill(''); ok(g.locator('dialog button.go').is_disabled(),'empty again, nothing to add')
    with g.expect_file_chooser() as fc: g.click('dialog >> text=Or pick the file it sent')
    fc.value.set_files('/tmp/hench-memory.md'); g.wait_for_timeout(300); ok(g.locator('dialog button.go').is_enabled() and 'not a function' not in g.inner_text('body'),'a file alone is enough'); fill(pasted+'\n'+g.input_value('dialog textarea')); g.screenshot(path=O+'/bring2.png'); g.click('dialog button.go'); g.wait_for_selector('dialog',state='detached'); g.wait_for_timeout(500); g.screenshot(path=O+'/bring3.png')
    mine=[f['text'] for f in S()['facts'] if f['bot']==who['id'] and not f['shared']]; now=[x for x in S()['bots'] if x['id']==who['id']][0]
    ok('2026-09-01: the channel passed 1000 subs' in mine and 'Sam films on Fridays' in mine and '2026-09-01' in g.inner_text('.in-page'),'both are in what this bot knows, with the date'); ok(now['about']==who['about']+'\nNever post before I say yes.' and all('Never post' not in f for f in mine),'its rules went into the instructions, after what was there')
    ok(not any('Never post' in x['about'] for x in S()['bots'] if x['id']!=who['id']),'and into no other bot'); g.click('.in-page button:text-is("Bring")'); g.fill('dialog textarea','- Sam films on Fridays'); g.click('dialog button.go'); g.wait_for_timeout(400); ok('Nothing new' in g.inner_text('dialog'),'bringing the same again says so'); g.click('dialog >> text=Cancel')
    # what's new: after an update, not too often, never on a first run
    r=g.evaluate('''async()=>{const {due}=await import('/news.js'),D=864e5,all=[['3.0.0',[[0,'c']]],['2.9.0',[[0,'b']]],['2.8.0',[[0,'a']]]],f=(v,seen,ago)=>due(v,seen,Date.now()-ago*D,Date.now(),all).map(l=>l[1]).join('');
      return [f('2.9.0','2.8.0',9),f('2.9.0','2.8.0',1),f('3.0.0','2.8.0',9),f('2.9.5','2.9.0',9),f('2.10.0','2.9.0',9)]}''')
    ok(r==['b','','cb','',''],'news: only what is new, not days in a row, held back news comes along later %s'%r)
    g.evaluate("localStorage.removeItem('newsRead');localStorage.removeItem('newsReadAt')"); g.reload(); g.wait_for_selector('.tile'); g.wait_for_timeout(1500); ok(g.locator('.news').count()==0,'no news in a window that never missed any')
    # The update of a linked computer: the main one restarts, this window loads the new page, and then this computer restarts too.
    g.evaluate("localStorage.removeItem('newsRead');localStorage.removeItem('newsReadAt');localStorage.newsSeen='0.1.0'")
    g.route('**/api/here',lambda q:q.fulfill(json={**q.fetch().json(),'version':'0.0.1'})); g.reload(); g.wait_for_selector('.tile'); g.wait_for_timeout(1500); ok(g.locator('.news').count()==0,'no news while this computer still has to restart for the update'); g.unroute('**/api/here')
    g.reload(); g.wait_for_selector('.news'); g.reload(); g.wait_for_selector('.news'); ok(True,'a restart takes the window, not the news'); g.wait_for_timeout(700); g.screenshot(path=O+'/news.png'); ok(g.locator('.news .said').count()>0,'an update tells its news')
    went=[]; g.route('**/api/open',lambda q:(went.append(q.request.post_data_json['text']),q.fulfill(json={}))); g.evaluate("import('/app.js').then(l=>{window.was=l.st.version;l.st.version='9.9.9'})"); shown=g.inner_text('.news h2 small'); g.click('.news >> text=Check out the full changelog'); g.wait_for_timeout(200)
    g.evaluate("import('/app.js').then(l=>{l.st.version='9.9.9-beta.1'})"); g.click('.news >> text=Check out the full changelog'); g.wait_for_timeout(200); g.evaluate("import('/app.js').then(l=>{l.st.version=window.was})"); g.unroute('**/api/open')
    ok(re.fullmatch(r'[\d.]+(-beta\.\d+)?',shown) and went==['https://github.com/carbongotfound/hench/releases/tag/v'+shown,'https://github.com/carbongotfound/hench/releases'],f'the changelog opens the release of the version it shows {shown} {went}'); g.click('.news >> text=Nice'); g.reload(); g.wait_for_selector('.tile'); g.wait_for_timeout(1500); ok(g.locator('.news').count()==0,'once')
    b.close()
finally: app.terminate(); llm.terminate()
print('FAILED:',bad)
