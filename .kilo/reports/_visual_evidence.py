import json, sys, io
sys.stdout = io.TextIOWrapper(sys.stdout.buffer, encoding="utf-8", errors="replace")
from playwright.sync_api import sync_playwright
from PIL import Image

OUT = r"D:\2026\ThesisLoom\.kilo\reports\shots"
URL = "http://127.0.0.1:1510/?preview=1"

with sync_playwright() as p:
    b = p.chromium.launch(headless=True, channel="chrome")
    ctx = b.new_context(viewport={"width":1440,"height":900}, device_scale_factor=2)
    pg = ctx.new_page()
    pg.goto(URL, wait_until="networkidle", timeout=60000)
    pg.wait_for_timeout(2200)
    # 2x crop: left column assets + status bar + rail  (small-text evidence)
    pg.screenshot(path=OUT + r"\_tmp_left2x.png", clip={"x":0,"y":240,"width":300,"height":360})
    pg.screenshot(path=OUT + r"\_tmp_status2x.png", clip={"x":0,"y":872,"width":1120,"height":28})
    pg.screenshot(path=OUT + r"\_tmp_rail2x.png", clip={"x":0,"y":44,"width":52,"height":290})
    # measured contrast for the faint hint color
    faint = pg.evaluate("""()=>{
      const lum=c=>{const m=c.match(/\\d+/g).map(Number);const f=v=>{v/=255;return v<=0.03928?v/12.92:Math.pow((v+0.055)/1.055,2.4)};return 0.2126*f(m[0])+0.7152*f(m[1])+0.0722*f(m[2])};
      const bgOf=e=>{let n=e;while(n){const b=getComputedStyle(n).backgroundColor;if(b&&b!=='rgba(0, 0, 0, 0)')return b;n=n.parentElement}return 'rgb(255,255,255)'};
      const out=[];
      [...document.querySelectorAll('*')].forEach(e=>{
        if(e.children.length) return;
        const s=getComputedStyle(e), t=(e.innerText||'').trim();
        if(!t) return;
        if(s.color!=='rgb(161, 161, 170)') return;
        const bg=bgOf(e); const L1=lum(s.color), L2=lum(bg);
        out.push({txt:t.slice(0,24), fs:s.fontSize, fg:s.color, bg, cr:+((Math.max(L1,L2)+0.05)/(Math.min(L1,L2)+0.05)).toFixed(2)});
      });
      return out.slice(0,12);
    }""")
    print("FAINT #a1a1aa SAMPLES:", json.dumps(faint, ensure_ascii=False, indent=1))
    open(r"D:\2026\ThesisLoom\.kilo\reports\_faint.json","w",encoding="utf-8").write(json.dumps(faint,ensure_ascii=False,indent=1))
    b.close()

# compose small-text evidence (3 crops stacked with 1x scale, keeping 2x sharpness)
imgs = [Image.open(OUT + n) for n in [r"\_tmp_rail2x.png", r"\_tmp_left2x.png", r"\_tmp_status2x.png"]]
W = max(i.width for i in imgs); H = sum(i.height for i in imgs) + 20
canvas = Image.new("RGB", (W, H), "white")
y = 0
for i in imgs:
    canvas.paste(i, (0, y)); y += i.height + 10
canvas.save(OUT + r"\21-fontsize-evidence-2x.png")
print("wrote 21-fontsize-evidence-2x.png", canvas.size)

# side-by-side: settings modal vs model popover (duplicate config surfaces)
a = Image.open(OUT + r"\06-settings-modal.png").crop((360, 235, 1080, 665))
c = Image.open(OUT + r"\08-model-popover.png").crop((800, 42, 1260, 672))
W2 = a.width + c.width + 30
H2 = max(a.height, c.height) + 30
comp = Image.new("RGB", (W2, H2), "white")
comp.paste(a, (10, 20)); comp.paste(c, (a.width + 20, 20))
comp.save(OUT + r"\22-duplicate-settings-vs-modelconfig.png")
print("wrote 22-duplicate-settings-vs-modelconfig.png", comp.size)
