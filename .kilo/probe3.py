import io, sys, json
sys.stdout = io.TextIOWrapper(sys.stdout.buffer, encoding="utf-8", errors="replace")
from playwright.sync_api import sync_playwright
with sync_playwright() as p:
    b = p.chromium.launch(headless=True, channel="chrome")
    pg = b.new_page(viewport={"width":1440,"height":900})
    pg.goto("http://127.0.0.1:1510/", wait_until="networkidle")
    pg.wait_for_timeout(2500)
    info = pg.evaluate("""() => {
      const c = document.querySelector('.tsl-composer');
      return {composerHTML: c ? c.innerHTML.slice(0, 2500) : null,
              atts: [...document.querySelectorAll('[class*=attach],[class*=att-],[class*=upload]')].slice(0,20).map(e=>({tag:e.tagName, cls:(e.className||'').toString().slice(0,60), txt:(e.innerText||'').trim().slice(0,30)}))};
    }""")
    print(json.dumps(info, ensure_ascii=False, indent=1)[:4000])
    b.close()
