# ThesisLoom v2.0 Offline Ablation Report (Go Engine)

- Topics Evaluated: 12
- Retrieval Queries: 48

## 1. Retrieval (MRR@5)
- BM25 Only: 1
- Dense Only: 1
- Hybrid (BM25 + Dense + RRF + Rerank): 1

## 2. Citation Verifier Grounding
- Baseline Unverified Grounding Rate: 0.5 (ghost-free: 0/12)
- V2 CitationVerifier Grounding Rate: 1 (ghost-free: 12/12)

## 3. Context Engineering (65% Watermark Compactor + Pinned Ledger)
- Naive Sliding Window Retention: 0
- V2 Anti-Loss Backfill Retention: 1

## 4. Harness Loop Guard
- Duplicate Interceptions Caught: 12/12
