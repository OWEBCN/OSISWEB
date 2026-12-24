# Secretariat Register workspace — delivery acceptance matrix

Scope: existing period-scoped correspondence and document metadata registers. This matrix describes delivered UI behavior and its real-API validation; it does not approve physical document storage or download.

| # | Acceptance unit | Implementation / evidence |
|---:|---|---|
| 1 | Load correspondence from selected active Secretariat period | Existing no-store period-scoped API |
| 2 | Load document metadata from the same period | Existing no-store period-scoped API |
| 3 | Search correspondence by reference number | Client-side filtered register |
| 4 | Search correspondence by subject | Client-side filtered register |
| 5 | Search correspondence by counterparty | Client-side filtered register |
| 6 | Search correspondence by status | Client-side filtered register |
| 7 | Filter incoming correspondence | Direction selector |
| 8 | Filter outgoing correspondence | Direction selector |
| 9 | Inclusive correspondence start-date filter | Date-from selector |
| 10 | Inclusive correspondence end-date filter | Date-to selector with min bound |
| 11 | Sort correspondence newest first | Date descending |
| 12 | Sort correspondence oldest first | Date ascending |
| 13 | Sort correspondence by subject | Locale-aware A–Z |
| 14 | Sort correspondence by reference number | Locale-aware ordering |
| 15 | Show total correspondence count | Register summary |
| 16 | Show incoming count | Register summary |
| 17 | Show outgoing count | Register summary |
| 18 | Reset correspondence search and filters | Unified reset action |
| 19 | Export only visible correspondence rows | Filter-aware CSV export |
| 20 | Neutralize spreadsheet formula-leading correspondence cells | CSV formula guard |
| 21 | Quote embedded CSV delimiters and quotes | RFC-style cell quoting |
| 22 | Include UTF-8 BOM for spreadsheet compatibility | CSV byte prefix |
| 23 | Use CRLF record separators | CSV serialization |
| 24 | Search document title | Client-side filtered register |
| 25 | Search document category | Client-side filtered register |
| 26 | Search document description | Client-side filtered register |
| 27 | Filter documents by categories present in current period data | Derived category selector |
| 28 | Sort documents by title | Locale-aware A–Z |
| 29 | Sort documents by category then title | Deterministic secondary sort |
| 30 | Sort documents newest first | Created timestamp ordering |
| 31 | Show document count and filtered count | Register summary |
| 32 | Reset document search/category/sort | Unified reset action |
| 33 | Export only visible document rows | Filter-aware CSV export |
| 34 | Neutralize spreadsheet formula-leading document cells | CSV formula guard |
| 35 | Display version number and filename | Existing version API projection |
| 36 | Display version media type | Existing version API projection |
| 37 | Display recorded byte size when present | Existing version API projection |
| 38 | Display recorded timestamp | Existing version API projection |
| 39 | Display checksum and metadata note when present | Existing version API projection |
| 40 | Explicitly distinguish metadata version from uploaded file | UI copy and documentation |
| 41 | Keep API permissions period-scoped | Existing `secretariat.correspondence.*` and `secretariat.documents.*` |
| 42 | Keep private collection reads no-store | Existing API response contract |
| 43 | Do not expose storage object IDs or download URLs | Existing API response allowlist |
| 44 | Exercise correspondence and document exports through real browser | New PostgreSQL-backed E2E |
| 45 | Verify formula neutralization in downloaded CSV | New E2E inspects both downloads |

## Explicit exclusions

- No physical file upload, malware scanning, private file download, object storage, R2, or hosting configuration.
- No new permissions, role grants, schema, retention policy, or document approval lifecycle.
- Existing correspondence and document APIs remain authoritative; client filters do not widen the server result set.
