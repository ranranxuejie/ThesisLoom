import json, sys, io
sys.stdout = io.TextIOWrapper(sys.stdout.buffer, encoding="utf-8", errors="replace")
from playwright.sync_api import sync_playwright

OUT = r"D:\2026\ThesisLoom\.kilo\reports\shots"
URL = "http://127.0.0.1:1510/?preview=1"

PROBE = """() => {
  const out = {};
  const cs = e => { const s = getComputedStyle(e); return {fs: s.fontSize, fw: s.fontWeight, lh: s.lineHeight, color: s.color, ff: s.fontFamily.split(',')[0]}; };
  const pick = (sel, label) => { const e = document.querySelector(sel); return e ? {label, sel, ...cs(e), text:(e.innerText||'').trim().slice(0,40)} : {label, sel, missing:true}; };
  out.samples = [
    pick('.tsl-chat-msg', '主对话正文容器?'),
    pick('.tsl-asset', '左栏资产行'),
    pick('.tsl-side-projbtn', '左栏项目名'),
    pick('.tsl-viewtab', '视图标签'),
    pick('.tsl-console-tab', '右栏标签'),
    pick('.tsl-rail-btn', '左图标栏'),
    pick('.tsl-btn.primary', '主按钮'),
    pick('.tsl-chip', 'chip'),
    pick('textarea', '输入框'),
    pick('footer, .tsl-statusbar, [class*=status]', '状态栏?'),
  ];
  // scan all text nodes with font sizes, grouped
  const buckets = {};
  const walk = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
  let n;
  while ((n = walk.nextNode())) {
    const t = n.textContent.trim();
    if (!t) continue;
    const el = n.parentElement;
    if (!el) continue;
    const s = getComputedStyle(el);
    if (s.display === 'none' || s.visibility === 'hidden' || parseFloat(s.opacity) === 0) continue;
    const r = el.getBoundingClientRect();
    if (r.width === 0 || r.height === 0) continue;
    const key = s.fontSize;
    buckets[key] = buckets[key] || {count:0, samples:[], colors:{}};
    buckets[key].count++;
    if (buckets[key].samples.length < 6) buckets[key].samples.push(t.slice(0,26));
    buckets[key].colors[s.color] = (buckets[key].colors[s.color]||0)+1;
  }
  out.fontBuckets = buckets;
  // file input / attachment probes
  out.fileInputs = [...document.querySelectorAll('input[type=file]')].map(e=>({accept:e.accept, multiple:e.multiple, hidden:e.offsetParent===null, cls:e.className}));
  out.attachish = [...document.querySelectorAll('*')].filter(e=>{
    const a=(e.getAttribute('title')||'')+(e.getAttribute('aria-label')||'')+(e.className||'')+(e.id||'');
    return /attach|upload|file|drop|drag|paper|素材|上传|附件|材料|pdf|PDF/i.test(a) && e.children.length<=2 && e.tagName!=='SCRIPT';
  }).slice(0,40).map(e=>({tag:e.tagName, cls:(e.className||'').toString().slice(0,80), title:e.getAttribute('title'), aria:e.getAttribute('aria-label'), txt:(e.innerText||'').trim().slice(0,30), box:(r=>({x:Math.round(r.x),y:Math.round(r.y),w:Math.round(r.width),h:Math.round(r.height)}))(e.getBoundingClientRect())}));
  // context bar / progress elements
  out.progressEls = [...document.querySelectorAll('[role=progressbar],progress,[class*=ctx],[class*=context],[class*=progress]')].slice(0,30).map(e=>({tag:e.tagName, cls:(e.className||'').toString().slice(0,90), role:e.getAttribute('role'), txt:(e.innerText||'').trim().slice(0,50), cursor:getComputedStyle(e).cursor, title:e.getAttribute('title'), box:(r=>({x:Math.round(r.x),y:Math.round(r.y),w:Math.round(r.width),h:Math.round(r.height)}))(e.getBoundingClientRect())}));
  // status bar full text + structure
  const cands=[...document.querySelectorAll('footer,div,section')].filter(e=>{const t=(e.innerText||'');return /SSE 已连接/.test(t) && t.length<300;});
  out.statusbar = cands.slice(-2).map(e=>({tag:e.tagName, cls:(e.className||'').toString().slice(0,90), txt:(e.innerText||'').replace(/\\n/g,' | '), ...cs(e)}));
  // font-family of body
  out.bodyFont = cs(document.body);
  out.docCounts = {buttons: document.querySelectorAll('button').length, icons: document.querySelectorAll('[class*=icon]').length};
  return out;
}"""

with sync_playwright() as p:
    b = p.chromium.launch(headless=True, channel="chrome")
    ctx = b.new_context(viewport={"width":1440,"height":900}, device_scale_factor=1)
    pg = ctx.new_page()
    pg.goto(URL, wait_until="networkidle", timeout=60000)
    pg.wait_for_timeout(2200)
    d = pg.evaluate(PROBE)
    open(r"D:\2026\ThesisLoom\.kilo\reports\_probe_typo.json","w",encoding="utf-8").write(json.dumps(d,ensure_ascii=False,indent=1))
    print("SAMPLES:")
    for s in d["samples"]: print(" ", s)
    print("\nFONT BUCKETS:")
    for k in sorted(d["fontBuckets"], key=lambda x: float(x.replace('px',''))):
        v = d["fontBuckets"][k]
        top = sorted(v["colors"].items(), key=lambda kv:-kv[1])[:2]
        print(f"  {k:>7}  count={v['count']:>3}  colors={top}  e.g. {v['samples'][:4]}")
    print("\nFILE INPUTS:", d["fileInputs"])
    print("\nATTACHISH:", json.dumps(d["attachish"], ensure_ascii=False)[:2500])
    print("\nPROGRESS:", json.dumps(d["progressEls"], ensure_ascii=False)[:3000])
    print("\nSTATUSBAR:", json.dumps(d["statusbar"], ensure_ascii=False)[:1200])
    print("\nBODY FONT:", d["bodyFont"])
    b.close()
