import io, sys, json
from playwright.sync_api import sync_playwright
sys.stdout = io.TextIOWrapper(sys.stdout.buffer, encoding="utf-8", errors="replace")
out={}
with sync_playwright() as p:
    b = p.chromium.launch(headless=True, channel="msedge")
    pg = b.new_page(viewport={"width":1440,"height":900})
    errs=[]
    pg.on("console", lambda m: errs.append(f"{m.type}: {m.text}") if m.type in ("error","warning") else None)
    pg.on("pageerror", lambda e: errs.append("pageerror: "+str(e)))
    pg.goto("http://127.0.0.1:1510/?preview=1", wait_until="networkidle")
    pg.wait_for_timeout(2000)
    pg.locator(".tsl-side-quick button", has_text="附件库").first.click()
    pg.wait_for_timeout(1200)
    out["rows"] = pg.locator(".tsl-attach-row").count()
    out["row_height"] = pg.evaluate("() => { const r=document.querySelector('.tsl-attach-row'); return r? Math.round(r.getBoundingClientRect().height):0 }")
    out["name_width"] = pg.evaluate("() => { const n=document.querySelector('.tsl-attach-filename'); return n? Math.round(n.getBoundingClientRect().width):0 }")
    pg.screenshot(path=r"D:\2026\ThesisLoom\.kilo\reports\shots-v33\13-attachments-row.png")
    out["errors"]=errs
    b.close()
print(json.dumps(out, ensure_ascii=False))
