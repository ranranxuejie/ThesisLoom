package rag

import (
	"crypto/sha1"
	"encoding/hex"
	"math"
	"regexp"
	"strings"
	"unicode"
)

var (
	alphaTechRe = regexp.MustCompile(`[a-z0-9]+(?:[-_][a-z0-9]+)*`)
	asciiWordRe = regexp.MustCompile(`[A-Za-z0-9_.\-]+`)
	cleanIDRe   = regexp.MustCompile(`[^A-Za-z0-9_\-]`)
)

func EstimateTokens(text string) int {
	if strings.TrimSpace(text) == "" {
		return 0
	}
	cjk := 0
	asciiChars := 0
	for _, r := range text {
		if unicode.Is(unicode.Han, r) {
			cjk++
		} else if r < 128 {
			asciiChars++
		}
	}
	asciiWords := len(asciiWordRe.FindAllString(text, -1))
	// 词法估算（适合自然语言）与字符估算（适合 JSON / base64 / 无空格长串）取较大值，
	// 避免「一整个长串只算 1 个 token」这种严重低估。
	byWords := float64(cjk)*1.3 + float64(asciiWords)*1.25
	byChars := float64(cjk)*1.3 + float64(asciiChars)*0.28
	est := int(math.Max(byWords, byChars))
	if est < 1 {
		return 1
	}
	return est
}

func TokenizeMixed(text string) []string {
	raw := strings.ToLower(text)
	tokens := make([]string, 0, 32)
	for _, tok := range alphaTechRe.FindAllString(raw, -1) {
		tokens = append(tokens, tok)
		if strings.ContainsAny(tok, "-_") {
			for _, sub := range strings.FieldsFunc(tok, func(r rune) bool { return r == '-' || r == '_' }) {
				if sub != "" {
					tokens = append(tokens, sub)
				}
			}
		}
	}
	var hanRun []rune
	flushHan := func() {
		if len(hanRun) == 0 {
			return
		}
		for _, r := range hanRun {
			tokens = append(tokens, string(r))
		}
		for i := 0; i < len(hanRun)-1; i++ {
			tokens = append(tokens, string(hanRun[i:i+2]))
		}
		hanRun = hanRun[:0]
	}
	for _, r := range raw {
		if unicode.Is(unicode.Han, r) {
			hanRun = append(hanRun, r)
		} else {
			flushHan()
		}
	}
	flushHan()
	return tokens
}

func MakeDocID(prefix, key string) string {
	clean := cleanIDRe.ReplaceAllString(key, "")
	if len(clean) > 24 {
		clean = clean[:24]
	}
	sum := sha1.Sum([]byte(key))
	digest := hex.EncodeToString(sum[:])[:8]
	if clean != "" {
		return prefix + "_" + clean + "_" + digest
	}
	return prefix + "_" + digest
}
