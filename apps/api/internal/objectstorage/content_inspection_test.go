package objectstorage

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"
)

func TestInspectContentDetectsPDFAndCalculatesSHA256(t *testing.T) {
	body := []byte("%PDF-1.7\n1 0 obj\n<<>>\nendobj\n%%EOF")
	got, err := InspectContent(body, []string{"application/pdf"})
	if err != nil {
		t.Fatal(err)
	}
	if got.MediaType != "application/pdf" {
		t.Fatalf("media type = %q, want application/pdf", got.MediaType)
	}
	if len(got.SHA256) != 64 {
		t.Fatalf("SHA-256 has invalid length/value: %q", got.SHA256)
	}
	if got.Size != int64(len(body)) {
		t.Fatalf("size = %d, want %d", got.Size, len(body))
	}
}

func TestInspectContentRejectsBrowserMIMEImpersonation(t *testing.T) {
	body := []byte("<html><body>not a PDF</body></html>")
	_, err := InspectContent(body, []string{"application/pdf"})
	if !errors.Is(err, ErrMediaTypeRejected) {
		t.Fatalf("error = %v, want ErrMediaTypeRejected", err)
	}
}

func TestInspectContentRequiresExplicitAllowlist(t *testing.T) {
	if _, err := InspectContent([]byte("content"), nil); err == nil {
		t.Fatal("expected missing allowlist error")
	}
	if _, err := InspectContent([]byte("content"), []string{"not a media type"}); err == nil {
		t.Fatal("expected malformed allowlist entry error")
	}
}

func TestInspectContentRejectsEmptyObject(t *testing.T) {
	_, err := InspectContent(nil, []string{"text/plain"})
	if !errors.Is(err, ErrEmptyObject) {
		t.Fatalf("error = %v, want ErrEmptyObject", err)
	}
}

func TestInspectContentNormalizesAllowlistParametersAndCase(t *testing.T) {
	body := []byte("plain text evidence")
	got, err := InspectContent(body, []string{"TEXT/PLAIN; charset=utf-8"})
	if err != nil {
		t.Fatal(err)
	}
	if got.MediaType != "text/plain" || len(got.SHA256) != 64 || strings.Contains(got.SHA256, " ") {
		t.Fatalf("unexpected inspection result: %#v", got)
	}
}


func TestInspectEvidenceContentEnforcesApprovedPDFPolicy(t *testing.T) {
	body := minimalValidPDF()
	got, err := InspectEvidenceContent(body)
	if err != nil {
		t.Fatal(err)
	}
	if got.MediaType != "application/pdf" || got.Size != int64(len(body)) || len(got.SHA256) != 64 {
		t.Fatalf("unexpected inspected evidence: %+v", got)
	}
}

func TestInspectEvidenceContentRejectsUnsupportedAndSpoofedContent(t *testing.T) {
	for name, body := range map[string][]byte{
		"html renamed as pdf": []byte("<html>not a PDF</html>"),
		"plain text":          []byte("just a note"),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := InspectEvidenceContent(body); !errors.Is(err, ErrMediaTypeRejected) {
				t.Fatalf("error = %v, want ErrMediaTypeRejected", err)
			}
		})
	}
}

func TestInspectEvidenceContentRejectsMalformedPNG(t *testing.T) {
	// PNG signature is recognizable, but the payload is not a decodable image.
	body := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 0x00}
	if _, err := InspectEvidenceContent(body); !errors.Is(err, ErrMediaTypeRejected) {
		t.Fatalf("error = %v, want malformed image rejection", err)
	}
}

func TestInspectEvidenceContentRejectsEmptyAndOversizedFiles(t *testing.T) {
	if _, err := InspectEvidenceContent(nil); !errors.Is(err, ErrEmptyObject) {
		t.Fatalf("empty error = %v, want ErrEmptyObject", err)
	}
	oversized := make([]byte, MaxEvidenceFileBytes+1)
	if _, err := InspectEvidenceContent(oversized); !errors.Is(err, ErrObjectTooLarge) {
		t.Fatalf("oversized error = %v, want ErrObjectTooLarge", err)
	}
}

func TestInspectEvidenceContentAcceptsExactlyFiveMillionBytesWhenContentIsValid(t *testing.T) {
	// PDF trailing whitespace is valid; retain the valid cross-reference section.
	body := minimalValidPDF()
	body = append(body, bytesRepeat(' ', int(MaxEvidenceFileBytes)-len(body))...)
	if _, err := InspectEvidenceContent(body); err != nil {
		t.Fatalf("5,000,000-byte PDF should be within policy: %v", err)
	}
}

func TestInspectEvidenceContentRejectsMalformedPDFStructure(t *testing.T) {
	valid := minimalValidPDF()
	cases := map[string][]byte{
		"missing EOF": []byte(strings.Replace(string(valid), "%%EOF", "", 1)),
		"missing startxref": []byte(strings.Replace(string(valid), "startxref", "startref", 1)),
		"wrong xref offset": []byte(strings.Replace(string(valid), fmt.Sprintf("startxref\n%d", strings.Index(string(valid), "xref")), "startxref\n1", 1)),
		"missing trailer root": []byte(strings.Replace(string(valid), "/Root 1 0 R", "/Info 1 0 R", 1)),
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := InspectEvidenceContent(body); !errors.Is(err, ErrMediaTypeRejected) {
				t.Fatalf("error = %v, want ErrMediaTypeRejected", err)
			}
		})
	}
}

func minimalValidPDF() []byte {
	var b strings.Builder
	b.WriteString("%PDF-1.7\n")
	objectOffset := b.Len()
	b.WriteString("1 0 obj\n<< /Type /Catalog >>\nendobj\n")
	xrefOffset := b.Len()
	b.WriteString("xref\n0 2\n0000000000 65535 f \n")
	fmt.Fprintf(&b, "%010d 00000 n \n", objectOffset)
	b.WriteString("trailer\n<< /Size 2 /Root 1 0 R >>\nstartxref\n")
	fmt.Fprintf(&b, "%d\n%%%%EOF\n", xrefOffset)
	return []byte(b.String())
}

func bytesRepeat(value byte, count int) []byte {
	out := make([]byte, count)
	for i := range out {
		out[i] = value
	}
	return out
}


func TestInspectEvidenceContentAcceptsValidJPEGAndPNG(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 220, G: 30, B: 40, A: 255})
	img.Set(1, 0, color.RGBA{R: 20, G: 180, B: 60, A: 255})
	img.Set(0, 1, color.RGBA{R: 30, G: 70, B: 210, A: 255})
	img.Set(1, 1, color.RGBA{R: 240, G: 200, B: 20, A: 255})

	tests := []struct {
		name      string
		mediaType string
		encode    func(*bytes.Buffer) error
	}{
		{
			name:      "jpeg",
			mediaType: "image/jpeg",
			encode: func(out *bytes.Buffer) error {
				return jpeg.Encode(out, img, &jpeg.Options{Quality: 90})
			},
		},
		{
			name:      "png",
			mediaType: "image/png",
			encode: func(out *bytes.Buffer) error {
				return png.Encode(out, img)
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var body bytes.Buffer
			if err := tc.encode(&body); err != nil {
				t.Fatalf("encode valid image: %v", err)
			}
			got, err := InspectEvidenceContent(body.Bytes())
			if err != nil {
				t.Fatalf("InspectEvidenceContent(valid %s): %v", tc.mediaType, err)
			}
			if got.MediaType != tc.mediaType {
				t.Fatalf("media type = %q, want %q", got.MediaType, tc.mediaType)
			}
			if got.Size != int64(body.Len()) || len(got.SHA256) != 64 {
				t.Fatalf("unexpected inspection metadata: %+v", got)
			}
		})
	}
}


func TestInspectEvidenceContentRejectsOversizedImageDimensions(t *testing.T) {
	// A valid PNG IHDR can be inspected without allocating its decoded bitmap.
	// 10,000 x 10,000 exceeds MaxEvidenceImagePixels by more than 2x.
	body := pngHeaderWithDimensions(10_000, 10_000)
	if _, err := InspectEvidenceContent(body); !errors.Is(err, ErrMediaTypeRejected) {
		t.Fatalf("oversized image dimensions error = %v, want ErrMediaTypeRejected", err)
	}
}

func TestEvidenceImageDimensionsWithinLimitBoundaries(t *testing.T) {
	maxUint32 := int64(^uint32(0))
	maxInt64 := int64(^uint64(0) >> 1)
	cases := []struct {
		name string
		width, height int64
		want bool
	}{
		{"single pixel", 1, 1, true},
		{"exact limit square root", 6_000, 6_000, true},
		{"exact limit wide", 40_000_000, 1, true},
		{"exact limit tall", 1, 40_000_000, true},
		{"one over wide", 40_000_001, 1, false},
		{"one over tall", 1, 40_000_001, false},
		{"20k by 2k", 20_000, 2_000, true},
		{"20k plus one by 2k", 20_001, 2_000, false},
		{"10k by 4k", 10_000, 4_000, true},
		{"10k plus one by 4k", 10_001, 4_000, false},
		{"5k by 8k", 5_000, 8_000, true},
		{"5k plus one by 8k", 5_001, 8_000, false},
		{"4k by 10k", 4_000, 10_000, true},
		{"4k plus one by 10k", 4_001, 10_000, false},
		{"2k by 20k", 2_000, 20_000, true},
		{"2k plus one by 20k", 2_001, 20_000, false},
		{"1k by 40k", 1_000, 40_000, true},
		{"1k plus one by 40k", 1_001, 40_000, false},
		{"100 by 400k", 100, 400_000, true},
		{"101 by 400k", 101, 400_000, false},
		{"10 by 4m", 10, 4_000_000, true},
		{"11 by 4m", 11, 4_000_000, false},
		{"2 by 20m", 2, 20_000_000, true},
		{"3 by 20m", 3, 20_000_000, false},
		{"zero width", 0, 1, false},
		{"zero height", 1, 0, false},
		{"both zero", 0, 0, false},
		{"negative width", -1, 1, false},
		{"negative height", 1, -1, false},
		{"uint32 product overflow", maxUint32, maxUint32, false},
		{"uint32 wide overflow", maxUint32, 2, false},
		{"uint32 tall overflow", 2, maxUint32, false},
		{"int64 product overflow", maxInt64, 2, false},
		{"int64 reverse product overflow", 2, maxInt64, false},
	}
	if len(cases) < 30 { t.Fatalf("dimension boundary matrix has %d cases, want at least 30", len(cases)) }
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := evidenceImageDimensionsWithinLimit(tc.width, tc.height); got != tc.want {
				t.Fatalf("evidenceImageDimensionsWithinLimit(%d,%d) = %v, want %v", tc.width, tc.height, got, tc.want)
			}
		})
	}
}

func TestValidateEvidenceImageRejectsOverflowSizedPNGBeforeDecode(t *testing.T) {
	body := pngHeaderWithDimensions(^uint32(0), ^uint32(0))
	if err := validateEvidenceImage(body, "image/png"); err == nil {
		t.Fatal("expected image dimension overflow to be rejected before full decode")
	}
}

func pngHeaderWithDimensions(width, height uint32) []byte {
	const pngSignature = "\x89PNG\r\n\x1a\n"
	chunk := make([]byte, 4+4+13+4)
	binary.BigEndian.PutUint32(chunk[0:4], 13)
	copy(chunk[4:8], "IHDR")
	binary.BigEndian.PutUint32(chunk[8:12], width)
	binary.BigEndian.PutUint32(chunk[12:16], height)
	chunk[16] = 8  // bit depth
	chunk[17] = 2  // truecolor RGB
	chunk[18] = 0  // compression
	chunk[19] = 0  // filter
	chunk[20] = 0  // no interlace
	binary.BigEndian.PutUint32(chunk[21:25], crc32.ChecksumIEEE(chunk[4:21]))
	return append([]byte(pngSignature), chunk...)
}
