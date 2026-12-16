import sys
sys.stdout.reconfigure(encoding="utf-8", errors="replace")
from playwright.sync_api import sync_playwright
OUT=r"D:\2026\ThesisLoom\.wt2"; BASE="http://127.0.0.1:1510"
with sync_playwright() as p:
    b=p.chromium.launch(channel="msedge", headless=True)
    ctx=b.new_context(viewport={"width":1680,"height":1050})
    ctx.route("**/fonts.googleapis.com/**", lambda r: r.abort())
    ctx.route("**/fonts.gstatic.com/**", lambda r: r.abort())
    pg=ctx.new_page(); errs=[]
    pg.on("pageerror", lambda e: errs.append(str(e)))
    pg.on("console", lambda m: errs.append("console:"+m.text) if m.type=="error" else None)
    pg.goto(BASE+"/", wait_until="domcontentloaded", timeout=45000)
    pg.wait_for_selector(".tsl-app", timeout=30000); pg.wait_for_timeout(2500)
    print("project:", pg.locator(".tsl-crumb-project").inner_text())
    pg.screenshot(path=f"{OUT}\\01-chat.png", timeout=20000)
    # 画布（文档树）
    pg.locator(".tsl-viewtabs button", has_text="论文画布").first.click(); pg.wait_for_timeout(900)
    pg.screenshot(path=f"{OUT}\\02-canvas.png", timeout=20000)
    print("canvas blocks:", pg.locator("[class*=tsl-doc], [class*=tsl-block]").count())
    # 写作规范
    pg.locator(".tsl-viewtabs button", has_text="写作规范").first.click(); pg.wait_for_timeout(900)
    pg.screenshot(path=f"{OUT}\\03-standards.png", timeout=20000)
    # 设置
    pg.locator(".tsl-viewtabs button", has_text="设置").first.click(); pg.wait_for_timeout(900)
    pg.screenshot(path=f"{OUT}\\04-settings.png", timeout=20000)
    # 附件库（从左栏入口）
    try:
        pg.locator("button", has_text="附件库").first.click(); pg.wait_for_timeout(1000)
        pg.screenshot(path=f"{OUT}\\05-attachments.png", timeout=20000)
        print("attachments view ok")
    except Exception as e:
        print("attachments entry skip:", str(e)[:100])
    print("errors:", errs[:6])
    b.close()
