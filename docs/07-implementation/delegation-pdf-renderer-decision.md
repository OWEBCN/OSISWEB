# Delegation PDF renderer decision

Status: selected library; production font asset and end-to-end visual verification remain open gates.

## Selected library

Use `github.com/signintech/gopdf` at `v0.40.0`.

Selection basis:

- MIT license.
- Pure Go PDF generation; no browser, headless Chromium, external service, or runtime network call.
- Supports TrueType font embedding and Unicode subfonts, including CJK text.
- The upstream v0.39.1 release addressed an out-of-bounds crash while parsing malformed TrueType cmap data.
- The upstream v0.40.0 release fixed a text-splitting infinite loop for an over-wide rune and a ToUnicode stream length issue.
- Upstream repository was active in December 2026, with v0.40.0 released on 19 December 2026.

Upstream references:
- https://github.com/signintech/gopdf
- https://github.com/signintech/gopdf/releases/tag/v0.40.0
- https://github.com/signintech/gopdf/releases/tag/v0.39.1

## Runtime contract

- `GoPDFRenderer` receives font bytes from its caller. It does not download fonts or assume a filesystem path.
- A missing font is a hard error; the renderer does not silently fall back to PDF core fonts that may corrupt non-ASCII names/reasons.
- The caller must supply a licensed TrueType font whose glyph coverage is tested against the actual supported display-name and reason character set.
- Text is rendered as plain text. Control characters and invisible Unicode formatting controls are removed; visible Unicode letters and punctuation are retained.
- The renderer enforces a 256 KiB source-text bound, 100-record maximum inherited from export orchestration, explicit page breaks, and an 8 MiB PDF output bound.
- Any layout, font, encoding, cancellation, or output-size error aborts export. The export orchestration service writes a failure audit event and does not return partial PDF bytes.
- Successful PDF bytes are returned only after the structured success audit event is persisted.

## Required before route registration

1. Select and review a specific font file, its license, provenance, and glyph coverage.
2. Add a deterministic test using that exact font asset for Indonesian text, accented Latin, combining marks, and the supported symbol set.
3. Open the generated PDF in at least two independent PDF readers and verify text extraction, page breaks, clipping, and embedded font behavior.
4. Confirm the export service uses the same allowlisted projection and filters as the history list.
5. Keep route registration and feature activation blocked until the production DB trust-boundary runbook is completed.

This decision does not select a hosting provider, font delivery mechanism, object-storage path, or production runtime configuration.


## CI visual-review artifact

The Go API CI job writes a deterministic, multi-page delegation-history PDF fixture when `OWEB_PDF_VISUAL_FIXTURE_PATH` is set. CI uploads it as the `delegation-pdf-visual-review` artifact for seven days. This artifact is a synthetic test fixture, not production data. A successful CI upload does not complete the required human visual review: inspect the PDF in at least two independent readers for clipping, wrapping, page breaks, font embedding/rendering, and text extraction, then record the review result separately.
