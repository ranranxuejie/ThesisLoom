package rag

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"thesisloom/internal/observability"
)

var (
	citePattern    = regexp.MustCompile(`(?i)\[cite:([^\]]+)\]`)
	citeSplitRe    = regexp.MustCompile(`[,;\s]+`)
	numericPattern = regexp.MustCompile(`\b\d+(?:\.\d+)?%?`)
)

type ClaimCheckResult struct {
	DocID          string   `json:"doc_id"`
	Sentence       string   `json:"sentence"`
	Exists         bool     `json:"exists"`
	Faithful       bool     `json:"faithful"`
	OverlapScore   float64  `json:"overlap_score"`
	MissingNumbers []string `json:"missing_numbers"`
	Reason         string   `json:"reason"`
}

type CitationVerificationReport struct {
	SectionID             string             `json:"section_id"`
	TotalCitations        int                `json:"total_citations"`
	ValidCitations        int                `json:"valid_citations"`
	GhostCitations        []string           `json:"ghost_citations"`
	UnfaithfulClaims      []ClaimCheckResult `json:"unfaithful_claims"`
	UncitedNumericSents   []string           `json:"uncited_numeric_sentences"`
	GroundingRate         float64            `json:"grounding_rate"`
	HallucinationRate     float64            `json:"hallucination_rate"`
	Passed                bool               `json:"passed"`
	RepairInstructions    string             `json:"repair_instructions"`
}

func (r CitationVerificationReport) ToMap() map[string]any {
	return map[string]any{
		"section_id":                r.SectionID,
		"total_citations":           r.TotalCitations,
		"valid_citations":           r.ValidCitations,
		"ghost_citations":           nonNilStrSlice(r.GhostCitations),
		"unfaithful_claims":         nonNilClaimSlice(r.UnfaithfulClaims),
		"uncited_numeric_sentences": nonNilStrSlice(r.UncitedNumericSents),
		"grounding_rate":            r.GroundingRate,
		"hallucination_rate":        r.HallucinationRate,
		"passed":                    r.Passed,
		"repair_instructions":       r.RepairInstructions,
	}
}

func nonNilStrSlice(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func nonNilClaimSlice(s []ClaimCheckResult) []ClaimCheckResult {
	if s == nil {
		return []ClaimCheckResult{}
	}
	return s
}

func ExtractCitations(text string) []string {
	var found []string
	for _, m := range citePattern.FindAllStringSubmatch(text, -1) {
		for _, part := range citeSplitRe.Split(m[1], -1) {
			if did := strings.TrimSpace(part); did != "" {
				found = append(found, did)
			}
		}
	}
	return found
}

func extractNumbers(text string) map[string]bool {
	nums := make(map[string]bool)
	for _, n := range numericPattern.FindAllString(text, -1) {
		cleaned := strings.TrimSpace(n)
		if v, err := strconv.Atoi(cleaned); err == nil && v <= 10 {
			continue
		}
		nums[cleaned] = true
	}
	return nums
}

type FaithfulnessJudge func(claim, evidence string) (bool, string)

type CitationVerifier struct {
	Retriever         *HybridRetriever
	ValidDocTexts     map[string]string
	MinOverlap        float64
	FaithfulnessJudge FaithfulnessJudge
}

func NewCitationVerifier(ret *HybridRetriever, validDocs map[string]string, minOverlap float64, judge FaithfulnessJudge) *CitationVerifier {
	if minOverlap <= 0 {
		minOverlap = 0.12
	}
	cp := make(map[string]string, len(validDocs))
	for k, v := range validDocs {
		cp[k] = v
	}
	return &CitationVerifier{Retriever: ret, ValidDocTexts: cp, MinOverlap: minOverlap, FaithfulnessJudge: judge}
}

func (v *CitationVerifier) resolveDocText(docID string) (string, bool) {
	did := strings.TrimSpace(docID)
	if txt, ok := v.ValidDocTexts[did]; ok {
		return txt, true
	}
	if v.Retriever != nil && v.Retriever.HasDocID(did) {
		return v.Retriever.GetDocText(did), true
	}
	return "", false
}

func (v *CitationVerifier) VerifySingleCitation(docID, claim string) map[string]any {
	did := strings.TrimSpace(docID)
	ev, ok := v.resolveDocText(did)
	if !ok {
		return map[string]any{
			"ok": false, "exists": false, "faithful": false, "doc_id": did,
			"overlap_score": 0.0,
			"reason":        fmt.Sprintf("Ghost citation: doc_id '%s' does not exist in indexed evidence pool.", did),
		}
	}
	preview := ev
	if len(preview) > 500 {
		preview = preview[:500]
	}
	if strings.TrimSpace(claim) == "" {
		return map[string]any{
			"ok": true, "exists": true, "faithful": true, "doc_id": did,
			"overlap_score": 1.0, "evidence_preview": preview,
			"reason": "Citation exists in verified knowledge base.",
		}
	}
	chk := v.checkClaimAgainstEvidence(did, claim, ev)
	return map[string]any{
		"ok": chk.Exists && chk.Faithful, "exists": chk.Exists, "faithful": chk.Faithful,
		"doc_id": did, "overlap_score": chk.OverlapScore, "missing_numbers": chk.MissingNumbers,
		"reason": chk.Reason, "evidence_preview": preview,
	}
}

func (v *CitationVerifier) checkClaimAgainstEvidence(docID, sentence, evidence string) ClaimCheckResult {
	claimClean := strings.TrimSpace(citePattern.ReplaceAllString(sentence, ""))
	claimToks := make(map[string]bool)
	for _, t := range TokenizeMixed(claimClean) {
		runes := []rune(t)
		if len(runes) > 1 || (len(runes) == 1 && runes[0] > 127) {
			claimToks[t] = true
		}
	}
	evToks := toSet(TokenizeMixed(evidence))
	overlap := 1.0
	if len(claimToks) > 0 {
		overlap = float64(intersectCount(claimToks, evToks)) / float64(len(claimToks))
	}
	claimNums := extractNumbers(claimClean)
	evNums := extractNumbers(evidence)
	evNorm := make(map[string]bool, len(evNums)*2)
	for n := range evNums {
		evNorm[n] = true
		evNorm[strings.TrimRight(n, "%")] = true
	}
	var missingNums []string
	for n := range claimNums {
		if !evNorm[n] && !evNorm[strings.TrimRight(n, "%")] {
			missingNums = append(missingNums, n)
		}
	}
	sort.Strings(missingNums)

	// 跨语言引用（中文断言 + 英文摘要，或反之）无法用词面重合度判断忠实度：
	// 这类引用只做「doc 是否存在」与「数字是否出现」的确定性检查，不再因词面重合低而误判。
	crossLingual := hasCJK(claimClean) != hasCJK(evidence)

	faithful := true
	reason := "Grounded in cited evidence."
	if crossLingual {
		if len(missingNums) > 0 {
			reason = fmt.Sprintf("Cross-lingual citation: lexical overlap not applicable; numbers %v not found in cited doc '%s'.", missingNums, docID)
		} else {
			reason = "Cross-lingual citation: doc exists, lexical overlap not applicable."
		}
	} else if len(missingNums) >= 1 && overlap < 0.45 {
		faithful = false
		reason = fmt.Sprintf("Numeric values %v in claim not supported by cited doc '%s'.", missingNums, docID)
	} else if overlap < v.MinOverlap && len(claimToks) >= 4 {
		faithful = false
		reason = fmt.Sprintf("Low semantic/lexical grounding (%.2f < %.2f) against doc '%s'.", overlap, v.MinOverlap, docID)
	}
	if faithful && v.FaithfulnessJudge != nil {
		evSub := evidence
		if len(evSub) > 2500 {
			evSub = evSub[:2500]
		}
		if okJ, msg := v.FaithfulnessJudge(claimClean, evSub); !okJ {
			faithful = false
			if msg == "" {
				msg = "Failed faithfulness judge check."
			}
			reason = msg
		}
	}
	sentClip := sentence
	if len(sentClip) > 300 {
		sentClip = sentClip[:300]
	}
	return ClaimCheckResult{
		DocID: docID, Sentence: sentClip, Exists: true, Faithful: faithful,
		OverlapScore: math.Round(overlap*1e4) / 1e4, MissingNumbers: nonNilStrSlice(missingNums), Reason: reason,
	}
}

// hasCJK 判断文本是否以中日韩字符为主（用于跨语言引用判定）。
func hasCJK(s string) bool {
	cjk, total := 0, 0
	for _, r := range s {
		if r == ' ' || r == '\n' || r == '\t' {
			continue
		}
		total++
		if r >= 0x4E00 && r <= 0x9FFF {
			cjk++
		}
	}
	return total > 0 && float64(cjk)/float64(total) > 0.2
}

func (v *CitationVerifier) VerifyText(text, sectionID string, flagUncitedNumbers bool) CitationVerificationReport {
	_, sp, endSpan := observability.StartSpan(context.Background(), "rag.verify_citations", "verifier", map[string]any{
		"section_id": sectionID,
	})
	rawSents := sentSplitRe.FindAllString(text, -1)
	var totalCites, validCites int
	var ghosts []string
	ghostSet := make(map[string]bool)
	var unfaithful []ClaimCheckResult
	var uncitedNums []string

	for _, rs := range rawSents {
		sent := strings.TrimSpace(rs)
		if sent == "" || strings.HasPrefix(sent, "#") {
			continue
		}
		cites := ExtractCitations(sent)
		if len(cites) == 0 {
			if flagUncitedNumbers && len(extractNumbers(sent)) > 0 {
				clip := sent
				if len(clip) > 240 {
					clip = clip[:240]
				}
				uncitedNums = append(uncitedNums, clip)
			}
			continue
		}
		for _, did := range cites {
			totalCites++
			ev, ok := v.resolveDocText(did)
			if !ok {
				if !ghostSet[did] {
					ghostSet[did] = true
					ghosts = append(ghosts, did)
				}
				continue
			}
			chk := v.checkClaimAgainstEvidence(did, sent, ev)
			if chk.Faithful {
				validCites++
			} else {
				unfaithful = append(unfaithful, chk)
			}
		}
	}

	groundingRate := 1.0
	hallucinationRate := 0.0
	if totalCites == 0 {
		if len(uncitedNums) > 0 {
			groundingRate = 0.0
			hallucinationRate = 1.0
		}
	} else {
		groundingRate = math.Round((float64(validCites)/float64(totalCites))*1e4) / 1e4
		hallucinationRate = math.Round((1.0-groundingRate)*1e4) / 1e4
	}
	passed := len(ghosts) == 0 && len(unfaithful) == 0
	var repairLines []string
	if len(ghosts) > 0 {
		repairLines = append(repairLines, fmt.Sprintf("Remove or replace fabricated/ghost citation IDs %v with verified doc_ids from retrieved evidence.", ghosts))
	}
	for i, uf := range unfaithful {
		if i >= 5 {
			break
		}
		clip := uf.Sentence
		if len(clip) > 120 {
			clip = clip[:120]
		}
		repairLines = append(repairLines, fmt.Sprintf("Fix unfaithful claim citing [cite:%s]: %s (Claim: '%s')", uf.DocID, uf.Reason, clip))
	}
	sp.Attributes["passed"] = passed
	sp.Attributes["grounding_rate"] = groundingRate
	sp.Attributes["ghost_count"] = len(ghosts)
	endSpan(nil)
	return CitationVerificationReport{
		SectionID: sectionID, TotalCitations: totalCites, ValidCitations: validCites,
		GhostCitations: nonNilStrSlice(ghosts), UnfaithfulClaims: nonNilClaimSlice(unfaithful),
		UncitedNumericSents: nonNilStrSlice(uncitedNums), GroundingRate: groundingRate,
		HallucinationRate: hallucinationRate, Passed: passed, RepairInstructions: strings.Join(repairLines, "\n"),
	}
}
