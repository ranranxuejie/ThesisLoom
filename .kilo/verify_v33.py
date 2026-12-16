"""v3.3 UI 自查：附件库全屏页 / 设置页超参数 / 写作规范页 / Composer 上传 chips。

用 Edge（channel="msedge"）打开 ?preview=1，逐页截图并收集控制台错误；
再用真实后端（http://127.0.0.1:1510/）跑一遍上传 → chip「已加入附件库」→ 跳转附件库 → 清理。
"""
import io
import json
import os
import sys

from playwright.sync_api import sync_playwright

sys.stdout = io.TextIOWrapper(sys.stdout.buffer, encoding="utf-8", errors="replace")

OUT = r"D:\2026\ThesisLoom\.kilo\reports\shots-v33"
os.makedirs(OUT, exist_ok=True)
BASE = "http://127.0.0.1:1510/"
API = "http://127.0.0.1:18765"
report = {"console": [], "pageerrors": [], "checks": {}}


def shot(page, name):
    page.screenshot(path=os.path.join(OUT, name + ".png"))


def text_of(page, sel):
    loc = page.locator(sel)
    return loc.first.inner_text().strip() if loc.count() else ""


def attach_page_checks(page):
    return {
        "page": page.locator(".tsl-attach-page").count(),
        "dropzone": page.locator(".tsl-drop-zone").count(),
        "drop_title": text_of(page, ".tsl-drop-title"),
        "rows": page.locator(".tsl-attach-row").count(),
        "empty": page.locator(".tsl-attach-empty").count(),
        "error": text_of(page, ".tsl-attach-error"),
        "header": text_of(page, ".tsl-page-title"),
        "count_chip": text_of(page, ".tsl-drop-count"),
    }


def detail_checks(page):
    return {
        "textarea": page.locator(".tsl-attach-textarea").count(),
        "textarea_value": page.locator(".tsl-attach-textarea").first.input_value()[:90],
        "tags_input": page.locator(".tsl-attach-taginput").count(),
        "locators": page.locator(".tsl-attach-locator").count(),
        "preview": page.locator(".tsl-attach-preview").count(),
        "preview_hint": text_of(page, ".tsl-attach-field:has-text('正文预览')")[:120],
        "save_btn": page.locator("button:has-text('保存描述')").count(),
    }


with sync_playwright() as p:
    browser = p.chromium.launch(headless=True, channel="msedge")
    page = browser.new_page(viewport={"width": 1440, "height": 900})
    page.on(
        "console",
        lambda m: report["console"].append(f"{m.type}: {m.text}") if m.type in ("error", "warning") else None,
    )
    page.on("pageerror", lambda e: report["pageerrors"].append(str(e)))

    # ---------------- 预览模式：三页不白屏 ----------------
    page.goto(BASE + "?preview=1", wait_until="networkidle")
    page.wait_for_timeout(2200)
    shot(page, "01-chat")
    report["checks"]["app_visible"] = page.evaluate(
        "() => { const a = document.querySelector('.tsl-app'); const r = a ? a.getBoundingClientRect() : null;"
        " return r ? {w: Math.round(r.width), h: Math.round(r.height), text: document.body.innerText.length} : null; }"
    )
    report["checks"]["viewtabs"] = page.eval_on_selector_all(
        ".tsl-viewtab", "els => els.map(e => e.textContent.trim())"
    )
    report["checks"]["sidebar_quick"] = page.eval_on_selector_all(
        ".tsl-side-quick button", "els => els.map(e => e.textContent.trim())"
    )

    # 1) 附件库页
    page.locator(".tsl-side-quick button", has_text="附件库").first.click()
    page.wait_for_timeout(1000)
    report["checks"]["attachments"] = attach_page_checks(page)
    shot(page, "02-attachments")

    if page.locator(".tsl-attach-row").count():
        page.locator(".tsl-attach-name").first.click()
        page.wait_for_timeout(1200)
        report["checks"]["attachment_detail"] = detail_checks(page)
        shot(page, "03-attachment-detail")

    # 拖拽高亮
    page.evaluate(
        """() => {
      const dz = document.querySelector('.tsl-drop-zone');
      const dt = new DataTransfer();
      dt.items.add(new File(['hello'], 'x.md', {type: 'text/markdown'}));
      dz.dispatchEvent(new DragEvent('dragenter', {dataTransfer: dt, bubbles: true, cancelable: true}));
    }"""
    )
    page.wait_for_timeout(400)
    report["checks"]["drop_highlight"] = page.evaluate(
        "() => { const dz = document.querySelector('.tsl-drop-zone'); return dz ? dz.className : ''; }"
    )
    shot(page, "04-drop-highlight")

    # 2) 设置页（超参数）
    page.locator(".tsl-viewtab", has_text="设置").first.click()
    page.wait_for_timeout(900)
    report["checks"]["settings"] = {
        "cards": page.locator(".tsl-settings-card").count(),
        "titles": page.eval_on_selector_all(".tsl-settings-card h2", "els => els.map(e => e.textContent.trim())"),
        "pending_badges": page.locator(".tsl-field-badge").count(),
        "llm_retries": page.locator(".tsl-field:has-text('模型最大重试') input").first.input_value(),
        "tool_retries": page.locator(".tsl-field:has-text('工具最大重试') input").first.input_value(),
        "tool_timeout": page.locator(".tsl-field:has-text('工具执行超时') input").first.input_value(),
        "request_timeout": page.locator(".tsl-field:has-text('模型调用超时') input").first.input_value(),
        "retain_turns": page.locator(".tsl-field:has-text('压缩后保留消息数') input").first.input_value(),
        "max_run_tokens": page.locator(".tsl-field:has-text('单轮 token 上限') input").first.input_value(),
        "concurrency": page.locator(".tsl-field:has-text('并行写作并发') input").first.input_value(),
    }
    shot(page, "05-settings")
    page.locator(".tsl-settings-card", has_text="可靠性与重试").first.scroll_into_view_if_needed()
    page.wait_for_timeout(400)
    shot(page, "05b-settings-reliability")
    # 越界值失焦应被夹回区间（模型最大重试上限 5）
    inp = page.locator(".tsl-field:has-text('模型最大重试') input").first
    inp.fill("99")
    inp.blur()
    page.wait_for_timeout(300)
    report["checks"]["clamp_retries"] = inp.input_value()

    # 3) 写作规范页
    page.locator(".tsl-viewtab", has_text="写作规范").first.click()
    page.wait_for_timeout(1200)
    report["checks"]["standards"] = {
        "page": page.locator(".tsl-page").count(),
        "tabs": page.eval_on_selector_all(".tsl-tab", "els => els.map(e => e.textContent.trim())"),
        "groups": page.locator(".tsl-standards-group").count(),
        "cards": page.locator(".tsl-standard-card").count(),
    }
    shot(page, "06-standards")

    # 4) Composer：＋ 按钮与上传 chips（预览模式不会真上传，chip 落到「失败」而不是一直转圈）
    page.locator(".tsl-viewtab", has_text="对话").first.click()
    page.wait_for_timeout(600)
    tmp = os.path.join(OUT, "upload_probe.md")
    with open(tmp, "w", encoding="utf-8") as fh:
        fh.write("# 上传探针\n\n这是一段用于验证上传 chips 的测试文本。\n")
    report["checks"]["composer_plus"] = page.locator(".tsl-composer-plus").count()
    page.set_input_files(".tsl-composer-bar input[type=file]", tmp)
    page.wait_for_timeout(2600)
    report["checks"]["composer_upload_chips"] = page.eval_on_selector_all(
        ".tsl-upload-chip", "els => els.map(e => ({text: e.textContent.trim(), cls: e.className}))"
    )
    shot(page, "07-composer-upload")
    page.close()

    # ---------------- 真实后端：上传 → chip 已加入附件库 → 跳转附件库 → 详情 → 清理 ----------------
    page2 = browser.new_page(viewport={"width": 1440, "height": 900})
    page2.on(
        "console",
        lambda m: report["console"].append(f"{m.type}: {m.text}") if m.type in ("error", "warning") else None,
    )
    page2.on("pageerror", lambda e: report["pageerrors"].append(str(e)))
    page2.goto(BASE, wait_until="networkidle")
    page2.wait_for_timeout(2500)
    report["checks"]["live_project"] = text_of(page2, ".tsl-crumb-project")
    page2.set_input_files(".tsl-composer-bar input[type=file]", tmp)
    for _ in range(50):
        page2.wait_for_timeout(500)
        if page2.locator(".tsl-upload-chip.is-uploading").count() == 0:
            break
    page2.wait_for_timeout(800)
    report["checks"]["live_upload_chips"] = page2.eval_on_selector_all(
        ".tsl-upload-chip", "els => els.map(e => ({text: e.textContent.trim(), cls: e.className}))"
    )
    shot(page2, "08-live-upload-done")

    chip = page2.locator(".tsl-upload-chip.is-done").first
    if chip.count():
        chip.click()
        page2.wait_for_timeout(1800)
    report["checks"]["chip_jump"] = {
        "attachments_page": page2.locator(".tsl-attach-page").count(),
        "rows": page2.locator(".tsl-attach-row").count(),
        "probe_visible": page2.locator(".tsl-attach-filename", has_text="upload_probe").count(),
    }
    shot(page2, "09-live-attachments")

    if page2.locator(".tsl-attach-filename", has_text="upload_probe").count():
        page2.locator(".tsl-attach-name", has_text="upload_probe").first.click()
        page2.wait_for_timeout(1500)
        report["checks"]["live_detail"] = detail_checks(page2)
        shot(page2, "10-live-detail")
        page2.locator("button:has-text('保存描述')").first.click()
        page2.wait_for_timeout(2000)
        report["checks"]["live_save_error"] = text_of(page2, ".tsl-attach-error")[:160]
        shot(page2, "11-live-saved")

    # 清理探针附件
    cleaned = page2.evaluate(
        f"""async () => {{
      const project = document.querySelector('.tsl-crumb-project')?.textContent.trim() || '';
      const list = await (await fetch('{API}/api/v4/attachments?project=' + encodeURIComponent(project))).json();
      const hit = (list.attachments || []).filter(a => a.name === 'upload_probe.md');
      for (const a of hit) {{
        await fetch('{API}/api/v4/attachments/delete', {{
          method: 'POST', headers: {{'Content-Type': 'application/json'}},
          body: JSON.stringify({{project, attachment_id: a.id}}),
        }});
      }}
      return hit.length;
    }}"""
    )
    report["checks"]["cleaned_probe_attachments"] = cleaned
    page2.close()
    browser.close()

with open(os.path.join(OUT, "report.json"), "w", encoding="utf-8") as fh:
    json.dump(report, fh, ensure_ascii=False, indent=2)

print(json.dumps(report, ensure_ascii=False, indent=2))
