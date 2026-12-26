# Draws the README's pictures with the app's own hill and crew: python3 banners.py /tmp/hench. No snow, they stay up all year. Also the window of Hench.dmg, into mac/.
import subprocess,os,re,shutil,sys,threading
from playwright.sync_api import sync_playwright
BIN=sys.argv[1]; OUT=os.path.join(os.path.dirname(os.path.abspath(__file__)),'../../docs'); D='/tmp/hench-banners'; shutil.rmtree(D,ignore_errors=True)
STRIPS={'get':([4],"I checked. It's tiny."),'computers':([0,2],'One computer is plenty. More is also fine.'),'work':([1,5,3],'You say it once. We argue about who does it.'),
 'ask':([7],"I won't buy the boat without asking."),'keep':([6],'What you teach us stays with you.'),'build':([2],"Read it before you touch it. I'll know.")}
app=subprocess.Popen([BIN],env={**os.environ,'HENCH_DATA':D,'HOME':D+'-h'},stdout=subprocess.PIPE,text=True); url=re.search(r'http\S+',app.stdout.readline()).group(); threading.Thread(target=lambda:list(app.stdout),daemon=True).start()
JS="""async ([who,text,big,light])=>{ const {hill}=await import('/scene.js'),{avatar,move}=await import('/avatar.js'),{CREW}=await import('/crew.js'); document.documentElement.className=light?'light':''; document.body.replaceChildren(); document.body.style.cssText='display:block;margin:0;background:none';
 const e=document.createElement('div'); e.id='b'; e.style.cssText=`position:relative;width:1200px;height:${big?360:140}px;overflow:hidden;border-radius:18px;display:flex;align-items:flex-end;justify-content:${big?'center':'flex-start'};gap:${big?14:4}px;padding:0 ${big?0:44}px ${big?34:24}px;box-sizing:border-box`;
 for(const i of who){const a=avatar(CREW[i].avatar); a.style.cssText=`width:${big?112:92}px;height:${big?112:92}px;flex:none`; e.append(a)}
 const t=document.createElement('p'); t.textContent=text; t.style.cssText=big?`position:absolute;left:96px;top:46px;font:800 104px/1 Name;letter-spacing:-.02em;color:${light?'#14161a':'#fff'}`:`margin:0 0 26px 20px;padding:11px 20px 12px;border-radius:18px;font:600 23px/1.3 Read;background:${light?'#fff':'#26282c'};color:${light?'#1c1e22':'#f1f1ef'}`; e.append(t); document.body.append(e); hill(e,big?44:32);
 if(big){const s=document.createElement('p'); s.textContent='A crew of little bots that gets on with it.'; s.style.cssText=`position:absolute;left:100px;top:158px;font:600 26px/1.3 Read;color:${light?'#33506b':'#c2cbea'}`; e.append(s)}
 await document.fonts.ready; await new Promise(r=>setTimeout(r,700)) }"""
# The window of Hench.dmg, for mac/dmg.py. 1.5 times too big here, so the hill's pixels come out two points wide.
DMG="""async ()=>{ const {hill}=await import('/scene.js'),{avatar}=await import('/avatar.js'),{CREW}=await import('/crew.js'),U=3,W=330,H=230,G=134; document.documentElement.className=''; document.body.replaceChildren(); document.body.style.cssText='display:block;margin:0';
 const e=document.createElement('div'); e.id='b'; e.style.cssText=`position:relative;width:${W*U}px;height:${H*U}px;overflow:hidden`; document.body.append(e); hill(e,(H-G)*U);
 const c=document.createElement('canvas'); c.width=W; c.height=H; c.style.cssText=`position:absolute;inset:0;width:100%;height:100%;image-rendering:pixelated`; e.append(c); const g=c.getContext('2d'),r=n=>{const x=Math.sin(n*127.1)*43758.5;return x-Math.floor(x)},px=(x,y,w,h,k)=>{g.fillStyle=k;g.fillRect(x,y,w,h)};
 // Finder writes the names in black or in white, so the ground is as far from one as from the other
 const soil='#4a8558'; px(0,G+9,W,H,soil); for(let x=0;x<W;x++){ if(r(x)>.5) px(x,G+8,1,1,soil); if(r(x+50)>.985) px(x-1,G+14+r(x+9)*70|0,3,2,'#417850') }
 // the cabin
 const L=203,R=287,top=78,log=['#7a4a30','#8d583a'],mid=(L+R)/2;
 for(let y=top;y<G+2;y+=6){ px(L,y,R-L,6,log[(y/6|0)%2]); px(L,y+5,R-L,1,'#573321'); px(L-2,y+1,4,4,'#c08a5a'); px(R-2,y+1,4,4,'#c08a5a') }
 px(mid+24,42,11,24,'#6b6f80'); for(let y=44;y<64;y+=4) px(mid+24,y,11,1,'#565a6b'); [[0,31,7,5],[4,23,8,6],[1,14,10,7]].forEach(([x,y,w,h],n)=>px(mid+26+x,y,w,h,['#c9d4ea','#aebddd','#8fa1cb'][n]));
 for(let i=0;i<=36;i++){ const y=top-i, half=52-i*1.42|0; px(mid-half,y,half*2,1,i%5<4?'#5b2f33':'#47242a') }
 px(mid-53,top,106,2,'#6d3a3e');
 px(mid-33,84,66,G-82,'#4a2a1c'); px(mid-30,87,60,G-85,'#ffcf73'); px(mid-30,87,60,8,'#ffe09a'); px(mid-30,G-5,60,7,'#e09a45'); px(mid-33,G+1,66,2,'#c08a5a'); // the open door, warm inside
 // the way in
 const ay=G+17; for(let x=122;x<200;x+=8) px(x,ay,5,2,'#fff'); [0,1,2,3,4].forEach(k=>{px(200+k,ay-4+k,2,2,'#fff');px(200+k,ay+4-k,2,2,'#fff')});
 const text=(t,y,size,wt,col)=>{const q=document.createElement('p'); q.textContent=t; q.style.cssText=`position:absolute;margin:0;left:54px;top:${y}px;font:${wt} ${size}px/1 ${size>40?'Name':'Read'};letter-spacing:${size>40?'-.015em':0};color:${col}`; e.append(q)};
 text('Let us in?',50,58,800,'#fff'); text('Drag Hench into Applications.',120,25,600,'#cfdcf7');
 // Guv is on the app's own icon, the rest wait outside
 for(const [i,x,y,p] of [[3,19,G+2,{gx:1,mouth:'small',h:-1}],[5,46,G+2,{L:'high',R:'high',mouth:'open',eye:'happy'}],[1,130,G+2,{gx:1,R:'mid',mouth:'small'}],[2,156,G+2,{gx:1,mouth:'o',L:'up',R:'up'}],[4,183,G+2,{gx:1,R:'high',mouth:'open'}],[6,311,G+2,{gx:-1,mouth:'small'}],[7,245,43,{eye:'happy',mouth:'open',L:'up',R:'high'}]]){ const a=avatar(CREW[i].avatar); a.pet.pose=()=>p; a.style.cssText=`position:absolute;display:block;left:${(x-12)*U}px;top:${(y-22)*U}px;width:${24*U}px;height:${24*U}px;overflow:visible`; e.append(a); a.pet.shown=''; a.pet.draw(true); await new Promise(r=>requestAnimationFrame(r)); const v=a.querySelector('canvas'); v.style.cssText=`position:absolute;left:0;top:0;transform:none;margin:0;width:${24*U}px;height:${24*U}px;image-rendering:pixelated` }
 await document.fonts.ready; await new Promise(r=>setTimeout(r,500)) }"""
try:
  with sync_playwright() as p:
    b=p.chromium.launch(); g=b.new_context(viewport={'width':1300,'height':500},device_scale_factor=2).new_page(); g.add_init_script("{const D=Date;window.Date=class extends D{constructor(...a){a.length?super(...a):super(2026,5,15,12)}static now(){return D.now()}}}"); g.goto(url); g.wait_for_selector('.start')
    for mode in ('dark','light'):
      for name,(who,text) in {'hench':(range(8),'hench'),**STRIPS}.items():
        g.evaluate(JS,[list(who),text,name=='hench',mode=='light']); g.locator('#b').screenshot(path=f'{OUT}/{name}-{mode}.png',omit_background=True)
    for scale,at in ((2/3,''),(4/3,'@2x')):
      g=b.new_context(viewport={'width':1000,'height':700},device_scale_factor=scale).new_page(); g.add_init_script("{const D=Date;window.Date=class extends D{constructor(...a){a.length?super(...a):super(2026,5,15,12)}static now(){return D.now()}}}"); g.goto(url); g.wait_for_selector('.start'); g.evaluate(DMG); g.locator('#b').screenshot(path=f'{OUT}/../mac/dmg{at}.png')
  import glob
  from PIL import Image
  for f in glob.glob(OUT+'/*-dark.png')+glob.glob(OUT+'/*-light.png'): Image.open(f).convert('RGBA').quantize(200,method=Image.FASTOCTREE,dither=Image.NONE).save(f,optimize=True)
finally: app.terminate()
