# Hires bots straight through the API, for tests that aren't about the first run.
def hire(g,ids=range(8)):
    g.evaluate("localStorage.newsSeen='99'") # no news in the way
    g.evaluate("""async ids=>{const {api}=await import('/lib.js'),{CREW}=await import('/crew.js');for(const i of ids){const {name,role,about,avatar}=CREW[i];await api('bot',{set:{name,role,about,avatar}})}await api('config',{set:{ready:true}})}""",list(ids))
    g.reload(); g.wait_for_selector('.tile'); g.wait_for_timeout(300)
