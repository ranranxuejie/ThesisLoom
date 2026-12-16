import json, sys, io
sys.stdout = io.TextIOWrapper(sys.stdout.buffer, encoding="utf-8", errors="replace")
from playwright.sync_api import sync_playwright

OUT = r"D:\2026\ThesisLoom\.kilo\reports\shots"
URL = "http://127.0.0.1:1510/?preview=1"
R = {}

MODAL_PROBE = """()=>{
  const vis = e => {const s=getComputedStyle(e), r=e.getBoundingClientRect(); return s.display!=='none'&&s.visibility!=='hidden'&&r.width>0&&r.height>0;};
  const dialogs=[...document.querySelectorAll('[role=dialog],dialog,.tsl-modal,.tsl-dialog,[class*=modal],[class*=dialog],[class*=popover],[class*=sheet]')].filter(vis);
  const r=e=>{const q=e.getBoundingClientRect();return {x:Math.round(q.x),y:Math.round(q.y),w:Math.round(q.width),h:Math.round(q.height)}};
  const uniq=[];
  const seen=new Set();
  dialogs.forEach(d=>{ if(seen.has(d))return; seen.add(d); uniq.push({cls:(d.className||'').toString().slice(0,90), box:r(d), text:(d.innerText||'').replace(/\\n/g,' | ').slice(0,2200)}); });
  return {dialogs: uniq.slice(0,6),
    inputs: [...document.querySelectorAll('input,textarea,select')].filter(vis).map(e=>({tag:e.tagName,type:e.type,ph:e.placeholder,val:(e.value||'').slice(0,40),label:(e.closest('label')?.innerText||'').trim().slice(0,40),box:r(e)})),
    buttons: [...document.querySelectorAll('button')].filter(vis).map(b=>({t:(b.innerText||'').trim().slice(0,26), ti:b.getAttribute('title'), box:r(b)}))};
}"""

def dump(pg, name, label):
    pg.screenshot(path=OUT + "\\" + name)
    d = pg.evaluate(MODAL_PROBE)
    R[label] = d
    print("\n########", label, "->", name)
    print("DIALOGS:")
    for x in d["dialogs"]:
        print("  box", x["box"], "cls", x["cls"])
        print("  text:", x["text"][:1600])
    print("INPUTS:", json.dumps(d["inputs"], ensure_ascii=False)[:1800])
    print("BTNS:", [(b["t"], b["ti"]) for b in d["buttons"] if b["box"]["y"] > 60][:35])
    # close any modal
    for sel in [".tsl-modal-close", "[aria-label=关闭]", "button:has-text('关闭')", "button:has-text('取消')"]:
        try:
            loc = pg.locator(sel).first
            if loc.count() and loc.is_visible():
                loc.click(timeout=2500); pg.wait_for_timeout(400); break
        except Exception: pass
    pg.keyboard.press("Escape"); pg.wait_for_timeout(400)

with sync_playwright() as p:
    b = p.chromium.launch(headless=True, channel="chrome")
    ctx = b.new_context(viewport={"width":1440,"height":900}, device_scale_factor=1)
    pg = ctx.new_page()
    pg.goto(URL, wait_until="networkidle", timeout=60000)
    pg.wait_for_timeout(2200)

    steps = [
        ("设置-顶栏齿轮", "button[title='模型设置']", "06-settings-modal.png", "settings"),
        ("写作规范-顶栏✎", "button[title='写作规范']", "07-writing-spec.png", "writing_spec"),
        ("规划模型chip", ".tsl-modelpop-trigger", "08-model-popover.png", "model_popover"),
        ("记忆-左rail", "button[title='长期记忆规则']", "09-memory-panel.png", "memory"),
        ("设置-左rail", "button[title='模型与运行时设置']", "10-settings-from-rail.png", "settings_rail"),
        ("命令面板", "button[title^='命令面板']", "11-command-palette.png", "cmd_palette"),
        ("原始素材编辑", "button[title^='打开素材编辑器']", "12-material-editor.png", "material"),
    ]
    for label, sel, fname, key in steps:
        try:
            loc = pg.locator(sel).first
            if loc.count() == 0:
                print("NOT FOUND", sel); continue
            loc.click(timeout=6000)
            pg.wait_for_timeout(1000)
            dump(pg, fname, key)
        except Exception as e:
            print("STEP FAIL", label, str(e)[:160])
            pg.keyboard.press("Escape"); pg.wait_for_timeout(300)

    # console tabs
    for tab, fname, key in [("上下文","13-console-context-tab.png","console_ctx"),("记忆5","14-console-memory-tab.png","console_mem"),("轨迹9","15-console-trace-tab.png","console_trace"),("智能体1","16-console-agent-tab.png","console_agent")]:
        try:
            pg.locator(".tsl-console-tab", has_text=tab).first.click(timeout=5000)
            pg.wait_for_timeout(900)
            pg.screenshot(path=OUT + "\\" + fname)
            t = pg.evaluate("""()=>{const c=document.querySelector('[class*=console-body],[class*=console-panel]'); return c?(c.innerText||'').slice(0,1600):'NONE'}""")
            R[key] = {"text": t, "file": fname}
            print("\n#### CONSOLE", key, "->", fname)
            print(t[:1200])
        except Exception as e:
            print("TAB FAIL", tab, str(e)[:120])

    open(r"D:\2026\ThesisLoom\.kilo\reports\_modals.json","w",encoding="utf-8").write(json.dumps(R,ensure_ascii=False,indent=1))
    b.close()
