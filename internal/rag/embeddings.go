package rag

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"os"
	"strings"
	"time"

	"thesisloom/internal/httpclient"
)

type Embedder interface {
	Dim() int
	EmbedTexts(texts []string) [][]float32
	EmbedQuery(query string) []float32
}

type LocalHashEmbedder struct {
	dim int
}

func NewLocalHashEmbedder(dim int) *LocalHashEmbedder {
	if dim < 64 {
		dim = 384
	}
	return &LocalHashEmbedder{dim: dim}
}

func (e *LocalHashEmbedder) Dim() int { return e.dim }

func isPureASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] > 127 {
			return false
		}
	}
	return true
}

func (e *LocalHashEmbedder) embedSingle(text string) []float32 {
	vec := make([]float32, e.dim)
	tokens := TokenizeMixed(text)
	addFeat := func(feat string, w float32) {
		sum := sha256.Sum256([]byte(feat))
		hInt := binary.LittleEndian.Uint32(sum[:4])
		sign := float32(1.0)
		if (sum[4] & 1) == 1 {
			sign = -1.0
		}
		vec[int(hInt)%e.dim] += sign * w
	}
	for idx, tok := range tokens {
		addFeat("w:"+tok, 1.5)
		if idx+1 < len(tokens) {
			addFeat("bg:"+tok+"|"+tokens[idx+1], 1.0)
		}
		if len(tok) >= 4 && isPureASCII(tok) {
			for i := 0; i <= len(tok)-3; i++ {
				addFeat("c3:"+tok[i:i+3], 0.45)
			}
		}
	}
	l2Normalize(vec)
	return vec
}

func (e *LocalHashEmbedder) EmbedTexts(texts []string) [][]float32 {
	out := make([][]float32, len(texts))
	for i, t := range texts {
		out[i] = e.embedSingle(t)
	}
	return out
}

func (e *LocalHashEmbedder) EmbedQuery(query string) []float32 {
	return e.embedSingle(query)
}

func l2Normalize(vec []float32) {
	var sq float64
	for _, v := range vec {
		sq += float64(v) * float64(v)
	}
	norm := math.Sqrt(sq)
	if norm > 1e-9 {
		inv := float32(1.0 / norm)
		for i := range vec {
			vec[i] *= inv
		}
	}
}

func DotProduct(a, b []float32) float64 {
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	var sum float64
	for i := 0; i < n; i++ {
		sum += float64(a[i]) * float64(b[i])
	}
	return sum
}

type APIEmbedder struct {
	APIURL   string
	APIKey   string
	Model    string
	fallback *LocalHashEmbedder
	dim      int
}

func NewAPIEmbedder(apiURL, apiKey, model string, fallbackDim int) *APIEmbedder {
	if fallbackDim < 64 {
		fallbackDim = 384
	}
	u := strings.TrimSpace(apiURL)
	if u == "" {
		u = strings.TrimSpace(os.Getenv("THESISLOOM_EMBEDDING_URL"))
	}
	k := strings.TrimSpace(apiKey)
	if k == "" {
		k = strings.TrimSpace(os.Getenv("THESISLOOM_EMBEDDING_KEY"))
	}
	m := strings.TrimSpace(model)
	if m == "" {
		m = strings.TrimSpace(os.Getenv("THESISLOOM_EMBEDDING_MODEL"))
	}
	if m == "" {
		m = "text-embedding-3-small"
	}
	return &APIEmbedder{
		APIURL:   u,
		APIKey:   k,
		Model:    m,
		fallback: NewLocalHashEmbedder(fallbackDim),
		dim:      fallbackDim,
	}
}

func (e *APIEmbedder) Dim() int { return e.dim }

func (e *APIEmbedder) EmbedQuery(query string) []float32 {
	vecs := e.EmbedTexts([]string{query})
	if len(vecs) > 0 {
		return vecs[0]
	}
	return make([]float32, e.dim)
}

func (e *APIEmbedder) EmbedTexts(texts []string) [][]float32 {
	if len(texts) == 0 {
		return nil
	}
	if e.APIURL == "" || e.APIKey == "" {
		return e.fallback.EmbedTexts(texts)
	}
	rawURL := strings.TrimRight(e.APIURL, "/")
	embedURL := rawURL
	if !strings.HasSuffix(strings.ToLower(rawURL), "/embeddings") {
		embedURL = httpclient.NormalizeV1BaseURL(rawURL) + "/embeddings"
	}
	raw, _ := json.Marshal(map[string]any{"model": e.Model, "input": texts})
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, embedURL, bytes.NewReader(raw))
	if err != nil {
		return e.fallback.EmbedTexts(texts)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", httpclient.AuthHeader(e.APIKey))
	resp, err := httpclient.NewClient(embedURL, 20*time.Second).Do(req)
	if err != nil {
		return e.fallback.EmbedTexts(texts)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return e.fallback.EmbedTexts(texts)
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 8*1024*1024))
	var parsed struct {
		Data []struct {
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil || len(parsed.Data) == 0 {
		return e.fallback.EmbedTexts(texts)
	}
	vecs := make([][]float32, len(parsed.Data))
	for i, item := range parsed.Data {
		v := append([]float32(nil), item.Embedding...)
		l2Normalize(v)
		vecs[i] = v
	}
	if len(vecs[0]) > 0 {
		e.dim = len(vecs[0])
	}
	return vecs
}
