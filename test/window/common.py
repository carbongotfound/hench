# Hires bots straight through the API, for tests that aren't about the first run.
def hire(g,ids=range(8)):
    g.evaluate("localStorage.newsSeen='99'") # no news in the way
    g.evaluate("""async ids=>{const {api}=await import('/lib.js'),{CREW}=await import('/crew.js');for(const i of ids){const {name,role,about,avatar}=CREW[i];await api('bot',{set:{name,role,about,avatar}})}await api('config',{set:{ready:true}})}""",list(ids))
    g.reload(); g.wait_for_selector('.tile'); g.wait_for_timeout(300)
# Every bot on the page that something cuts off, at any point of its 24 by 24 grid that a move can reach. Scrolled away doesn't count.
SLICED="""()=>[...document.querySelectorAll('.av canvas')].flatMap(c=>{const q=c.getBoundingClientRect(),u=q.width/24,a=c.parentElement.getBoundingClientRect(),d={left:q.left,right:q.right,top:q.top+u,bottom:q.bottom-u};if(!a.width)return [];const cuts=[]
 for(let e=c.parentElement;e&&e!==document.documentElement;e=e.parentElement){const s=getComputedStyle(e),r=e.getBoundingClientRect(),x=s.overflowX==='hidden'||s.overflowX==='clip'||s.overflowX!=='visible'&&e.scrollWidth<=e.clientWidth,y=s.overflowY==='hidden'||s.overflowY==='clip'||s.overflowY!=='visible'&&e.scrollHeight<=e.clientHeight
  if(s.overflowX!=='visible'&&(a.right<=r.left||a.left>=r.right)||s.overflowY!=='visible'&&(a.bottom<=r.top||a.top>=r.bottom))return []
  const by=Math.max(x?r.left-d.left:0,x?d.right-r.right:0,y?r.top-d.top:0,y?d.bottom-r.bottom:0);if(by>.6)cuts.push(`${c.parentElement.className} in ${e.className||e.tagName}: ${by.toFixed(1)}px`)}
 return cuts})"""
