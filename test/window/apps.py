# Connecting apps: a service that signs you in, one that turns Hench away, one that is broken, and Google's own key.
import subprocess,os,re,shutil,threading,sys,json,urllib.request,urllib.parse
from http.server import BaseHTTPRequestHandler,ThreadingHTTPServer
from playwright.sync_api import sync_playwright
from common import hire
class H(BaseHTTPRequestHandler):
    def log_message(s,*a): pass
    def out(s,o,code=200,**h):
        b=json.dumps(o).encode(); s.send_response(code); [s.send_header(k.replace('_','-'),v) for k,v in h.items()]; s.send_header('Content-Type','application/json'); s.send_header('Content-Length',str(len(b))); s.end_headers(); s.wfile.write(b)
    def me(s): return f'http://127.0.0.1:{s.server.server_port}'
    def do_GET(s):
        if s.server.kind=='open' and 'oauth-authorization-server' in s.path: return s.out({'authorization_endpoint':s.me()+'/authorize','token_endpoint':s.me()+'/token','registration_endpoint':s.me()+'/register'})
        if s.server.kind=='closed' and 'oauth-authorization-server' in s.path: return s.out({'authorization_endpoint':s.me()+'/authorize','token_endpoint':s.me()+'/token'})
        s.out({},404)
    def do_POST(s):
        raw=s.rfile.read(int(s.headers['Content-Length'])).decode()
        if s.path=='/register': s.server.back=json.loads(raw)['redirect_uris'][0]; return s.out({'client_id':'c1'})
        if s.path=='/token': return s.out({'access_token':'tok','expires_in':3600})
        if s.server.kind=='broken': return s.out({'error':'on fire'},500)
        if s.headers.get('Authorization') not in ('Bearer tok','Bearer pasted-key'): return s.out({},401)
        m=json.loads(raw)
        if 'id' not in m: s.send_response(202); s.end_headers(); return
        s.out({'jsonrpc':'2.0','id':m['id'],'result':{'initialize':{'protocolVersion':'2025-06-18','capabilities':{},'serverInfo':{'name':'x','version':'1'}},'tools/list':{'tools':[{'name':n,'description':n,'inputSchema':{'type':'object'}} for n in ('find','make')]}}.get(m['method'],{})})
srv={}
for k in ('open','closed','broken'): srv[k]=ThreadingHTTPServer(('127.0.0.1',0),H); srv[k].kind=k; threading.Thread(target=srv[k].serve_forever,daemon=True).start()
D='/tmp/hench-apps'; O='/tmp/hench-pics/apps'; [shutil.rmtree(x,ignore_errors=True) for x in (D,D+'-h',O)]; os.makedirs(D+'-h'); os.makedirs(O); OPENED='/tmp/hench-apps-opened'; open(OPENED,'w').close()
app=subprocess.Popen([os.environ.get('HENCH','/tmp/hench')],env={**os.environ,'HENCH_DATA':D,'HOME':D+'-h','HENCH_OPENED':OPENED},stdout=subprocess.PIPE,text=True); url=re.search(r'http\S+',app.stdout.readline()).group(); threading.Thread(target=lambda:list(app.stdout),daemon=True).start(); bad=[]
def ok(c,w): print(('PASS ' if c else 'FAIL ')+w); c or bad.append(w)
try:
  with sync_playwright() as p:
    b=p.chromium.launch(); g=b.new_context(viewport={'width':1440,'height':900}).new_page(); g.set_default_timeout(7000); g.on('pageerror',lambda e:(print('ERR',e),bad.append(str(e)))); g.goto(url); g.wait_for_selector('.start input'); hire(g,range(2))
    g.click('.booth button[title^=Connect]'); row=lambda n: g.locator(f'.app:has(b:text-is("{n}"))').first
    def add(n,kind): g.click('.app:has(b:text-is("Any MCP server")) button'); d=g.locator('dialog').last; d.locator('input').nth(0).fill(n); d.locator('input').nth(1).fill(f'http://127.0.0.1:{srv[kind].server_port}/mcp'); d.locator('button.go').click(); g.wait_for_timeout(700)
    add('Tasks','open'); ok('Not signed in yet' in row('Tasks').inner_text(),'before signing in it does not say it works'); g.screenshot(path=O+'/1.png')
    link=[l for l in open(OPENED).read().split() if 'authorize' in l][-1]; q=urllib.parse.parse_qs(urllib.parse.urlparse(link).query); ok(q['redirect_uri'][0].startswith('http://localhost:'),'comes back to localhost')
    urllib.request.build_opener(urllib.request.ProxyHandler({})).open(q['redirect_uri'][0].replace('localhost','127.0.0.1')+'?code=x&state='+q['state'][0]).read(); g.wait_for_timeout(1200); ok('Works, 2 tools' in row('Tasks').inner_text(),'the open window sees it works by itself')
    add('Shut','closed'); ok('Shut needs a key' in g.inner_text('body'),'turned away: asks for a key'); g.screenshot(path=O+'/2.png'); d=g.locator('dialog').last; d.locator('input').fill('pasted-key'); d.locator('button.go').click(); g.wait_for_timeout(800); ok('Works, 2 tools' in row('Shut').inner_text(),'a pasted key works')
    add('Smoke','broken'); t=row('Smoke').inner_text(); ok('500' in t and 'Try again' in t,'a broken one says what is wrong'); g.wait_for_timeout(300); g.screenshot(path=O+'/3.png')
    row('Gmail').locator('text=Connect').click(); g.wait_for_timeout(300); g.screenshot(path=O+'/4.png'); d=g.locator('dialog').last; d.locator('input').nth(0).fill('nope'); d.locator('input').nth(1).fill('x'); d.locator('button.go').click(); g.wait_for_timeout(300); ok('apps.googleusercontent.com' in d.locator('.err').inner_text(),'a wrong Google key is refused'); g.keyboard.press('Escape')
    raw=open(D+'/config.json').read(); ok('pasted-key' not in raw and '"tok"' not in raw,'keys are not in plain text on disk')
    b.close()
finally: app.terminate()
print('FAILED:',bad)
