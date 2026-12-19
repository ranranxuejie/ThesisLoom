package graph

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"thesisloom/internal/research"
	"thesisloom/internal/verify"
)

type ClaimNode struct {
	ID          string   `json:"id"`
	SectionID   string   `json:"section_id"`
	Statement   string   `json:"statement"`
	ClaimType   string   `json:"claim_type"` // experimental | literature | general
	Status      string   `json:"status"`     // verified | weak | unverified
	Citations   []string `json:"citations,omitempty"`
	EvidenceIDs []string `json:"evidence_ids,omitempty"`
}

type EvidenceNode struct {
	ID         string `json:"id"`
	CiteKey    string `json:"cite_key"`
	PaperTitle string `json:"paper_title"`
	Excerpt    string `json:"excerpt"`
	Relation   string `json:"relation"` // SUPPORTS | EXTENDS
}

type ClaimGraph struct {
	Claims    []ClaimNode    `json:"claims"`
	Evidences []EvidenceNode `json:"evidences"`
	UpdatedAt string         `json:"updated_at"`
}

var (
	citeBracketRe = regexp.MustCompile(`(?i)(?:\\cite\{([^}]+)\}|\[(?:cite:)?([a-zA-Z0-9_,\s-]+)\])`)
	sentenceSplit = regexp.MustCompile(`[。！？.!?\n]+`)
)

func VerifySectionClaims(sectionID, content, rawMaterials string, cards []research.PaperCard) ([]ClaimNode, []EvidenceNode) {
	byKey := make(map[string]research.PaperCard, len(cards))
	for _, c := range cards {
		byKey[strings.ToLower(strings.TrimSpace(c.CiteKey))] = c
	}

	var claims []ClaimNode
	var evidences []EvidenceNode
	evSeen := make(map[string]bool)

	sentences := verify.SplitSentencesSafe(content)
	idx := 0
	for _, rawSent := range sentences {
		sent := strings.TrimSpace(rawSent)
		if len([]rune(sent)) < 18 {
			continue
		}
		if strings.HasPrefix(sent, "#") {
			continue
		}
		cites := extractCiteKeys(sent)
		hasNumeric := containsDigit(sent)
		if len(cites) == 0 && !hasNumeric {
			continue
		}
		idx++
		cid := fmt.Sprintf("%s_c%d", sectionID, idx)
		claimType := "literature"
		if hasNumeric && len(cites) == 0 {
			claimType = "experimental"
		}
		status := "unverified"
		var evIDs []string

		if claimType == "experimental" {
			if overlapWithRaw(sent, rawMaterials) {
				status = "verified"
				evID := fmt.Sprintf("ev_raw_%s", cid)
				if !evSeen[evID] {
					evSeen[evID] = true
					evidences = append(evidences, EvidenceNode{
						ID:         evID,
						CiteKey:    "raw_materials",
						PaperTitle: "User Experimental Results",
						Excerpt:    truncateStr(sent, 160),
						Relation:   "SUPPORTS",
					})
				}
				evIDs = append(evIDs, evID)
			} else {
				status = "weak"
			}
		}
		for _, ck := range cites {
			card, ok := byKey[strings.ToLower(ck)]
			if !ok {
				card, ok = fuzzyMatchCard(ck, cards)
			}
			if ok {
				status = "verified"
				evID := "ev_" + card.CiteKey
				if !evSeen[evID] {
					evSeen[evID] = true
					evidences = append(evidences, EvidenceNode{
						ID:         evID,
						CiteKey:    card.CiteKey,
						PaperTitle: card.Title,
						Excerpt:    truncateStr(card.KeyFindings, 200),
						Relation:   "SUPPORTS",
					})
				}
				evIDs = append(evIDs, evID)
			}
		}
		claims = append(claims, ClaimNode{
			ID: cid, SectionID: sectionID, Statement: truncateStr(sent, 240),
			ClaimType: claimType, Status: status, Citations: cites, EvidenceIDs: evIDs,
		})
	}
	return claims, evidences
}

func RebuildGraph(sections map[string]string, rawMaterials string, cards []research.PaperCard) ClaimGraph {
	var allClaims []ClaimNode
	var allEvidences []EvidenceNode
	seenEv := make(map[string]bool)
	for secID, text := range sections {
		cs, evs := VerifySectionClaims(secID, text, rawMaterials, cards)
		allClaims = append(allClaims, cs...)
		for _, ev := range evs {
			if !seenEv[ev.ID] {
				seenEv[ev.ID] = true
				allEvidences = append(allEvidences, ev)
			}
		}
	}
	return ClaimGraph{
		Claims:    allClaims,
		Evidences: allEvidences,
		UpdatedAt: time.Now().Format("2006-01-02T15:04:05Z07:00"),
	}
}

func extractCiteKeys(s string) []string {
	matches := citeBracketRe.FindAllStringSubmatch(s, -1)
	var out []string
	seen := make(map[string]bool)
	for _, m := range matches {
		raw := strings.TrimSpace(m[1])
		if raw == "" {
			raw = strings.TrimSpace(m[2])
		}
		for _, part := range strings.Split(raw, ",") {
			k := strings.TrimSpace(part)
			if len(k) < 3 || isPureDigits(k) || seen[k] {
				continue
			}
			seen[k] = true
			out = append(out, k)
		}
	}
	return out
}

var numRe = regexp.MustCompile(`\d+(?:\.\d+)?`)

func overlapWithRaw(sent, raw string) bool {
	if strings.TrimSpace(raw) == "" {
		return false
	}
	nums := numRe.FindAllString(sent, -1)
	if len(nums) == 0 {
		return false
	}
	for _, n := range nums {
		if len(n) >= 2 && strings.Contains(raw, n) {
			return true
		}
	}
	return false
}

func fuzzyMatchCard(cite string, cards []research.PaperCard) (research.PaperCard, bool) {
	low := strings.ToLower(cite)
	for _, c := range cards {
		if strings.Contains(strings.ToLower(c.CiteKey), low) || strings.Contains(strings.ToLower(c.Authors), low) {
			return c, true
		}
	}
	return research.PaperCard{}, false
}

func containsDigit(s string) bool {
	for _, r := range s {
		if r >= '0' && r <= '9' {
			return true
		}
	}
	return false
}

func isPureDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}

func truncateStr(s string, max int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= max {
		return string(r)
	}
	return string(r[:max]) + "..."
}
