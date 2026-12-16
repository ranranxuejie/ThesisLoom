import io, sys, json
sys.stdout = io.TextIOWrapper(sys.stdout.buffer, encoding="utf-8", errors="replace")
from playwright.sync_api import sync_playwright
with sync_playwright() as p:
    b = p.chromium.launch(headless=True, channel="chrome")
    pg = b.new_page(viewport={"width":1440,"height":900})
    errs=[]
    pg.on("console", lambda m: errs.append(m.text) if m.type=="error" else None)
    pg.on("pageerror", lambda e: errs.append(str(e)))
    pg.goto("http://127.0.0.1:1510/", wait_until="networkidle")
    pg.wait_for_timeout(2500)
    pg.screenshot(path=r"D:\2026\ThesisLoom\.kilo\reports\shots-final\14-final-home.png")
    out = {"errs": errs, "project": pg.evaluate("() => document.querySelector('.tsl-crumb-project')?.innerText"),
           "tabs": pg.evaluate("() => [...document.querySelectorAll('.tsl-viewtab')].map(e=>e.innerText.trim())"),
           "status": pg.evaluate("() => document.querySelector('.tsl-statusbar')?.innerText")}
    for name, view in [("论文画布","canvas"), ("写作规范","standards"), ("设置","settings")]:
        pg.get_by_role("tab", name=name).click()
        pg.wait_for_timeout(900)
        pg.screenshot(path=rf"D:\2026\ThesisLoom\.kilo\reports\shots-final\15-{view}.png")
        out[view] = pg.evaluate("() => document.querySelector('.tsl-viewpane')?.innerText.slice(0,160) || ''")
    print(json.dumps(out, ensure_ascii=False, indent=1))
    b.close()
