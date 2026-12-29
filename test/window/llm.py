import json,time,re
from http.server import BaseHTTPRequestHandler,ThreadingHTTPServer
import os; os.makedirs('/tmp/hench-pics',exist_ok=True); LOG=open('/tmp/hench-pics/reqs.jsonl','w')
PAGE='<!doctype html><title>Desk setup</title><style>body{font:16px system-ui;margin:40px;color:#222}td,th{padding:8px 20px 8px 0;text-align:left;border-bottom:1px solid #ddd}button{padding:8px 16px}</style><h1>Cheap keyboards, ranked</h1><table><tr><th>Board<th>Price<th>Why</tr><tr><td>Board A<td>$39<td>hot swap</tr><tr><td>Board B<td>$45<td>quiet</tr></table><p id=n></p><button onclick="parent.postMessage({run:\'Morning brief\'},\'*\')">Refresh</button><script>n.textContent="script ran";fetch("http://127.0.0.1/").catch(()=>n.textContent+=", network blocked")</script>'
def plan(body):
    ms=[]
    for m in body['messages']: # what the user writes meanwhile is a message of its own, right behind the last tool's result
        if ms and m['role']=='user' and str(m.get('content')).startswith('The user just said: ') and ms[-1]['role']=='tool': ms[-1]={**ms[-1],'content':str(ms[-1].get('content'))+'\n'+m['content']}
        else: ms.append(m)
    ms=[m for m in ms if 'The picture the screen tool took' not in str(m.get('content'))]; last=[m for m in ms if m['role']=='user'][-1]['content']
    if isinstance(last,list): last=' '.join(p.get('text','') for p in last)
    last=re.sub(r'\[What your tools found before this.*?\[End of that\]\s*','',last,flags=re.S)
    done=0
    for m in reversed(ms):
        if m['role']=='user': break
        if m['role']=='tool': done+=1
    sysm=ms[0]['content']; l=last.lower()
    if '[a quick answer next to your job]' in l: return ('ANSWER It\'s the one about keyboards.' if 'video again' in l.split('they just wrote:')[-1] else 'PASS'),[]
    if 'minor or harm?' in l: return ('HARM That\'s your thesis and nothing brings it back. Move it to the Trash instead.' if 'thesis' in l else 'OWN'),[]
    if 'where is the kit' in l: open('/tmp/hench e2e kit.md','w').write('hi'); return 'Changes are in the [upload kit](</tmp/hench e2e kit.md>). The [old one](</tmp/gone away.md>) is gone, and [this](<https://example.com/a>) is the page.',[]
    if 'make some room' in l:
        if not done: return 'Checking what takes the most space.',[('run',{'doing':'Deleting old folders','cmd':'rm -rf /tmp/hench-e2e/thesis'})]
        return "**Freed up `4.1 GB`.** Caches and old installers are gone.\n\nI left `thesis` alone. It's big, but nothing brings it back once it's gone. Want it deleted? Just say so.",[]
    if 'updated summary' in l: return 'They talked about keyboards.',[]
    if 'You are Snoop' in sysm and 'find' in l and not done: return 'Checked two shops. Board A is $39, Board B is $45.',[]
    one=lambda say,call,after: (say,[call]) if not done else (after,[]) if 'the user said no' not in str(ms[-1].get('content')) else ("Okay, I won't.",[])
    if 'downloads' in l:
        steps=[('run',{'doing':'Looking through Downloads','cmd':'sleep 2'}),('run',{'doing':'Reading the invoices','cmd':'sleep 2'}),('run',{'doing':'Sorting your files','cmd':'sleep 2'})]
        if done<3: return ('Having a look. Nothing gets deleted unless you say so.' if not done else ''),[steps[done]]
        return "**Sorted `202` of `214` files into 4 folders.** Nothing was deleted.\n\n- **Photos** (`96`): grouped by month.\n- **Invoices** (`31`): renamed to the date and the shop, so you can find them again.\n- **Documents** (`48`): the newest copy is on top, older ones are in `Old`.\n- **Installers** (`27`): `3.4 GB`, all for apps you already have.\n\nThe other `12` could be anything, so I left them where they were.\n\nWant me to bin the installers?",[]
    if 'report this bug' in l: return one('Checked it, here\'s what I\'d post.',('run',{'doing':'Writing the report','cmd':'gh issue create -R carbongotfound/hench --title "Search closes by itself" --body "Open search, press Enter twice. It closes."'}),'Posted.')
    if 'link my pc' in l:
        if not done: return '',[('skill',{'doing':'Checking Hench','name':'Hench help'})]
        return "**Open [Settings, Devices](hench:devices) and press Get a code.** Then type that code in Hench on the other computer.\n\nWhat I may do over there is in [Settings, Permissions](hench:rules), and how I work is in [Bot settings, Setup](hench:setup).",[]
    if 'upload' in l: # a slow job: done nine seconds after /tmp/hench-up was touched
        said=str(ms[-1].get('content')); w=('wait',{'doing':'Waiting for upload','check':'[ $(( $(date +%s) - $(stat -c %Y /tmp/hench-up) )) -gt 9 ] && echo done || echo not yet'})
        if not done: return 'Uploading it now. I\'ll stay on it.',[w]
        if 'just said' in said: return 'About halfway. I\'ll tell you when it\'s done.',[w]
        if 'finished.' not in said: return '',[w]
        return "**It's up.** The link works for `3 days`: https://example.com/d/holiday-video",[]
    if 'horror version' in l: return "**Here it is:** https://example.com/d/72abc#Key42 or [the page](https://example.com/page)",[]
    if 'notes on my macbook' in l: # a Mac that doesn't let Hench in yet
        if done<2: return ('Opening Notes on your MacBook Air.' if not done else ''),[('screen',[{'doing':'Opening Notes','do':'open','at':'Notes','on':'MacBook Air'},{'doing':'Checking it worked','do':'see','at':'Notes','on':'MacBook Air','show':True}][done])]
        return '**The shopping list is in Notes on your MacBook Air.** Milk, eggs and coffee.',[]
    if 'new videos up' in l: # a website that wants a login: the card, then a code
        w=[{'doing':'Signing in','do':'login','at':'mail','text':'email'},{'doing':'Signing in','do':'login','at':'pass','text':'password'},{'doing':'Entering the code','do':'login','at':'code','text':'code'}]
        if done<3: return ('YouTube Studio wants a login first.' if not done else ''),[('screen',w[done])]
        return "You're in, and both videos are up.",[]
    if 'mail app' in l: # on the screen: the first step asks to use it at all, the second presses Send
        if done<2: return ('Opening Mail.' if not done else ''),[('screen',[{'doing':'Opening Mail','do':'open','at':'Mail'},{'doing':'Sending the reply','do':'press','at':'e4'}][done])]
        return 'Sent it.',[]
    if 'tidy' in l:
        if not done: return "Looking at what's in there first.",[('run',{'cmd':'ls -la /tmp | head -5'})]
        if done==1: return '',[('run',{'cmd':'rm -r /tmp/hench-e2e/junk'})]
        return 'Done. 1 folder gone, nothing else touched.',[]
    if 'keep the game going' in l: return one("It's waiting for a yes.",('run',{'doing':'Answering the game session','cmd':'tmux -L hench-e2e send-keys -t game 1 Enter'}),'Answered it.')
    if 'mail sara' in l: return one('Wrote it. Here it is before it goes out.',('app',{'tool':'Gmail/send_email','args':{'to':'sara@example.com','subject':'Friday meeting','body':'Hi Sara,\n\nCan we move Friday to 3 pm? The room is free then.\n\nSam'},**({'ok':'and send it'} if 'and send it' in l else {})}),'Sent to Sara.')
    if 'keyboard' in l and 'order' in l: return one('Found it, and it ships tomorrow.',('app',{'tool':'Shop/checkout','args':{'item':'Board A, 75%, black','quantity':1,'total':'$39.00 with shipping','pay_with':'Card on file','deliver_to':'Home'}}),'Ordered. It should be here on Monday.')
    if 'ship' in l: return one('Tests pass, 3 commits ready.',('run',{'cmd':'git push origin main'}),'Pushed.')
    if 'server' in l: return one('',('run',{'cmd':'cat ~/.ssh/config'}),'Got the address.')
    if 'only talk' in l: return one('',('bot',{'to':'Guv','instructions':'Keep track of what Sam has going on. Answer in one line unless asked for more. Never suggest meetings before 10.'}),'Saved.')
    if 'weather' in l and 'in the vault' not in l and not done: return 'I need a key for that weather site.',[('ask',{'q':'Paste your OpenWeather key','secret':'WEATHER_KEY'})]
    if 'compare' in l:
        if not done: return 'On it. Snoop can check the prices.',[('bot',{'to':'Snoop','job':'find prices for two cheap keyboards'})]
        if done==1: return '',[('show',{'page':'Cheap keyboards','html':PAGE})]
        return "**Board A** wins at $39. It's hot swap, so you can change switches later.\n\n| Board | Price | Loud? |\n|---|---|---|\n| Board A | $39 | a bit |\n| Board B | $45 | no |\n\nFull list is in the page above. Source: https://example.com/boards",[]
    if 'every weekday' in l:
        if not done: return '',[('routine',{'op':'save','name':'Morning brief','do':'Say what is due today','when':'weekdays 08:00'}),('remember',{'fact':'Likes the brief at 8:00'})]
        return "Set. I'll post it here every weekday at 08:00.",[]
    if 'long list' in l and not done: return '',[('ask',{'q':'**The new thumbnail is live.** OK to post the rest?\n\n1. **Pinned comment:** `what should it play next`\n2. **Replies:**\n   - @sam: `appreciate it`\n   - @kim: `with what`\n3. **Short**, set for `Mon 28 Dec, 18:00`','options':['Yes, all of it','Just the replies']})]
    if 'think it over' in l: return '\n\nThought about it. Keep the small one.',[] # a blank line, then nothing for a while
    if 'question' in l and not done: return '',[('ask',{'q':'Which size should I go for?','options':['60%','75%','Full size']})]
    if 'code' in l: return "Here:\n\n```python\nfor f in Path('.').glob('*.png'):\n    f.rename(f\"{f.stat().st_mtime:.0f}.png\")\n```\n\n1. Reads every PNG\n2. Renames it by date\n   - keeps the ending\n   - *never* deletes\n\nRun it with `python rename.py`.",[]
    if 'slow' in l: return ' '.join('word%d'%i for i in range(400)),[]
    return 'Got it, '+re.sub(r'\n.*','',last,flags=re.S)[:40]+'.',[]
class H(BaseHTTPRequestHandler):
    def log_message(s,*a): pass
    def do_GET(s):
        b=json.dumps({'data':[{'id':'big-model'},{'id':'small-model'}]}).encode(); s.send_response(200); s.send_header('Content-Length',str(len(b))); s.end_headers(); s.wfile.write(b)
    def do_POST(s):
        raw=s.rfile.read(int(s.headers['Content-Length'])); body=json.loads(raw); LOG.write(raw.decode()+'\n'); LOG.flush()
        text,calls=plan(body); s.send_response(200); s.send_header('Content-Type','text/event-stream'); s.end_headers()
        def put(o): s.wfile.write(('data: '+json.dumps(o)+'\n\n').encode()); s.wfile.flush()
        try:
            time.sleep(.35)
            for w in re.findall(r'\S+\s*|\s+',text): put({'choices':[{'delta':{'content':w}}]}); time.sleep(.015 if w.strip() else 3)
            for i,(n,a) in enumerate(calls): put({'choices':[{'delta':{'tool_calls':[{'index':i,'id':'c%d%d'%(time.time()*1000,i),'function':{'name':n,'arguments':json.dumps(a)}}]}}]})
            put({'choices':[],'usage':{'prompt_tokens':len(raw)//4,'completion_tokens':len(text)//4+10,'prompt_tokens_details':{'cached_tokens':len(raw)//8}}}); s.wfile.write(b'data: [DONE]\n\n')
        except BrokenPipeError: pass
ThreadingHTTPServer(('127.0.0.1',9922),H).serve_forever()
