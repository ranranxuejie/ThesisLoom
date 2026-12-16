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

    # A. composer closeup
    pg.locator("textarea").first.click()
    pg.wait_for_timeout(300)
    pg.screenshot(path=OUT + r"\16-composer-closeup.png", clip={"x":300,"y":600,"width":830,"height":280})

    # B. list every element inside composer bar area (y 610..870, x 300..1120) that looks interactive
    comp = pg.evaluate("""()=>{
      const r=e=>{const q=e.getBoundingClientRect();return {x:Math.round(q.x),y:Math.round(q.y),w:Math.round(q.width),h:Math.round(q.height)}};
      const inArea=e=>{const q=e.getBoundingClientRect();return q.y>600&&q.y<880&&q.x>290&&q.x<1130&&q.width>0};
      return [...document.querySelectorAll('*')].filter(e=>inArea(e)&&e.children.length===0).map(e=>({tag:e.tagName, cls:(e.className||'').toString().slice(0,60), txt:(e.innerText||'').trim().slice(0,40), title:e.getAttribute('title'), role:e.getAttribute('role'), cursor:getComputedStyle(e).cursor, box:r(e)}));
    }""")
    print("COMPOSER AREA LEAVES:")
    for x in comp:
        if x["txt"] or x["title"]: print("  ", x)

    # C. drag & drop a fake PDF onto the composer
    before_html = pg.evaluate("()=>document.body.innerHTML.length")
    before_txt = pg.locator("body").inner_text()
    res = pg.evaluate("""()=>{
      const dt = new DataTransfer();
      const f = new File([new Uint8Array([37,80,68,70])], 'reference-paper.pdf', {type:'application/pdf'});
      dt.items.add(f);
      const targets = [document.querySelector('textarea'), document.querySelector('main')||document.body, document.body];
      const log = [];
      for (const t of targets) {
        if (!t) continue;
        for (const type of ['dragenter','dragover','drop']) {
          const ev = new DragEvent(type, {bubbles:true, cancelable:true, dataTransfer:dt});
          const ok = t.dispatchEvent(ev);
          log.push(type+':'+(ok?'defaultNotPrevented':'prevented'));
        }
      }
      return {log, overlayCount: document.querySelectorAll('[class*=drop],[class*=dragover],[class*=upload]').length};
    }""")
    pg.wait_for_timeout(900)
    pg.screenshot(path=OUT + r"\17-after-dragdrop-pdf.png")
    after_html = pg.evaluate("()=>document.body.innerHTML.length")
    after_txt = pg.locator("body").inner_text()
    print("\nDRAG EVENTS:", json.dumps(res, ensure_ascii=False))
    print("HTML len before/after:", before_html, after_html, "text changed:", before_txt != after_txt)

    # D. check for any file-input / upload code paths referenced in DOM attributes
    print("\nDROP HANDLERS / upload refs:", pg.evaluate("""()=>{
      const out=[];
      [...document.querySelectorAll('*')].forEach(e=>{
        for (const a of e.attributes||[]) if (/drop|upload|attach|file/i.test(a.name+a.value)) out.push(e.tagName+'.'+(e.className||'')+'@'+a.name+'='+a.value.slice(0,40));
      });
      return out.slice(0,20);
    }"""))

    # E. is there any font-size / appearance control anywhere? search all visible text
    txt = pg.locator("body").inner_text()
    for kw in ["字号","字体","font","外观","主题","缩放","zoom","temperature","温度","并发","重试次数","上下文预算","预算","token 上限","最大 token"]:
        print(f"  KW {kw!r} in page text:", kw in txt)

    # F. hover top-bar icons to check tooltip-only discoverability (title attr) + screenshot
    pg.locator("button[title='写作规范']").hover()
    pg.wait_for_timeout(1500)
    pg.screenshot(path=OUT + r"\18-hover-topbar-icons.png", clip={"x":1000,"y":0,"width":440,"height":60})
    pg.locator("button[title='切换深色']").hover(); pg.wait_for_timeout(1200)
    pg.screenshot(path=OUT + r"\19-hover-theme-icon.png", clip={"x":1000,"y":0,"width":440,"height":60})
    b.close()
