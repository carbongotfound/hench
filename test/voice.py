# The real HenchVoice with the real speech engine, on a real Mac or Windows PC: downloads the smallest model, turns a recording into text, and leaves nothing running.
# python3 test/voice.py out/Hench.app/Contents/MacOS/HenchVoice
import json,os,re,shutil,subprocess,sys,tempfile,threading,time,queue
HERE=os.path.dirname(os.path.dirname(os.path.abspath(__file__))); exe=os.path.abspath(sys.argv[1]); home=os.environ.get('DICTATION_HOME') or os.path.join(tempfile.gettempdir(),'hench-voice-test'); shutil.rmtree(home,ignore_errors=True); os.makedirs(home)
win=os.name=='nt'; clip=HERE+'/voice/core/test/short.wav'; want=re.findall(r'\w+',open(HERE+'/voice/core/test/short.txt').read().lower()); bad=[]
def ok(c,w): print(('PASS ' if c else 'FAIL ')+w,flush=True); c or bad.append(w)
class Voice:
    def __init__(s,*a):
        s.p=subprocess.Popen([exe,*a],stdin=subprocess.PIPE,stdout=subprocess.PIPE,stderr=sys.stderr,env={**os.environ,'DICTATION_HOME':home}); s.q=queue.Queue(); s.n=0
        threading.Thread(target=lambda:[s.q.put(json.loads(l)) for l in s.p.stdout],daemon=True).start()
    def ask(s,do,to=None,wait=90):
        s.n+=1; s.p.stdin.write((json.dumps({'id':s.n,'do':do,'to':to})+'\n').encode()); s.p.stdin.flush(); r=s.q.get(timeout=wait); assert r['id']==s.n,r; return r
    def until(s,f,wait):
        end=time.time()+wait
        while time.time()<end:
            v=s.ask('view')['is']
            if f(v): return v
            if v['status']['state']=='error': break
            time.sleep(1)
        return v
    def close(s): s.p.stdin.close(); s.p.wait(10)
engines=lambda: subprocess.run(['tasklist','/FI','IMAGENAME eq whisper-server.exe'] if win else ['pgrep','-fl','whisper-server'],capture_output=True,text=True).stdout.count('whisper-server')
v=Voice(); x=v.ask('view')['is']; print({k:x[k] for k in ('on','status','model','best','hotkey_text','send_hotkey_text','wake_phrase')},[(m['name'],m['megabytes']) for m in x['models']]); ok(not x['on'] and len(x['models'])==4,'it starts, switched off')
ok('Pick a model' in v.ask('hear',clip).get('error',''),'without a model it says so')
v.ask('model','base.en-q5_1'); t=time.time(); x=v.until(lambda v:v['status']['state']=='ready',600); ok(x['status']['state']=='ready',f"downloaded and loaded in {time.time()-t:.0f} s: {x['status']['text']}")
t=time.time(); r=v.ask('hear',clip); got=re.findall(r'\w+',r.get('is','').lower()); ok(len(set(want)&set(got))>=.7*len(set(want)),f"{time.time()-t:.1f} s: {r}")
ok('error' in v.ask('hear',home+'/none.wav'),'a recording that is not there is only an error'); v.close(); time.sleep(2); ok(engines()==0,'nothing is left running')
v=Voice('--on'); x=v.until(lambda v:v['on'] and v['status']['state']=='ready',90); ok(x['on'] and x['status']['state']=='ready','switched on, with the hotkeys and the string'); r=v.ask('hear',clip); ok('is' in r,'a phone can still use it'); v.ask('open','model'); time.sleep(4)
if os.path.isdir('/tmp/pics') and not win: subprocess.run(['screencapture','-x','/tmp/pics/voice.png'])
ok(v.p.poll() is None,'and it stays up'); v.p.kill(); v.p.wait(); time.sleep(3); ok(engines()==0,'killed: the engine goes too')
print('FAILED:',bad); sys.exit(bool(bad))
