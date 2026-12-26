import sys,json
which=sys.argv[1]; T={'Gmail':[('send_email','Send an email'),('find_email','Find mail')],'Shop':[('checkout','Place the order')]}[which]
for l in sys.stdin:
    m=json.loads(l)
    if 'id' not in m: continue
    r={'initialize':{'protocolVersion':'2025-06-18','capabilities':{'tools':{}},'serverInfo':{'name':which,'version':'1'}},'tools/list':{'tools':[{'name':n,'description':d,'inputSchema':{'type':'object'}} for n,d in T]},'tools/call':{'content':[{'type':'text','text':'ok '+json.dumps(m.get('params'))}]}}.get(m['method'],{})
    if m['method']=='tools/call': open('/tmp/shop.log','a').write(which+' '+m['params']['name']+'\n')
    print(json.dumps({'jsonrpc':'2.0','id':m['id'],'result':r}),flush=True)
