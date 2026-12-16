import json, sys, io
sys.stdout = io.TextIOWrapper(sys.stdout.buffer, encoding="utf-8", errors="replace")
from playwright.sync_api import sync_playwright

OUT = r"D:\2026\ThesisLoom\.kilo\reports\shots"
URL = "http://127.0.0.1:1510/?preview=1"
res = {}

def snap(pg, name, full=False):
    pg.screenshot(path=OUT + "\\" + name, full_page=full)

def txt(pg, sel=None):
    return pg.evaluate("""(sel)=>{
      const e = sel ? document.querySelector(sel) : document.querySelector('main') || document.body;
      return e ? (e.innerText||'').slice(0,3000) : 'NONE';
    }""", sel)

def btns(pg):
    return pg.evaluate("""()=>[...document.querySelectorAll('button')].map(b=>({t:(b.innerText||'').trim().slice(0,30), ti:b.getAttribute('title'), box:(r=>({x:Math.round(r.x),y:Math.round(r.y),w:Math.round(r.width),h:Math.round(r.height)}))(b.getBoundingClientRect())})).filter(b=>b.box.w>0)""")

with sync_playwright() as p:
    b = p.chromium.launch(headless=True, channel="chrome")
    ctx = b.new_context(viewport={"width":1440,"height":900}, device_scale_factor=1)
    pg = ctx.new_page()
    pg.goto(URL, wait_until="networkidle", timeout=60000)
    pg.wait_for_timeout(2200)

    # ---- main center pane text (chat) already captured. Now each view tab.
    tabs = [("论文画布1 Diff", "canvas"), ("证据图谱", "evidence"), ("审稿", "review"), ("导出", "export")]
    for label, key in tabs:
        try:
            pg.get_by_role("button", name=label, exact=False).first.click(timeout=8000)
        except Exception as e:
            try:
                pg.locator(".tsl-viewtab", has_text=label.split("1")[0]).first.click(timeout=8000)
            except Exception as e2:
                print("CLICK FAIL", key, str(e)[:120], str(e2)[:120]); continue
        pg.wait_for_timeout(1200)
        snap(pg, f"02-view-{key}.png")
        res[key] = {"text": txt(pg), "buttons": btns(pg)}
        print("=== VIEW", key, "===")
        print(res[key]["text"][:1400])
        print("-- buttons:", [ (x["t"], x["ti"]) for x in res[key]["buttons"] if x["box"]["y"]>90 and x["box"]["y"]<870 and 300<x["box"]["x"]<1130 ][:40])
        print()

    open(r"D:\2026\ThesisLoom\.kilo\reports\_views.json","w",encoding="utf-8").write(json.dumps(res,ensure_ascii=False,indent=1))
    b.close()
