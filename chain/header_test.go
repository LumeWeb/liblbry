package chain

import (
	"bytes"
	"os"
	"testing"

	"github.com/lbryio/lbcd/chaincfg"
	"github.com/lbryio/lbcd/wire"
)

// loadFixtureHeaders parses the copied mainnet header pack (heights starting
// at 145000) with ParseHeader. The fixture is 11 real headers, 1232 bytes.
func loadFixtureHeaders(t *testing.T) ([]*wire.BlockHeader, [][]byte) {
	t.Helper()
	raw, err := os.ReadFile("testdata/headers-145000.bin")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	if len(raw)%HeaderSize != 0 {
		t.Fatalf("fixture length %d not a multiple of %d", len(raw), HeaderSize)
	}
	hdrs := make([]*wire.BlockHeader, 0, len(raw)/HeaderSize)
	raws := make([][]byte, 0, len(raw)/HeaderSize)
	for i := 0; i+HeaderSize <= len(raw); i += HeaderSize {
		h, err := ParseHeader(raw[i : i+HeaderSize])
		if err != nil {
			t.Fatalf("parse header %d: %v", i/HeaderSize, err)
		}
		hdrs = append(hdrs, h)
		raws = append(raws, raw[i:i+HeaderSize])
	}
	return hdrs, raws
}

// TestParseHeaderRejectsBadLength keeps the exact-size contract: anything but
// HeaderSize bytes is rejected before deserialization.
func TestParseHeaderRejectsBadLength(t *testing.T) {
	for _, n := range []int{0, 1, HeaderSize - 1, HeaderSize + 1} {
		if _, err := ParseHeader(make([]byte, n)); err == nil {
			t.Errorf("length %d accepted, want error", n)
		}
	}
}

// TestFixtureHeadersRoundTrip checks that serializing a parsed fixture header
// reproduces the original bytes exactly.
func TestFixtureHeadersRoundTrip(t *testing.T) {
	_, raws := loadFixtureHeaders(t)
	for i, raw := range raws {
		h, err := ParseHeader(raw)
		if err != nil {
			t.Fatalf("parse header %d: %v", i, err)
		}
		var buf bytes.Buffer
		if err := h.Serialize(&buf); err != nil {
			t.Fatalf("serialize header %d: %v", i, err)
		}
		if buf.Len() != HeaderSize || !bytes.Equal(buf.Bytes(), raw) {
			t.Errorf("header %d round trip mismatch (%d bytes)", i, buf.Len())
		}
	}
}

// TestFixtureHeadersLinkByPrevHash checks each header's block hash against the
// next header's PrevBlock field. A broken hash or byte-order slip breaks the
// link.
func TestFixtureHeadersLinkByPrevHash(t *testing.T) {
	hdrs, _ := loadFixtureHeaders(t)
	if len(hdrs) < 2 {
		t.Fatalf("need at least two headers, got %d", len(hdrs))
	}
	for i := 0; i < len(hdrs)-1; i++ {
		got := hdrs[i].BlockHash()
		if !bytes.Equal(got[:], hdrs[i+1].PrevBlock[:]) {
			t.Errorf("header %d hash %s does not match next PrevBlock", i, got)
		}
	}
}

// TestFixtureHeadersHaveValidPoW checks every fixture header against its own
// Bits target. The fixture comes from a verified scan range, so all pass.
func TestFixtureHeadersHaveValidPoW(t *testing.T) {
	hdrs, _ := loadFixtureHeaders(t)
	for i, h := range hdrs {
		if err := VerifyPoW(&chaincfg.MainNetParams, h); err != nil {
			t.Errorf("header %d: %v", i, err)
		}
	}
}

// TestNewHeaderInfoDisplayOrder checks that PrevHash rendering matches the
// previous header's Hash string, so display conversion agrees with wire.
func TestNewHeaderInfoDisplayOrder(t *testing.T) {
	hdrs, _ := loadFixtureHeaders(t)
	infos := make([]HeaderInfo, len(hdrs))
	for i, h := range hdrs {
		infos[i] = NewHeaderInfo(h)
	}
	for i := 1; i < len(infos); i++ {
		if infos[i].PrevHash != infos[i-1].Hash {
			t.Errorf("header %d PrevHash %s != previous Hash %s", i, infos[i].PrevHash, infos[i-1].Hash)
		}
	}
	// Timestamp and Bits must survive decoding unchanged.
	for i, h := range hdrs {
		if infos[i].Bits != h.Bits || infos[i].Nonce != h.Nonce {
			t.Errorf("header %d: bits/nonce mismatch", i)
		}
		if infos[i].Timestamp != h.Timestamp.Unix() {
			t.Errorf("header %d: timestamp mismatch", i)
		}
	}
}
