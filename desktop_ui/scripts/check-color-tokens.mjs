#!/usr/bin/env node
/**
 * ThesisLoom 配色守卫。
 *
 * 1. 校验 tokens.css 的暗 / 亮两套核心 token 与规范约定一致（docs/color-system.md 为文字说明）；
 * 2. 除 tokens.css 外，任何 CSS / TSX / TS / HTML 出现原始色值（hex / rgb / hsl）
 *    或 color-mix() 直接报错；
 * 3. 对正文、次级、辅助、强调色、危险色做 WCAG 对比度回归。
 *
 * 运行：npm run check:colors（build 前自动执行）
 */
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const here = path.dirname(fileURLToPath(import.meta.url));
const uiRoot = path.resolve(here, "..");
const srcRoot = path.join(uiRoot, "src");
const tokensPath = path.join(srcRoot, "tokens.css");

const failures = [];
const notes = [];
const fail = (message) => failures.push(message);

const EXPECTED = {
  dark: {
    "--bg-base": "#0A0A0B",
    "--bg-canvas": "#121316",
    "--bg-surface": "#17181B",
    "--bg-elevated": "#1C1D21",
    "--border": "rgba(255,255,255,0.08)",
    "--border-strong": "rgba(255,255,255,0.14)",
    "--text-1": "#F2F2F3",
    "--text-2": "#A9ACB2",
    "--text-3": "#80838A",
    "--ink-inverse": "#0B0B0C",
    "--accent": "#818CF8",
    "--accent-fill": "#818CF8",
    "--on-accent": "#0B0B0C",
    "--danger": "#F87171",
    "--on-danger": "#0B0B0C",
    "--overlay-hover": "rgba(255,255,255,0.06)",
    "--overlay-pressed": "rgba(255,255,255,0.10)",
    "--overlay-selected": "rgba(255,255,255,0.08)",
    "--overlay-scrim": "rgba(0,0,0,0.55)",
  },
  light: {
    "--bg-base": "#FFFFFF",
    "--bg-canvas": "#F7F7F8",
    "--bg-surface": "#FFFFFF",
    "--bg-elevated": "#FFFFFF",
    "--border": "rgba(0,0,0,0.08)",
    "--border-strong": "rgba(0,0,0,0.14)",
    "--text-1": "#141518",
    "--text-2": "#4A4D53",
    "--text-3": "#6A6D73",
    "--ink-inverse": "#FFFFFF",
    "--accent": "#4F46E5",
    "--accent-fill": "#4F46E5",
    "--on-accent": "#FFFFFF",
    "--danger": "#F87171",
    "--on-danger": "#0B0B0C",
    "--overlay-hover": "rgba(0,0,0,0.04)",
    "--overlay-pressed": "rgba(0,0,0,0.08)",
    "--overlay-selected": "rgba(0,0,0,0.06)",
    "--overlay-scrim": "rgba(0,0,0,0.55)",
  },
};

function normalizeColor(value) {
  return String(value)
    .trim()
    .replace(/\s+/g, "")
    .replace(/^#([0-9a-f]{3})$/i, (_, h) => `#${h.split("").map((c) => c + c).join("")}`)
    .toUpperCase()
    .replace(/^RGBA\(/i, "rgba(");
}

function parseBlocks(css) {
  const blocks = {};
  const re = /([^{}]+)\{([^{}]*)\}/g;
  let match;
  while ((match = re.exec(css))) {
    const selectors = match[1].replace(/\/\*[\s\S]*?\*\//g, "").trim();
    const body = match[2].replace(/\/\*[\s\S]*?\*\//g, "");
    const declarations = {};
    for (const line of body.split(";")) {
      const idx = line.indexOf(":");
      if (idx < 0) continue;
      const key = line.slice(0, idx).trim();
      const value = line.slice(idx + 1).trim();
      if (key.startsWith("--")) declarations[key] = value;
    }
    if (selectors.includes(":root") || selectors.includes("data-theme")) {
      blocks[selectors] = { ...(blocks[selectors] || {}), ...declarations };
    }
  }
  return blocks;
}

function checkTokens() {
  const css = fs.readFileSync(tokensPath, "utf8");
  const blocks = parseBlocks(css);
  const dark = Object.entries(blocks).find(([sel]) => sel.includes('data-theme="mono-dark"'))?.[1] || {};
  const light = Object.entries(blocks).find(([sel]) => sel.includes('data-theme="mono-light"'))?.[1] || {};
  const actual = { dark, light };

  for (const theme of ["dark", "light"]) {
    for (const [name, expected] of Object.entries(EXPECTED[theme])) {
      const got = actual[theme][name];
      if (got === undefined) {
        fail(`tokens.css 缺少 ${theme} token: ${name}`);
      } else if (normalizeColor(got) !== normalizeColor(expected)) {
        fail(`tokens.css ${theme} ${name} = ${got}，应为 ${expected}`);
      }
    }
  }
  notes.push(`已校验 ${Object.keys(EXPECTED.dark).length} × 2 个核心 token`);
  return actual;
}

function walk(dir) {
  const out = [];
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    if (entry.name === "node_modules" || entry.name === "dist") continue;
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) out.push(...walk(full));
    else if (/\.(css|tsx?|html)$/.test(entry.name)) out.push(full);
  }
  return out;
}

const RAW_COLOR = /(#[0-9a-fA-F]{3,8}\b|rgba?\(|hsla?\()/;
const FORBIDDEN_MIX = /color-mix\s*\(/;
const LEGACY_STATE = /--tsl-(run|ok|warn|err)(?:-soft)?\b/;

function checkNoRawColors() {
  const files = walk(srcRoot).filter((file) => path.resolve(file) !== path.resolve(tokensPath));
  files.push(path.join(uiRoot, "index.html"));
  let count = 0;
  for (const file of files) {
    const lines = fs.readFileSync(file, "utf8").split(/\r?\n/);
    lines.forEach((line, idx) => {
      count += 1;
      if (RAW_COLOR.test(line)) {
        fail(`${path.relative(uiRoot, file)}:${idx + 1} 出现原始色值；请改用 tokens.css 中的语义 token`);
      }
      if (FORBIDDEN_MIX.test(line)) {
        fail(`${path.relative(uiRoot, file)}:${idx + 1} 禁止 color-mix()；请改用叠加 token（--overlay-*）`);
      }
      if (LEGACY_STATE.test(line)) {
        fail(`${path.relative(uiRoot, file)}:${idx + 1} 出现旧的 --tsl-run/ok/warn/err 色彩变量`);
      }
    });
  }
  notes.push(`已扫描 ${files.length} 个文件、${count} 行；唯一允许原始色值的文件是 src/tokens.css`);
}

function hexToRgb(value) {
  const hex = normalizeColor(value).slice(1);
  return [0, 2, 4].map((i) => parseInt(hex.slice(i, i + 2), 16));
}

function luminance(color) {
  let rgb;
  if (color.startsWith("rgba(")) {
    rgb = color
      .slice(5, -1)
      .split(",")
      .slice(0, 3)
      .map((n) => Number(n));
  } else {
    rgb = hexToRgb(color);
  }
  const channels = rgb.map((v) => {
    const c = v / 255;
    return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * channels[0] + 0.7152 * channels[1] + 0.0722 * channels[2];
}

function contrast(a, b) {
  const l1 = luminance(a);
  const l2 = luminance(b);
  return (Math.max(l1, l2) + 0.05) / (Math.min(l1, l2) + 0.05);
}

function checkContrast(actual) {
  for (const theme of ["dark", "light"]) {
    const t = actual[theme];
    const required = [
      ["--text-1", "--bg-base", 4.5],
      ["--text-1", "--bg-canvas", 4.5],
      ["--text-1", "--bg-surface", 4.5],
      ["--text-2", "--bg-base", 4.5],
      ["--text-2", "--bg-canvas", 4.5],
      ["--text-2", "--bg-surface", 4.5],
      ["--text-3", "--bg-base", 4.5],
      ["--text-3", "--bg-canvas", 4.5],
      ["--text-3", "--bg-surface", 4.5],
      ["--accent", "--bg-base", 4.5],
      ["--accent", "--bg-canvas", 4.5],
      ["--accent", "--bg-surface", 4.5],
      ["--on-accent", "--accent", 4.5],
      ["--on-danger", "--danger", 4.5],
    ];
    for (const [fg, bg, min] of required) {
      if (!t[fg] || !t[bg]) continue;
      const ratio = contrast(t[fg], t[bg]);
      if (ratio + 0.005 < min) {
        fail(`${theme}: ${fg} on ${bg} = ${ratio.toFixed(2)}:1，低于 ${min}:1`);
      }
    }
    // 危险色正文：暗色直接用 --danger，亮色用 --text-1；两者都必须过 4.5:1
    const dangerInk = theme === "dark" ? t["--danger"] : t["--text-1"];
    for (const bg of ["--bg-base", "--bg-canvas", "--bg-surface"]) {
      const ratio = contrast(dangerInk, t[bg]);
      if (ratio + 0.005 < 4.5) fail(`${theme}: danger 文本 on ${bg} = ${ratio.toFixed(2)}:1，低于 4.5:1`);
    }
  }
  notes.push("已校验正文 / 次级 / 辅助 / 强调色 / 危险色对比度（WCAG AA 4.5:1）");
}

const tokens = checkTokens();
checkNoRawColors();
checkContrast(tokens);

if (failures.length) {
  console.error(`\n配色检查失败（${failures.length} 项）：`);
  for (const message of failures) console.error(`  ✕ ${message}`);
  process.exit(1);
}

console.log("配色检查通过：");
for (const note of notes) console.log(`  ✓ ${note}`);
