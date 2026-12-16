import json, sys, io
sys.stdout = io.TextIOWrapper(sys.stdout.buffer, encoding="utf-8", errors="replace")
from playwright.sync_api import sync_playwright

OUT = r"D:\2026\ThesisLoom\.kilo\reports\shots"

def contrast(pg, sels):
    return pg.evaluate("""(sels)=>{
      const lum = c => { const m=c.match(/\\d+/g).map(Number); const f=v=>{v/=255; return v<=0.03928?v/12.92:Math.pow((v+0.055)/1.055,2.4)}; return 0.2126*f(m[0])+0.7152*f(m[1])+0.0722*f(m[2])};
      const bgOf = e => { let n=e; while(n){ const b=getComputedStyle(n).backgroundColor; if(b&&b!=='rgba(0, 0, 0, 0)'&&b!=='transparent') return b; n=n.parentElement;} return 'rgb(255,255,255)'; };
      return sels.map(s=>{ const e=document.querySelector(s); if(!e) return {sel:s, missing:true};
        const st=getComputedStyle(e); const fg=st.color, bg=bgOf(e);
        const L1=lum(fg), L2=lum(bg); const cr=(Math.max(L1,L2)+0.05)/(Math.min(L1,L2)+0.05);
        return {sel:s, text:(e.innerText||'').trim().slice(0,22), fs:st.fontSize, fg, bg, contrast:+cr.toFixed(2)};
      });
    }""", sels)

with sync_playwright() as p:
    b = p.chromium.launch(headless=True, channel="chrome")
    ctx = b.new_context(viewport={"width":1440,"height":900}, device_scale_factor=1)
    pg = ctx.new_page()

    # ---- real app (no preview)
    pg.goto("http://127.0.0.1:1510/", wait_until="networkidle", timeout=60000)
    pg.wait_for_timeout(2500)
    pg.screenshot(path=OUT + r"\20-real-app-home.png")
    print("=== REAL APP ===")
    print("title:", pg.title(), "| url:", pg.url)
    print(pg.locator("body").inner_text()[:1500])

    # ---- back to preview for contrast + counts
    pg.goto("http://127.0.0.1:1510/?preview=1", wait_until="networkidle", timeout=60000)
    pg.wait_for_timeout(2200)
    c = contrast(pg, [".tsl-statusbar", ".tsl-asset-value", ".tsl-rail-btn", ".tsl-console-tab", ".tsl-viewtab", ".tsl-chip.mono", ".tsl-kbd", ".tsl-side-mini", "textarea", ".tsl-chat-msg"])
    print("\n=== CONTRAST ===")
    for x in c: print(" ", x)

    counts = pg.evaluate("""()=>{
      const vis = e => {const r=e.getBoundingClientRect(), s=getComputedStyle(e); return r.width>0&&r.height>0&&s.visibility!=='hidden'&&s.display!=='none'};
      const all = [...document.querySelectorAll('button,a,[role=button],select,input,textarea')].filter(vis);
      const chips = [...document.querySelectorAll('.tsl-chip')].filter(vis);
      const badges = [...document.querySelectorAll('[class*=badge],[class*=pill],[class*=tag],[class*=dot]')].filter(vis);
      const tabbars = [...document.querySelectorAll('.tsl-viewtab,.tsl-console-tab,.tsl-rail-btn')].filter(vis);
      const statusItems = document.querySelector('.tsl-statusbar') ? document.querySelector('.tsl-statusbar').children.length : 0;
      const projStats = document.querySelectorAll('.tsl-asset').length;
      return {interactiveVisible: all.length, chips: chips.length, chipTexts: chips.map(c=>(c.innerText||'').trim().slice(0,20)).slice(0,30), badges: badges.length, tabItems: tabbars.length, statusItems, projStats,
              unlabeledIconButtons: all.filter(e=>e.tagName==='BUTTON' && !(e.innerText||'').trim().replace(/[^\\p{L}\\p{N}]/gu,'') && !e.getAttribute('aria-label')).length};
    }""")
    print("\n=== ATTENTION COUNT ===", json.dumps(counts, ensure_ascii=False))
    b.close()
