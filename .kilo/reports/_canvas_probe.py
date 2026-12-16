import json, sys, io
sys.stdout = io.TextIOWrapper(sys.stdout.buffer, encoding="utf-8", errors="replace")
from playwright.sync_api import sync_playwright

OUT = r"D:\2026\ThesisLoom\.kilo\reports\shots"
URL = "http://127.0.0.1:1510/?preview=1"

with sync_playwright() as p:
    b = p.chromium.launch(headless=True, channel="chrome")
    ctx = b.new_context(viewport={"width":1440,"height":900}, device_scale_factor=1)
    pg = ctx.new_page()
    pg.goto(URL, wait_until="networkidle", timeout=60000)
    pg.wait_for_timeout(2200)

    # go to canvas
    pg.locator(".tsl-viewtab", has_text="论文画布").first.click()
    pg.wait_for_timeout(900)

    # 1. chapter strip geometry / overflow
    strip = pg.evaluate("""()=>{
      const btns=[...document.querySelectorAll('button')].filter(b=>/^(Abstract|\\d\\. )/.test((b.innerText||'').trim()));
      const cont = btns[0] ? btns[0].parentElement : null;
      const r = e => {const q=e.getBoundingClientRect();return {x:Math.round(q.x),y:Math.round(q.y),w:Math.round(q.width),h:Math.round(q.height),right:Math.round(q.right)}};
      return {
        chapterButtons: btns.map(b=>({t:(b.innerText||'').replace(/\\n/g,' '), ti:b.getAttribute('title'), box:r(b), visibleInViewport: b.getBoundingClientRect().right <= 1440})),
        container: cont ? {cls:(cont.className||'').toString(), box:r(cont), scrollW:cont.scrollWidth, clientW:cont.clientWidth, overflowX:getComputedStyle(cont).overflowX} : null,
        expandControls: [...document.querySelectorAll('*')].filter(e=>/expand|collapse|tree|outline|toc|fold/i.test((e.className||'').toString())).length,
        editor: (()=>{const t=document.querySelector('textarea,[contenteditable]'); return t?{tag:t.tagName, cls:(t.className||'').toString().slice(0,80), fs:getComputedStyle(t).fontSize, value:(t.value||t.innerText||'').slice(0,120), box:r(t)}:null})()
      };
    }""")
    print("CHAPTER STRIP:", json.dumps(strip, ensure_ascii=False, indent=1))

    # 2. click each chapter, record editor content + screenshot two of them
    names = ["Abstract", "1. Introduction", "2. Related Work", "3. Method", "4. Experiments", "6. Conclusion"]
    results = []
    for i, nm in enumerate(names):
        try:
            pg.locator(".tsl-canvas-ch", has_text=nm).first.click(timeout=5000)
        except Exception:
            try:
                pg.locator("button", has_text=nm).first.click(timeout=5000)
            except Exception as e:
                results.append({"chapter": nm, "error": str(e)[:100]}); continue
        pg.wait_for_timeout(700)
        d = pg.evaluate("""()=>{
          const t=document.querySelector('textarea,[contenteditable]');
          const h=[...document.querySelectorAll('h1,h2,h3,[class*=canvas-head],[class*=canvas-title]')].map(e=>(e.innerText||'').trim().slice(0,50)).filter(Boolean);
          return {editorVal:(t?(t.value||t.innerText||''):'NO-EDITOR').slice(0,200), heads:h.slice(0,6),
                  chars: t?(t.value||t.innerText||'').length:0};
        }""")
        d["chapter"] = nm
        results.append(d)
        if nm in ("3. Method", "6. Conclusion"):
            pg.screenshot(path=OUT + f"\\03-canvas-chapter-{nm.split(' ')[0].replace('.','')}.png")
    print("CHAPTER CLICKS:")
    for r in results: print(" ", json.dumps(r, ensure_ascii=False)[:300])
    open(r"D:\2026\ThesisLoom\.kilo\reports\_canvas.json","w",encoding="utf-8").write(json.dumps({"strip":strip,"clicks":results},ensure_ascii=False,indent=1))

    # 3. context indicator: is it clickable / is there a progress bar?
    ctxprobe = pg.evaluate("""()=>{
      const all=[...document.querySelectorAll('*')];
      const hits=all.filter(e=>/14\\.9k|98\\.3k|15%/.test((e.innerText||'')) && e.children.length<=1);
      const r=e=>{const q=e.getBoundingClientRect();return {x:Math.round(q.x),y:Math.round(q.y),w:Math.round(q.width),h:Math.round(q.height)}};
      return hits.map(e=>({tag:e.tagName, cls:(e.className||'').toString().slice(0,90), txt:(e.innerText||'').replace(/\\n/g,'|').slice(0,60), cursor:getComputedStyle(e).cursor, role:e.getAttribute('role'), title:e.getAttribute('title'), box:r(e), clickable: !!e.onclick || e.tagName==='BUTTON'}));
    }""")
    print("CONTEXT INDICATORS:", json.dumps(ctxprobe, ensure_ascii=False, indent=1)[:2500])

    # try clicking the status bar context text, see if anything opens
    before = pg.locator("body").inner_text()
    try:
        pg.locator(".tsl-statusbar").first.click(position={"x":300,"y":10}, timeout=4000)
    except Exception as e:
        print("statusbar click err", str(e)[:80])
    pg.wait_for_timeout(800)
    after = pg.locator("body").inner_text()
    print("STATUSBAR CLICK changed:", before != after)
    pg.screenshot(path=OUT + r"\04-statusbar-context-click.png")

    # left column 上下文 asset click
    try:
        pg.locator(".tsl-asset", has_text="上下文").first.click(timeout=4000)
        pg.wait_for_timeout(900)
        pg.screenshot(path=OUT + r"\05-leftctx-asset-click.png")
        print("left ctx asset clicked ok")
    except Exception as e:
        print("left ctx asset err", str(e)[:100])
    b.close()
