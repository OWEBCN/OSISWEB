# Delegation PDF Font Selection and Integration Gate

**Status: family selected as the preferred candidate; binary asset and production integration are NOT approved or complete.**

## Preferred candidate

Use **Noto Sans Regular, static TrueType (TTF)** as the first candidate for delegation-history PDF exports.

Reasons:

- The Noto project publishes static OpenType fonts as well as variable fonts. Prefer the static face because it avoids depending on variable-font support in the PDF renderer.
- The Noto Sans family advertises Latin and Latin Extended coverage, appropriate for Indonesian text, names, punctuation, and common diacritics.
- Noto fonts are distributed under the SIL Open Font License (OFL) 1.1, which permits embedding and bundling with software when the license and copyright notice accompany redistributed font files.

Upstream references reviewed:

- Noto Sans family metadata: https://github.com/google/fonts/blob/main/ofl/notosans/METADATA.pb
- Noto static-versus-variable guidance: https://notofonts.github.io/noto-docs/website/use/
- Noto font licensing guidance: https://github.com/notofonts/get-noto
- OFL 1.1 license text: https://github.com/fontsource/font-files/blob/main/fonts/google/noto-sans/LICENSE

## Asset requirements before merge

The font asset is not yet present in this repository. Do not treat this document as permission to download an unpinned binary or to load a font at runtime from the network.

Before adding an asset:

1. Obtain a static Regular TTF from an authoritative Noto distribution/release.
2. Record the upstream release/version, immutable source URL or commit, and SHA-256 digest.
3. Verify the font is a static TrueType face accepted by the exact pinned `gopdf` version; do not assume a variable TTF is interchangeable.
4. Include the complete applicable OFL 1.1 license and Noto copyright notice alongside the binary.
5. Check the binary is within `MaxDelegationPDFFontBytes` (16 MiB).
6. Review the font's actual character map against the expected text corpus. A family-level statement of coverage is not proof that every requested glyph exists in the selected binary.

## Required renderer tests

Use the real pinned font bytes in tests (not placeholder byte strings) and verify:

- `AddTTFFontData` accepts the file and a complete PDF can be generated.
- Indonesian text, names, accented Latin characters, punctuation, and currency/date strings render without missing-glyph substitution.
- Any additional scripts explicitly supported by the selected binary are tested with representative text.
- Unsupported glyphs are handled deliberately; never silently claim full Unicode coverage.
- Output begins with a valid PDF signature, is non-empty, stays within the 8 MiB output bound, and remains readable by an independent PDF parser.
- Multi-page wrapping and pagination remain correct with the real font.
- The test suite verifies the bundled license file and expected font SHA-256 so an unreviewed asset replacement fails CI.

## Runtime integration boundary

- Keep the existing injected `FontData []byte` renderer interface.
- Load the bundled asset through an explicit application configuration path only after the deployment packaging strategy is selected. Do not assume a hosting provider, working directory, container image, or secret store.
- Do not download the font at runtime.
- Do not register or activate delegation history/export HTTP routes as part of font selection.
- The delegation feature remains disabled until the separate database trust-boundary and route-activation gates are passed.

## Current conclusion

Noto Sans Regular (static TTF) is the preferred candidate, not a verified production asset. The exact file, version, digest, glyph coverage, license bundle, and end-to-end PDF behavior remain blocking acceptance checks.
