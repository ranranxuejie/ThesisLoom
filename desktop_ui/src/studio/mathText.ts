// 兼容旧稿件里「没有 $ / $$ 定界符」的纯文本公式。
// 新稿仍应输出标准 LaTeX；这里负责把历史数据中的 Unicode 数学写法
// （如 x_t、R^{d_model×H×W}、û_proj）安全地转成 KaTeX 可解析的源码。

const MATH_FUNCTIONS = new Set([
  "Softmax",
  "softmax",
  "GELU",
  "ReLU",
  "SiLU",
  "GAP",
  "Conv",
  "Linear",
  "Dropout",
  "TopK",
  "Router",
  "NoiseProj",
  "Softplus",
  "softplus",
  "AdaptiveAvgPool2d",
  "irfft2",
  "rfft2",
  "fftfreq",
  "einsum",
  "GroupNorm",
  "FFT",
  "curl",
  "div",
  "grad",
  "norm",
  "exp",
  "log",
  "sin",
  "cos",
  "tan",
  "max",
  "min",
]);

const SPACE_FUNCTIONS = new Set(["curl", "div", "grad", "log", "exp", "sin", "cos", "tan", "max", "min"]);

// 这些短英文词通常不是变量，避免把 and/or 之类的普通行文误识别为公式。
const STOP_WORDS = new Set([
  "and",
  "or",
  "to",
  "of",
  "in",
  "on",
  "at",
  "as",
  "is",
  "be",
  "by",
  "for",
  "the",
  "this",
  "that",
  "with",
  "from",
  "are",
  "was",
  "were",
  "not",
  "no",
  "an",
  "it",
  "if",
  "so",
  "we",
  "he",
  "she",
  "they",
  "but",
  "can",
  "has",
  "had",
  "per",
]);

const CJK_RE = /[\u3400-\u9fff\uf900-\ufaff]/;
const CJK_CONTEXT_RE = /[\u3000-\u303f\u3400-\u9fff\uf900-\ufaff\uff00-\uffef]/;
const SPACE_RE = /[ \t\u3000\u00a0]/;
const MATH_ATOM_RE = /[\u0370-\u03ff\u1f00-\u1fff\u2100-\u214f∑∏∫∇∂∞√]/;
const ACCENT_RE = /[\u00c0-\u00d6\u00d8-\u00f6\u00f8-\u024f\u1e00-\u1eff]/;
const COMBINING_RE = /[\u0300-\u036f]/;
const SUP_SUB_RE = /[⁰¹²³⁴⁵⁶⁷⁸⁹⁺⁻⁼⁽⁾ⁿ₀₁₂₃₄₅₆₇₈₉₊₋₌₍₎]/;

const STRONG_OPERATORS = new Set([
  "=",
  "≈",
  "∈",
  "∉",
  "≤",
  "≥",
  "≠",
  "×",
  "÷",
  "·",
  "∘",
  "⋯",
  "…",
  "→",
  "←",
  "↔",
  "∼",
  "~",
  "±",
  "∓",
  "⊙",
  "∝",
  "≡",
  "≃",
  "≪",
  "≫",
  "⇒",
  "⇔",
  "∪",
  "∩",
  "⊂",
  "⊆",
  "∀",
  "∃",
  "∅",
  "+",
  "−",
  "-",
  "*",
  "/",
]);

const NUMBER_START_OPERATORS = ["×", "·", "+", "=", "≈", "^", "/", "≤", "≥", "∈"];
const SHORT_NAME_START_OPERATORS = new Set(["×", "·", "+", "=", "≈", "^", "/", "≤", "≥", "∈"]);

interface MathIsland {
  start: number;
  end: number;
  text: string;
}

interface DisplayLine {
  tex: string;
  tag?: string;
  note?: string;
}

export interface PlainDisplayBlock {
  startLine: number;
  endLine: number;
  tex: string;
  tag?: string;
  note?: string;
}

function isLetter(ch: string): boolean {
  return /[A-Za-z]/.test(ch) || MATH_ATOM_RE.test(ch) || ACCENT_RE.test(ch);
}

function isDigit(ch: string): boolean {
  return ch >= "0" && ch <= "9";
}

function isAlphanumeric(ch: string): boolean {
  return isLetter(ch) || isDigit(ch);
}

function nextNonSpace(s: string, i: number): number {
  while (i < s.length && SPACE_RE.test(s[i])) i++;
  return i;
}

function hasCjkContext(s: string, start: number, end: number): boolean {
  let left = start - 1;
  while (left >= 0 && SPACE_RE.test(s[left])) left--;
  let right = end;
  while (right < s.length && SPACE_RE.test(s[right])) right++;
  return (left >= 0 && CJK_CONTEXT_RE.test(s[left])) || (right < s.length && CJK_CONTEXT_RE.test(s[right]));
}

function readNumber(s: string, i: number): string | null {
  const m = /^\d+(?:\.\d+)?(?:[eE][+-]?\d+)?/.exec(s.slice(i));
  return m ? m[0] : null;
}

function readIdentifier(s: string, i: number): string | null {
  let j = i;
  if (MATH_ATOM_RE.test(s[j])) {
    j++;
    while (j < s.length && (COMBINING_RE.test(s[j]) || isDigit(s[j]))) j++;
    return s.slice(i, j);
  }
  if (!isLetter(s[j])) return null;
  j++;
  while (j < s.length && (isLetter(s[j]) || isDigit(s[j]) || COMBINING_RE.test(s[j]))) j++;
  return s.slice(i, j);
}

function isAcronym(token: string): boolean {
  return /^[A-Z][A-Z0-9]{1,5}$/.test(token);
}

function isBoundary(s: string, i: number): boolean {
  if (i <= 0) return true;
  const prev = s[i - 1];
  return !(isAlphanumeric(prev) || prev === "_" || prev === "^" || COMBINING_RE.test(prev) || prev === "\\");
}

function tokenCanBeMath(
  s: string,
  i: number,
  afterOpen: boolean,
  display: boolean,
): boolean {
  if (i >= s.length) return false;
  const ch = s[i];
  if (MATH_ATOM_RE.test(ch) || ACCENT_RE.test(ch) || SUP_SUB_RE.test(ch)) return true;

  const num = readNumber(s, i);
  if (num) {
    const next = nextNonSpace(s, i + num.length);
    if (/[eE]/.test(num)) return true;
    if (afterOpen && s[next] === ",") return true;
    return NUMBER_START_OPERATORS.includes(s[next] || "");
  }

  const token = readIdentifier(s, i);
  if (!token) return false;
  const tokenEnd = i + token.length;
  const next = nextNonSpace(s, tokenEnd);
  const nextChar = s[tokenEnd] || "";

  if (nextChar === "_" || nextChar === "^") return true;
  if (MATH_FUNCTIONS.has(token)) {
    if (s[next] === "(") return true;
    if (SPACE_FUNCTIONS.has(token) && tokenCanBeMath(s, next, true, display)) return true;
    return display;
  }
  if (token.length === 1) {
    // U-NO、F-FNO 这类模型名不是变量，避免把首字母后接大写缩写的连字符当成减号。
    if (/[A-Z]/.test(token) && nextChar === "-" && /[A-Z0-9]/.test(s[tokenEnd + 1] || "")) {
      return false;
    }
    if (hasCjkContext(s, i, tokenEnd) || display || afterOpen || SUP_SUB_RE.test(nextChar)) return true;
    return s[next] === "(" || STRONG_OPERATORS.has(s[next] || "");
  }
  if (s[next] === "=" || s[next] === "∈" || s[next] === "≈") return true;
  if (
    isAcronym(token) &&
    (afterOpen || s[next] === "(" || s[next] === "=" || s[next] === "∈" || s[next] === "≈")
  ) {
    return true;
  }
  if (/[A-Z]/.test(token[0]) && /[a-z]/.test(token.slice(1)) && s[next] === "(") return true;
  if (/^[A-Za-z]+[0-9]+$/.test(token) && (s[next] === "(" || afterOpen)) return true;
  if (
    /^[a-z]{2,3}$/.test(token) &&
    !STOP_WORDS.has(token) &&
    SHORT_NAME_START_OPERATORS.has(s[next] || "")
  ) {
    return true;
  }
  return false;
}

function canStartMath(s: string, i: number, display: boolean): boolean {
  if (!isBoundary(s, i)) return false;
  const ch = s[i];
  if (!ch) return false;
  if (ch === "|" || ch === "‖") {
    const next = nextNonSpace(s, i + 1);
    if (next >= s.length) return false;
    const nextChar = s[next];
    if (MATH_ATOM_RE.test(nextChar) || ACCENT_RE.test(nextChar) || SUP_SUB_RE.test(nextChar)) return true;
    const token = readIdentifier(s, next);
    if (!token) return false;
    if (token.length === 1) return true;
    return MATH_FUNCTIONS.has(token);
  }
  if (ch === "(" || ch === "[" || ch === "{") {
    return tokenCanBeMath(s, nextNonSpace(s, i + 1), true, display);
  }
  if (!(isLetter(ch) || isDigit(ch) || ACCENT_RE.test(ch))) return false;
  if (isDigit(ch)) {
    const num = readNumber(s, i);
    if (!num) return false;
    if (display) return true;
    return NUMBER_START_OPERATORS.includes(s[nextNonSpace(s, i + num.length)] || "");
  }
  return tokenCanBeMath(s, i, false, display);
}

/**
 * 扫描一个不带定界符的数学片段。它只接受「从边界开始、整体像公式」的片段，
 * 普通英文单词、引用键和 URL 不会被当作公式。
 */
function scanMathIsland(s: string, start: number, display: boolean): MathIsland | null {
  if (!canStartMath(s, start, display)) return null;

  let pos = start;
  let started = false;
  let strong = false;
  let expectAtom = true;
  let lastGoodEnd = start;
  let paren = 0;
  let bracket = 0;
  let brace = 0;
  const braceKinds: boolean[] = [];
  let scriptDepth = 0;
  let bar = 0;
  let previousWasFunction = false;
  let previousType: string | null = null;
  let previousStrong = false;

  const ch0 = s[pos];
  if (ch0 === "(" || ch0 === "[" || ch0 === "{" || ch0 === "|" || ch0 === "‖") {
    started = true;
    pos++;
    if (ch0 === "(") paren++;
    else if (ch0 === "[") bracket++;
    else if (ch0 === "{") {
      brace++;
      braceKinds.push(false);
    }
    else {
      bar++;
      strong = true;
    }
    previousType = "open";
    expectAtom = true;
  }

  while (pos < s.length) {
    let nextPos = pos;
    while (nextPos < s.length && SPACE_RE.test(s[nextPos])) nextPos++;
    const hadWhitespace = nextPos > pos;
    if (nextPos !== pos) {
      if (nextPos >= s.length) break;
      pos = nextPos;
    }

    const ch = s[pos];
    if (
      CJK_RE.test(ch) ||
      ch === "\n" ||
      ch === "\r" ||
      ch === "\uE000" ||
      ch === "\uE001"
    ) {
      break;
    }

    if (ch === ")" || ch === "]" || ch === "}") {
      if (
        (ch === ")" && paren > 0) ||
        (ch === "]" && bracket > 0) ||
        (ch === "}" && brace > 0)
      ) {
        if (ch === ")") paren--;
        else if (ch === "]") bracket--;
        else {
          brace--;
          if (braceKinds.pop()) scriptDepth = Math.max(0, scriptDepth - 1);
        }
        pos++;
        lastGoodEnd = pos;
        expectAtom = false;
        previousWasFunction = false;
        previousStrong = true;
        previousType = "close";
        continue;
      }
      break;
    }

    if (ch === "|" || ch === "‖") {
      if (bar > 0 && !expectAtom) {
        bar--;
        pos++;
        lastGoodEnd = pos;
        expectAtom = false;
        previousWasFunction = false;
        previousStrong = true;
        previousType = "close";
        continue;
      }
      if (bar === 0 && expectAtom) {
        bar++;
        pos++;
        previousType = "open";
        continue;
      }
      break;
    }

    if (ch === "," || ch === ";" || ch === ":") {
      if (started && paren + bracket + brace > 0) {
        pos++;
        expectAtom = true;
        previousWasFunction = false;
        previousStrong = false;
        previousType = "punct";
        if (paren > 0 && ch === ",") strong = true;
        continue;
      }
      const next = nextNonSpace(s, pos + 1);
      if (
        started &&
        next < s.length &&
        (canStartMath(s, next, display) || STRONG_OPERATORS.has(s[next]))
      ) {
        pos++;
        expectAtom = true;
        previousWasFunction = false;
        previousStrong = false;
        previousType = "punct";
        continue;
      }
      break;
    }

    if (ch === "'" || ch === "′") {
      if (started && !expectAtom) {
        pos++;
        lastGoodEnd = pos;
        previousType = "prime";
        continue;
      }
      break;
    }

    if (SUP_SUB_RE.test(ch)) {
      if (started && !expectAtom) {
        pos++;
        strong = true;
        lastGoodEnd = pos;
        expectAtom = false;
        previousType = "postfix";
        continue;
      }
      break;
    }

    if (ch === "_" || ch === "^") {
      if (started && !expectAtom) {
        pos++;
        strong = true;
        expectAtom = true;
        previousType = "script";
        continue;
      }
      break;
    }

    if (STRONG_OPERATORS.has(ch)) {
      if (!started) {
        if (display && (ch === "-" || ch === "−" || ch === "+")) {
          started = true;
          pos++;
          expectAtom = true;
          strong = true;
          previousType = "op";
          continue;
        }
        break;
      }
      pos++;
      expectAtom = true;
      previousWasFunction = false;
      previousStrong = false;
      previousType = "op";
      strong = true;
      continue;
    }

    if (ch === "(" || ch === "[" || ch === "{") {
      if (!started) {
        started = true;
        pos++;
        expectAtom = true;
        previousType = "open";
        if (ch === "(") paren++;
        else if (ch === "[") bracket++;
        else {
          brace++;
          braceKinds.push(false);
        }
        continue;
      }
      if (!expectAtom && !display && !previousWasFunction && !previousStrong) break;
      const isScriptGroup = ch === "{" && previousType === "script";
      pos++;
      expectAtom = true;
      previousType = "open";
      if (ch === "(") paren++;
      else if (ch === "[") bracket++;
      else {
        brace++;
        braceKinds.push(isScriptGroup);
        if (isScriptGroup) scriptDepth++;
      }
      continue;
    }

    const num = readNumber(s, pos);
    if (num) {
      const atStart = !started;
      if (atStart) {
        if (!(display || NUMBER_START_OPERATORS.includes(s[nextNonSpace(s, pos + num.length)] || ""))) break;
      } else if (!expectAtom && !display && !previousWasFunction) {
        break;
      }
      const startPos = pos;
      pos += num.length;
      started = true;
      expectAtom = false;
      previousWasFunction = false;
      previousStrong = true;
      previousType = "atom";
      lastGoodEnd = pos;
      if (/[eE]/.test(num) || (atStart && hasCjkContext(s, startPos, pos))) strong = true;
      const afterNumber = nextNonSpace(s, pos);
      if (paren > 0 && (s[afterNumber] === "," || s[afterNumber] === ")")) strong = true;
      continue;
    }

    const token = readIdentifier(s, pos);
    if (!token) break;

    const atStart = !started;
    const tokenEnd = pos + token.length;
    const next = nextNonSpace(s, tokenEnd);
    const nextChar = s[tokenEnd] || "";
    const hasScript = nextChar === "_" || nextChar === "^";
    const hasPostfix = SUP_SUB_RE.test(nextChar);
    let accept = false;

    if (atStart) {
      accept = tokenCanBeMath(s, pos, false, display);
      if (
        accept &&
        token.length > 1 &&
        !MATH_FUNCTIONS.has(token) &&
        !hasScript &&
        !(s[next] === "=" || s[next] === "∈" || s[next] === "≈") &&
        !isAcronym(token) &&
        !(/[A-Z]/.test(token[0]) && s[next] === "(") &&
        !(/^[A-Za-z]+[0-9]+$/.test(token) && s[next] === "(") &&
        !(
          /^[a-z]{2,3}$/.test(token) &&
          SHORT_NAME_START_OPERATORS.has(s[next] || "") &&
          !STOP_WORDS.has(token)
        ) &&
        !display
      ) {
        accept = false;
      }
    } else if (expectAtom) {
      if (previousType === "open" || previousType === "punct") {
        accept = scriptDepth > 0 || tokenCanBeMath(s, pos, true, display);
        if (!accept && previousType === "punct" && token.length <= 3 && (isAcronym(token) || MATH_FUNCTIONS.has(token))) {
          accept = true;
        }
      } else if (previousType === "script") {
        accept = true;
      } else {
        accept = true;
      }
    } else if (display) {
      accept = true;
    } else if (
      previousWasFunction &&
      (token.length === 1 || MATH_ATOM_RE.test(token[0]) || ACCENT_RE.test(token[0]) || isAcronym(token))
    ) {
      accept = true;
    } else if (!hadWhitespace && token.length === 1) {
      accept = true;
    } else if (
      tokenCanBeMath(s, pos, false, false) &&
      (MATH_ATOM_RE.test(token[0]) ||
        ACCENT_RE.test(token[0]) ||
        hasScript ||
        hasPostfix ||
        MATH_FUNCTIONS.has(token))
    ) {
      accept = true;
    } else if (isAcronym(token) && paren > 0) {
      accept = true;
    } else if (MATH_FUNCTIONS.has(token) && hadWhitespace) {
      accept = true;
    }

    if (!accept) break;
    const startPos = pos;
    pos = tokenEnd;
    started = true;
    expectAtom = false;
    previousWasFunction = MATH_FUNCTIONS.has(token);
    previousStrong = true;
    previousType = "atom";
    lastGoodEnd = pos;
    if (
      MATH_ATOM_RE.test(token[0]) ||
      ACCENT_RE.test(token[0]) ||
      hasScript ||
      (token.length === 1 && (hasCjkContext(s, startPos, pos) || display))
    ) {
      strong = true;
    }
    if (MATH_FUNCTIONS.has(token) && (nextChar === "(" || display)) strong = true;
    if (token.length > 1 && hasScript) strong = true;
  }

  if (bar > 0 || paren + bracket + brace > 0) return null;
  if (!started || !strong || lastGoodEnd <= start) return null;
  return { start, end: lastGoodEnd, text: s.slice(start, lastGoodEnd) };
}

export function findPlainMathIsland(text: string, start: number): MathIsland | null {
  return scanMathIsland(text, start, false);
}

function parseDisplayLine(line: string): DisplayLine | null {
  const trimmed = line.trim();
  if (!trimmed) return null;
  if (/^(\||#{1,8}\s|>|[-*+]\s|\d+\.\s|!\[|<!--)/.test(trimmed)) return null;
  if (/^\|.*\|$/.test(trimmed)) return null;

  let core = trimmed;
  let note: string | undefined;
  const noteMatch = /[ \t\u3000]+（([^（）]+)）\s*$/.exec(core);
  if (noteMatch) {
    note = noteMatch[1].trim();
    core = core.slice(0, noteMatch.index).trim();
  }

  let tag: string | undefined;
  const tagMatch = /[ \t\u3000]+[（(]([0-9]+[a-z]?)[)）]\s*$/i.exec(core);
  if (tagMatch) {
    tag = tagMatch[1];
    core = core.slice(0, tagMatch.index).trim();
  }

  if (!core || CJK_RE.test(core)) return null;
  const candidate = core.replace(/[\s,.;:，。；：]+$/u, "").trim();
  if (!candidate) return null;

  const island = scanMathIsland(candidate, 0, true);
  if (!island || island.end !== candidate.length) return null;
  return { tex: candidate, tag, note };
}

/**
 * 查找从 startLine 开始的一组纯公式行。相邻的未编号公式行会合并为一个
 * 多行公式；遇到编号、中文注释或空行后结束。
 */
export function findPlainDisplayBlock(lines: string[], startLine: number): PlainDisplayBlock | null {
  const first = parseDisplayLine(lines[startLine] || "");
  if (!first) return null;

  const parts = [first.tex];
  let endLine = startLine;
  let tag = first.tag;
  let note = first.note;

  if (!first.tag && !first.note) {
    let j = startLine + 1;
    while (j < lines.length) {
      const line = lines[j];
      if (!line.trim()) break;
      const next = parseDisplayLine(line);
      if (!next) break;
      parts.push(next.tex);
      endLine = j;
      if (next.note) {
        note = next.note;
        break;
      }
      if (next.tag) {
        tag = next.tag;
        break;
      }
      j++;
    }
  }

  return {
    startLine,
    endLine,
    tex: parts.join("\n"),
    tag,
    note,
  };
}

export function extractEquationTag(tex: string): { tex: string; tag: string } {
  let tag = "";
  const withoutTag = tex.replace(/\\tag\*?\{([^{}]*)\}/g, (_match, value: string) => {
    tag = value.trim();
    return "";
  });
  return { tex: withoutTag.trim(), tag };
}

const ACCENT_COMMANDS: Record<string, string> = {
  "\u0300": "grave",
  "\u0301": "acute",
  "\u0302": "hat",
  "\u0303": "tilde",
  "\u0304": "bar",
  "\u0305": "overline",
  "\u0306": "breve",
  "\u0307": "dot",
  "\u0308": "ddot",
  "\u030c": "check",
};

const UNICODE_MATH_COMMANDS: Record<string, string> = {
  "∈": "\\in ",
  "∉": "\\notin ",
  "≈": "\\approx ",
  "≤": "\\le ",
  "≥": "\\ge ",
  "≠": "\\neq ",
  "×": "\\times ",
  "÷": "\\div ",
  "·": "\\cdot ",
  "∘": "\\circ ",
  "⋯": "\\cdots ",
  "…": "\\ldots ",
  "Σ": "\\sum ",
  "∑": "\\sum ",
  "∏": "\\prod ",
  "∫": "\\int ",
  "→": "\\to ",
  "←": "\\leftarrow ",
  "↔": "\\leftrightarrow ",
  "⇒": "\\Rightarrow ",
  "⇔": "\\Leftrightarrow ",
  "∼": "\\sim ",
  "~": "\\sim ",
  "±": "\\pm ",
  "∓": "\\mp ",
  "⊙": "\\odot ",
  "∂": "\\partial ",
  "∇": "\\nabla ",
  "∞": "\\infty ",
  "∝": "\\propto ",
  "≡": "\\equiv ",
  "≃": "\\simeq ",
  "≪": "\\ll ",
  "≫": "\\gg ",
  "∪": "\\cup ",
  "∩": "\\cap ",
  "⊂": "\\subset ",
  "⊆": "\\subseteq ",
  "∀": "\\forall ",
  "∃": "\\exists ",
  "∅": "\\varnothing ",
  "−": "-",
  "‖": "\\| ",
  "∥": "\\| ",
  "√": "\\surd ",
  "⟨": "\\langle ",
  "⟩": "\\rangle ",
  "°": "^{\\circ}",
  "%": "\\%",
  "#": "\\#",
  "α": "\\alpha ",
  "β": "\\beta ",
  "γ": "\\gamma ",
  "δ": "\\delta ",
  "ε": "\\varepsilon ",
  "ϵ": "\\epsilon ",
  "ζ": "\\zeta ",
  "η": "\\eta ",
  "θ": "\\theta ",
  "ι": "\\iota ",
  "κ": "\\kappa ",
  "λ": "\\lambda ",
  "μ": "\\mu ",
  "ν": "\\nu ",
  "ξ": "\\xi ",
  "π": "\\pi ",
  "ρ": "\\rho ",
  "σ": "\\sigma ",
  "τ": "\\tau ",
  "υ": "\\upsilon ",
  "φ": "\\varphi ",
  "ϕ": "\\phi ",
  "χ": "\\chi ",
  "ψ": "\\psi ",
  "ω": "\\omega ",
  "Γ": "\\Gamma ",
  "Δ": "\\Delta ",
  "Θ": "\\Theta ",
  "Λ": "\\Lambda ",
  "Ξ": "\\Xi ",
  "Π": "\\Pi ",
  "Φ": "\\Phi ",
  "Ψ": "\\Psi ",
  "Ω": "\\Omega ",
  "ℓ": "\\ell ",
  "ℏ": "\\hbar ",
  "ℝ": "\\mathbb{R}",
  "ℂ": "\\mathbb{C}",
  "ℕ": "\\mathbb{N}",
  "ℤ": "\\mathbb{Z}",
  "ℚ": "\\mathbb{Q}",
  "⁰": "^{0}",
  "¹": "^{1}",
  "²": "^{2}",
  "³": "^{3}",
  "⁴": "^{4}",
  "⁵": "^{5}",
  "⁶": "^{6}",
  "⁷": "^{7}",
  "⁸": "^{8}",
  "⁹": "^{9}",
  "⁺": "^{+}",
  "⁻": "^{-}",
  "⁼": "^{=}",
  "⁽": "^{(}",
  "⁾": "^{)}",
  "ⁿ": "^{n}",
  "₀": "_{0}",
  "₁": "_{1}",
  "₂": "_{2}",
  "₃": "_{3}",
  "₄": "_{4}",
  "₅": "_{5}",
  "₆": "_{6}",
  "₇": "_{7}",
  "₈": "_{8}",
  "₉": "_{9}",
  "₊": "_{+}",
  "₋": "_{-}",
  "₌": "_{=}",
  "₍": "_{(}",
  "₎": "_{)}",
};

const UNICODE_MATH_RE = new RegExp(
  Object.keys(UNICODE_MATH_COMMANDS)
    .map((ch) => ch.replace(/[.*+?^${}()|[\]\\]/g, "\\$&"))
    .join("|"),
  "g",
);

const OPERATOR_NAME_PATTERNS: Array<{ name: string; allowSubscript: boolean }> = [
  { name: "Softmax", allowSubscript: false },
  { name: "softmax", allowSubscript: false },
  { name: "GELU", allowSubscript: false },
  { name: "ReLU", allowSubscript: false },
  { name: "SiLU", allowSubscript: false },
  { name: "GAP", allowSubscript: false },
  { name: "Conv", allowSubscript: true },
  { name: "Linear", allowSubscript: false },
  { name: "Dropout", allowSubscript: false },
  { name: "TopK", allowSubscript: false },
  { name: "Router", allowSubscript: false },
  { name: "NoiseProj", allowSubscript: false },
  { name: "Softplus", allowSubscript: false },
  { name: "softplus", allowSubscript: false },
  { name: "AdaptiveAvgPool2d", allowSubscript: false },
  { name: "irfft2", allowSubscript: false },
  { name: "rfft2", allowSubscript: false },
  { name: "fftfreq", allowSubscript: false },
  { name: "einsum", allowSubscript: false },
  { name: "GroupNorm", allowSubscript: true },
  { name: "FFT", allowSubscript: false },
  { name: "curl", allowSubscript: false },
  { name: "div", allowSubscript: false },
  { name: "grad", allowSubscript: false },
  { name: "norm", allowSubscript: false },
  { name: "exp", allowSubscript: false },
  { name: "log", allowSubscript: false },
  { name: "sin", allowSubscript: false },
  { name: "cos", allowSubscript: false },
  { name: "tan", allowSubscript: false },
  { name: "max", allowSubscript: false },
  { name: "min", allowSubscript: false },
];

/**
 * 把旧稿的 Unicode/TeX 混合写法转成 KaTeX 源码。
 * 仅对已经识别为公式的片段调用，不要对整段正文调用。
 */
export function plainMathToLatex(raw: string): string {
  let tex = raw.normalize("NFD").replace(/([A-Za-z])([\u0300-\u036f]+)/g, (_m, base: string, marks: string) => {
    for (const mark of Array.from(marks)) {
      const command = ACCENT_COMMANDS[mark];
      if (command) return `\\${command}{${base}}`;
    }
    return base;
  });

  tex = tex.replace(UNICODE_MATH_RE, (ch) => UNICODE_MATH_COMMANDS[ch] || ch);

  // 变量名/下标：u_proj → u_{proj}，batch_size_global → batch_{size\_global}。
  tex = tex.replace(
    /(?<![\\A-Za-z0-9])([A-Za-z][A-Za-z0-9]*)(['′]*)((?:_[A-Za-z0-9\u0370-\u03ff]+(?:,[A-Za-z0-9\u0370-\u03ff]+)*)+)/g,
    (_m, base: string, prime: string, suffix: string) => {
      const parts = suffix.slice(1).split("_");
      return `${base}${prime}_{${parts.join("\\_")}}`;
    },
  );
  // 重音命令或已经加花括号后的下标，例如 \hat{u}_proj、\rho _n。
  tex = tex.replace(/(?<!\\)_([A-Za-z0-9\u0370-\u03ff]+(?:,[A-Za-z0-9\u0370-\u03ff]+)*)/g, "_{$1}");
  tex = tex.replace(/(?<!\\)\^([A-Za-z0-9\u0370-\u03ff]+)/g, "^{$1}");

  tex = tex.replace(/(?<![A-Za-z\\])R\s*\^/g, "\\mathbb{R}^");
  tex = tex.replace(/(?<![A-Za-z\\])C\s*\^/g, "\\mathbb{C}^");

  for (const { name, allowSubscript } of OPERATOR_NAME_PATTERNS) {
    const suffix = allowSubscript ? "(?![A-Za-z])" : "(?![A-Za-z_])";
    tex = tex.replace(new RegExp(`(?<![A-Za-z\\\\])${name}${suffix}`, "g"), `\\operatorname{${name}}`);
  }

  tex = tex.replace(/[\u3000]+/g, "\\quad ");
  return tex.trim();
}
