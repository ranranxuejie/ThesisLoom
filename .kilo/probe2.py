import io, sys, json
sys.stdout = io.TextIOWrapper(sys.stdout.buffer, encoding="utf-8", errors="replace")
from playwright.sync_api import sync_playwright
with sync_playwright() as p:
    b = p.chromium.launch(headless=True, channel="chrome")
    pg = b.new_page(viewport={"width":1440,"height":900})
    pg.goto("http://127.0.0.1:1510/", wait_until="networkidle")
    pg.wait_for_timeout(2500)
    info = pg.evaluate("""() => ({
      quick: [...document.querySelectorAll('.tsl-side-quick button')].map(b => b.innerText.trim()),
      bar: [...document.querySelectorAll('.tsl-composer-bar > *')].map(e => ({tag:e.tagName, cls:(e.className||'').toString(), txt:(e.innerText||'').trim().slice(0,20)})),
      composerH: Math.round(document.querySelector('.tsl-composer-input').getBoundingClientRect().height),
      boxH: Math.round(document.querySelector('.tsl-composer-box').getBoundingClientRect().height),
      consoleTabs: [...document.querySelectorAll('.tsl-console-tab')].map(e=>e.innerText.trim()),
      err: window.__err || null
    })""")
    print(json.dumps(info, ensure_ascii=False, indent=1))
    b.close()
