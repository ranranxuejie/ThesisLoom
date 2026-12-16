import io, sys, json
from playwright.sync_api import sync_playwright
sys.stdout = io.TextIOWrapper(sys.stdout.buffer, encoding="utf-8", errors="replace")
errs=[]
with sync_playwright() as p:
    b = p.chromium.launch(headless=True, channel="msedge")
    pg = b.new_page(viewport={"width":1440,"height":900})
    pg.on("console", lambda m: errs.append(f"{m.type}: {m.text}") if m.type=="error" else None)
    pg.on("pageerror", lambda e: errs.append("pageerror: "+str(e)))
    pg.goto("http://127.0.0.1:1510/?preview=1", wait_until="networkidle")
    pg.wait_for_timeout(2000)
    print("foot items:", pg.eval_on_selector_all(".tsl-side-foot-item","els=>els.map(e=>e.textContent.trim())"))
    pg.locator(".tsl-side-quick button", has_text="附件库").first.click()
    pg.wait_for_timeout(1200)
    print("rows:", pg.locator(".tsl-attach-row").count())
    pg.locator(".tsl-attach-name").first.click()
    pg.wait_for_timeout(1200)
    print("detail:", pg.locator(".tsl-attach-detail").count(), "preview:", pg.locator(".tsl-attach-preview").count())
    pg.evaluate("""() => { const dz=document.querySelector('.tsl-drop-zone'); const dt=new DataTransfer(); dt.items.add(new File(['x'],'x.md')); dz.dispatchEvent(new DragEvent('dragenter',{dataTransfer:dt,bubbles:true,cancelable:true})); }""")
    pg.wait_for_timeout(400)
    print("foot after drag:", pg.eval_on_selector_all(".tsl-side-foot-item","els=>els.map(e=>e.textContent.trim())"))
    print("body tail:", pg.evaluate("()=>document.body.innerText.slice(-300)"))
    print("errors:", json.dumps(errs, ensure_ascii=False))
    b.close()
