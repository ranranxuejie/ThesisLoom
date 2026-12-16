import io, sys, json, os
from playwright.sync_api import sync_playwright
sys.stdout = io.TextIOWrapper(sys.stdout.buffer, encoding="utf-8", errors="replace")
out={}
tmp = r"D:\2026\ThesisLoom\.kilo\reports\shots-v33\upload_probe2.md"
with open(tmp,"w",encoding="utf-8") as f: f.write("# 上传探针 2\n\n验证 ＋ 按钮与 chips 的测试文本。\n")
with sync_playwright() as p:
    b = p.chromium.launch(headless=True, channel="msedge")
    pg = b.new_page(viewport={"width":1440,"height":900})
    errs=[]
    pg.on("console", lambda m: errs.append(f"{m.type}: {m.text}") if m.type in ("error","warning") else None)
    pg.on("pageerror", lambda e: errs.append("pageerror: "+str(e)))
    pg.goto("http://127.0.0.1:1510/", wait_until="networkidle")
    pg.wait_for_timeout(2500)
    out["plus"] = pg.locator(".tsl-composer-plus").count()
    pg.set_input_files(".tsl-composer-bar input[type=file]", tmp)
    for _ in range(40):
        pg.wait_for_timeout(500)
        if pg.locator(".tsl-upload-chip.is-uploading").count() == 0: break
    pg.wait_for_timeout(800)
    out["chips"] = pg.eval_on_selector_all(".tsl-upload-chip","els=>els.map(e=>({t:e.textContent.trim(),c:e.className}))")
    pg.screenshot(path=r"D:\2026\ThesisLoom\.kilo\reports\shots-v33\14-composer-plus-chip.png")
    # 清理
    out["cleaned"] = pg.evaluate("""async () => {
      const project = document.querySelector('.tsl-crumb-project')?.textContent.trim() || '';
      const list = await (await fetch('http://127.0.0.1:18765/api/v4/attachments?project=' + encodeURIComponent(project))).json();
      const hit = (list.attachments || []).filter(a => a.name === 'upload_probe2.md');
      for (const a of hit) await fetch('http://127.0.0.1:18765/api/v4/attachments/delete', {method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({project,attachment_id:a.id})});
      return hit.length;
    }""")
    out["errors"]=errs
    b.close()
print(json.dumps(out, ensure_ascii=False))
