#!/usr/bin/env python3
# A pretend HenchVoice: same lines of JSON, no model, no microphone. What it was told goes to $DICTATION_HOME/told.
import json,os,sys,time,wave
home=os.environ['DICTATION_HOME']; on='--on' in sys.argv; got={'base.en-q5_1'} if os.path.exists(home+'/got') else set(); left={}
v={'mac':True,'hotkey_text':'Ctrl+Option','send_hotkey_text':'Ctrl+Shift','wake':False,'wake_phrase':'Hey Guv','wake_sends':False,'waiting':False,'wake_problem':'','wake_progress':None,'mic':None,'mics':[{'id':'a','name':'MacBook Air Microphone'},{'id':'b','name':'AirPods Pro'}],'model':'large-v3-turbo-q5_0','best':'large-v3-turbo-q5_0','words':'Hench','history':[],'can_type':False}
M=[('large-v3-turbo-q5_0','Large v3 turbo','Best with names and accents',574),('medium.en-q5_0','Medium','English only',539),('small.en-q5_1','Small','English only, twice as fast',190),('base.en-q5_1','Base','English only, fastest, used without a GPU',59)]
def view():
    for m,t in list(left.items()):
        if time.time()>t+1.5: del left[m]; got.add(m); open(home+'/got','w').close()
    ready=v['model'] in got
    return {**v,'on':on,'status':{'state':'ready' if ready else 'missing','text':'Large v3 turbo on the GPU' if ready else 'Downloading Large v3 turbo'},'models':[{'id':i,'name':n,'note':t,'megabytes':b,'ready':i in got,'progress':min(.99,(time.time()-left[i])/1.5) if i in left else None} for i,n,t,b in M]}
for line in sys.stdin:
    a=json.loads(line); d,to=a['do'],a.get('to'); open(home+'/told','a').write(json.dumps([d,to])+'\n'); out={'id':a['id']}
    if d=='on':
        on=True
        if v['model'] not in got: left[v['model']]=time.time()
    elif d=='model':
        v['model']=to
        if to not in got: left[to]=time.time()
    elif d in ('wake','mic'): v[d]=to
    elif d=='allow': v['can_type']=True
    view()
    if d in('warm','hear') and v['model'] not in got: out['error']='Pick a model first, in Settings, Dictation'
    elif d=='hear':
        w=wave.open(to); open(home+'/told','a').write(json.dumps(['wav',w.getframerate(),w.getnchannels(),w.getsampwidth(),round(w.getnframes()/w.getframerate(),1)])+'\n'); time.sleep(.6); out['is']='Tell Snoop to check the mail.'
    else: out['is']=view()
    print(json.dumps(out),flush=True)
