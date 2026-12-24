# Evidence image dimension overflow — 34-case regression matrix

**Scope:** protect the existing 40,000,000-pixel decoded-image ceiling against signed integer overflow before JPEG/PNG decode. These are 34 executable table-driven boundary cases, plus a real PNG-header regression.

| # | Case | Expected |
|---:|---|---|
| 1 | 1 × 1 | Accept dimension check |
| 2 | 6,000 × 6,000 | Accept exact 36 MP |
| 3 | 40,000,000 × 1 | Accept exact limit |
| 4 | 1 × 40,000,000 | Accept exact limit |
| 5 | 40,000,001 × 1 | Reject |
| 6 | 1 × 40,000,001 | Reject |
| 7 | 20,000 × 2,000 | Accept exact limit |
| 8 | 20,001 × 2,000 | Reject |
| 9 | 10,000 × 4,000 | Accept exact limit |
| 10 | 10,001 × 4,000 | Reject |
| 11 | 5,000 × 8,000 | Accept exact limit |
| 12 | 5,001 × 8,000 | Reject |
| 13 | 4,000 × 10,000 | Accept exact limit |
| 14 | 4,001 × 10,000 | Reject |
| 15 | 2,000 × 20,000 | Accept exact limit |
| 16 | 2,001 × 20,000 | Reject |
| 17 | 1,000 × 40,000 | Accept exact limit |
| 18 | 1,001 × 40,000 | Reject |
| 19 | 100 × 400,000 | Accept exact limit |
| 20 | 101 × 400,000 | Reject |
| 21 | 10 × 4,000,000 | Accept exact limit |
| 22 | 11 × 4,000,000 | Reject |
| 23 | 2 × 20,000,000 | Accept exact limit |
| 24 | 3 × 20,000,000 | Reject |
| 25 | Zero width | Reject |
| 26 | Zero height | Reject |
| 27 | Both dimensions zero | Reject |
| 28 | Negative width | Reject |
| 29 | Negative height | Reject |
| 30 | uint32 max × uint32 max | Reject without product overflow |
| 31 | uint32 max × 2 | Reject |
| 32 | 2 × uint32 max | Reject |
| 33 | int64 max × 2 | Reject without product overflow |
| 34 | 2 × int64 max | Reject without product overflow |

## Integration regression

- A PNG IHDR carrying maximum uint32 dimensions is rejected by the image validation path before full image decoding.
- Existing byte-size cap, detected-media allowlist, JPEG/PNG full decode, PDF structural validation, SHA-256 derivation, and scan-exact-bytes behavior remain unchanged.
- Exact-head Go API/database, Web checks, and real-API Browser E2E remain required before merge; this matrix does not substitute for CI.
