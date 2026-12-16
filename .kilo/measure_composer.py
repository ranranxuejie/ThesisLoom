import io, sys, json
sys.stdout = io.TextIOWrapper(sys.stdout.buffer, encoding="utf-8", errors="replace")
from playwright.sync_api import sync_playwright
with sync_playwright() as p:
    b = p.chromium.launch(headless=True, channel="chrome")
    pg = b.new_page(viewport={"width":1440,"height":900})
    pg.goto("http://127.0.0.1:1510/", wait_until="networkidle")
    pg.wait_for_timeout(2500)
    info = pg.evaluate("""() => {
      const q = s => document.querySelector(s);
      const box = e => e ? {h: Math.round(e.getBoundingClientRect().height), w: Math.round(e.getBoundingClientRect().width), styleH: e.style.height, sh: e.scrollHeight, ch: e.clientHeight} : null;
      return {composer: box(q('.tsl-composer')), box: box(q('.tsl-composer-box')), ta: box(q('.tsl-composer-input')),
              chat: box(q('.tsl-chat')), scroll: box(q('.tsl-chat-scroll')), atts: box(q('.tsl-composer-atts')),
              taCS: (()=>{const e=q('.tsl-composer-input'); if(!e) return null; const c=getComputedStyle(e); return {fs:c.fontSize, lh:c.lineHeight, minH:c.minHeight, maxH:c.maxHeight, h:c.height};})()};
    }""")
    print(json.dumps(info, ensure_ascii=False, indent=1))
    b.close()
