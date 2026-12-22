package chain

import (
	"math/big"
	"strings"
	"testing"

	"github.com/lbryio/lbcd/chaincfg"
	"github.com/lbryio/lbcd/chaincfg/chainhash"
)

// TestVerifyPoWGenesis checks the genesis header against its own Bits, and
// that a target above the mainnet pow limit is rejected.
func TestVerifyPoWGenesis(t *testing.T) {
	h := chaincfg.MainNetParams.GenesisBlock.Header
	if err := VerifyPoW(&chaincfg.MainNetParams, &h); err != nil {
		t.Fatal(err)
	}
	bad := h
	// 0x207fffff: exponent 32, mantissa 0x7fffff, sign flag clear, so the
	// target is positive and far above the mainnet pow limit.
	bad.Bits = 0x207fffff
	err := VerifyPoW(&chaincfg.MainNetParams, &bad)
	if err == nil {
		t.Fatal("target above pow limit accepted")
	}
	if !strings.Contains(err.Error(), "pow limit") {
		t.Fatalf("expected the pow-limit rejection, got: %v", err)
	}
	zero := h
	zero.Bits = 0
	if err := VerifyPoW(&chaincfg.MainNetParams, &zero); err == nil {
		t.Fatal("zero target accepted")
	}
}

// TestVerifyPoWUsesProvidedParams catches a regression to implicit mainnet
// params: the pow limit must come from the caller's chain params, so a custom
// limit accepts a target mainnet rejects.
func TestVerifyPoWUsesProvidedParams(t *testing.T) {
	h := chaincfg.MainNetParams.GenesisBlock.Header
	bad := h
	bad.Bits = 0x207fffff // target ~8.4e90, above the mainnet limit
	if err := VerifyPoW(&chaincfg.MainNetParams, &bad); err == nil || !strings.Contains(err.Error(), "pow limit") {
		t.Fatalf("mainnet should reject target above pow limit, got %v", err)
	}
	custom := &chaincfg.Params{PowLimit: new(big.Int).Lsh(big.NewInt(1), 320)}
	if err := VerifyPoW(custom, &bad); err != nil {
		t.Fatalf("custom pow limit should accept target: %v", err)
	}
}

// TestCompactToBigKnownVector checks a hand-built compact encoding both ways:
// target 256 encodes as 0x02010000 (exponent 2, mantissa 0x010000).
func TestCompactToBigKnownVector(t *testing.T) {
	want := big.NewInt(256)
	if got := CompactToBig(0x02010000); got.Cmp(want) != 0 {
		t.Errorf("CompactToBig(0x02010000) = %s, want %s", got, want)
	}
	if got := BigToCompact(want); got != 0x02010000 {
		t.Errorf("BigToCompact(256) = %#08x, want 0x02010000", got)
	}
}

// TestCompactBigRoundTrip checks the encode/decode inverse over real values:
// the pow limit and every fixture header's Bits must round-trip unchanged.
func TestCompactBigRoundTrip(t *testing.T) {
	values := []uint32{BigToCompact(chaincfg.MainNetParams.PowLimit)}
	hdrs, _ := loadFixtureHeaders(t)
	for _, h := range hdrs {
		values = append(values, h.Bits)
	}
	for _, bits := range values {
		if got := BigToCompact(CompactToBig(bits)); got != bits {
			t.Errorf("round trip %#08x -> %#08x", bits, got)
		}
	}
}

// TestHashToBigByteOrder pins the documented little-endian reading: internal
// byte 0 is least significant, byte 31 most significant.
func TestHashToBigByteOrder(t *testing.T) {
	var low chainhash.Hash
	low[0] = 1
	if got := HashToBig(&low); got.Sign() != 1 || got.Cmp(big.NewInt(1)) != 0 {
		t.Errorf("byte0=1 gave %s, want 1", got)
	}

	var high chainhash.Hash
	high[31] = 1
	want := new(big.Int).Lsh(big.NewInt(1), 8*31)
	if got := HashToBig(&high); got.Cmp(want) != 0 {
		t.Errorf("byte31=1 gave %s, want %s", got, want)
	}
}
