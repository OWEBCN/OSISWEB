package authz

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"os"
	"testing"
)

func TestBundledDelegationPDFFontMatchesPinnedStaticAsset(t *testing.T) {
	data, err := os.ReadFile("fonts/NotoSans-Regular.ttf")
	if err != nil {
		t.Fatalf("read bundled Noto Sans font: %v", err)
	}
	if len(data) != 621572 {
		t.Fatalf("unexpected Noto Sans font size: got %d, want 621572", len(data))
	}
	sum := sha256.Sum256(data)
	const expectedSHA256 = "478c558ea716033cd60c03438f628dfa75694dcf6b5f6d505a2f05fd2b4f3823"
	if got := hex.EncodeToString(sum[:]); got != expectedSHA256 {
		t.Fatalf("bundled Noto Sans SHA-256 mismatch: got %s, want %s", got, expectedSHA256)
	}
	if len(data) < 12 || binary.BigEndian.Uint32(data[:4]) != 0x00010000 {
		t.Fatal("bundled font is not a TrueType sfnt")
	}

	numTables := int(binary.BigEndian.Uint16(data[4:6]))
	directoryEnd := 12 + numTables*16
	if numTables == 0 || directoryEnd > len(data) {
		t.Fatal("bundled font has an invalid sfnt table directory")
	}
	tables := make(map[string]bool, numTables)
	for index := 0; index < numTables; index++ {
		offset := 12 + index*16
		tag := string(data[offset : offset+4])
		tableOffset := binary.BigEndian.Uint32(data[offset+8 : offset+12])
		tableLength := binary.BigEndian.Uint32(data[offset+12 : offset+16])
		if uint64(tableOffset)+uint64(tableLength) > uint64(len(data)) {
			t.Fatalf("font table %q exceeds the file bounds", tag)
		}
		tables[tag] = true
	}
	if !tables["glyf"] || !tables["loca"] || !tables["cmap"] || !tables["head"] {
		t.Fatal("bundled static TrueType font is missing required outline or character-map tables")
	}
	if tables["fvar"] {
		t.Fatal("bundled font unexpectedly contains variable-font axes")
	}
}
