import json, sys, io
sys.stdout = io.TextIOWrapper(sys.stdout.buffer, encoding="utf-8", errors="replace")
from playwright.sync_api import sync_playwright

OUT = r"D:\2026\ThesisLoom\.kilo\reports\shots"
URL = "http://127.0.0.1:1510/?preview=1"

with sync_playwright() as p:
    b = p.chromium.launch(headless=True, channel="chrome")
    ctx = b.new_context(viewport={"width": 1440, "height": 900}, device_scale_factor=1)
    pg = ctx.new_page()
    logs = []
    pg.on("console", lambda m: logs.append(f"{m.type}: {m.text}"))
    pg.goto(URL, wait_until="networkidle", timeout=60000)
    pg.wait_for_timeout(2500)
    pg.screenshot(path=OUT + r"\01-first-screen-preview.png")
    print("TITLE:", pg.title())
    info = pg.evaluate("""() => {
      const out = {};
      out.bodyText = document.body.innerText.slice(0, 6000);
      const bb = e => { const r = e.getBoundingClientRect(); return {x:Math.round(r.x),y:Math.round(r.y),w:Math.round(r.width),h:Math.round(r.height)}; };
      out.buttons = [...document.querySelectorAll('button')].map((b,i)=>({
        i, text: (b.innerText||'').trim().slice(0,40), aria: b.getAttribute('aria-label'),
        title: b.getAttribute('title'), cls: (b.className||'').toString().slice(0,90), box: bb(b)
      }));
      out.inputs = [...document.querySelectorAll('input,textarea,select')].map((e,i)=>({
        i, tag:e.tagName, type:e.type, ph:e.placeholder, aria:e.getAttribute('aria-label'), box:bb(e)
      }));
      out.regions = [...document.querySelectorAll('header,nav,aside,main,section[class],[class*=panel],[class*=sidebar],[class*=bar]')].slice(0,80).map(e=>({
        tag:e.tagName, id:e.id, cls:(e.className||'').toString().slice(0,100), box:bb(e), txt:(e.innerText||'').trim().slice(0,60)
      }));
      out.rootChildren = [...document.body.children].map(e=>({tag:e.tagName,id:e.id,cls:(e.className||'').toString().slice(0,150)}));
      return out;
    }""")
    open(r"D:\2026\ThesisLoom\.kilo\reports\_recon1.json","w",encoding="utf-8").write(json.dumps(info, ensure_ascii=False, indent=1))
    open(r"D:\2026\ThesisLoom\.kilo\reports\_recon1_console.txt","w",encoding="utf-8").write("\n".join(logs))
    print("BODYTEXT>>>")
    print(info["bodyText"])
    print("<<<")
    print("BUTTONS:", len(info["buttons"]), "INPUTS:", len(info["inputs"]), "REGIONS:", len(info["regions"]))
    b.close()
