package authz

import (
	_ "embed"
)

// Noto Sans is vendored under the SIL Open Font License; see fonts/OFL.txt
// and fonts/README.md for provenance and the pinned upstream checksum.
//
//go:embed fonts/NotoSans-Regular.ttf
var delegationPDFNotoSans []byte

// NewDefaultGoPDFRenderer returns a renderer backed by the repository-pinned
// Unicode font. A private copy prevents callers from mutating the embedded
// package asset. No runtime font download or filesystem path is required.
func NewDefaultGoPDFRenderer() GoPDFRenderer {
	return GoPDFRenderer{FontData: append([]byte(nil), delegationPDFNotoSans...)}
}
