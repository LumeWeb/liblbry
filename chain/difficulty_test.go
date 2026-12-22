package chain

import (
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/lbryio/lbcd/chaincfg"
	"github.com/lbryio/lbcd/wire"
)

// TestVerifyDifficultyRealHeaders runs the retarget rule over the real
// fixture: every checkable header must match, and a corrupted Bits must fail.
func TestVerifyDifficultyRealHeaders(t *testing.T) {
	headers, _ := loadFixtureHeaders(t)
	checked, err := VerifyDifficulty(&chaincfg.MainNetParams, headers)
	if err != nil {
		t.Fatal(err)
	}
	if checked != len(headers)-2 {
		t.Fatalf("checked %d of %d", checked, len(headers))
	}

	headers[5].Bits ^= 1
	if _, err := VerifyDifficulty(&chaincfg.MainNetParams, headers); err == nil {
		t.Fatal("corrupt Bits accepted")
	}
}

// newHeaderWith makes a header carrying bits and a unix timestamp, enough for
// the retarget arithmetic.
func newHeaderWith(bits uint32, unix int64) *wire.BlockHeader {
	return &wire.BlockHeader{
		Bits:      bits,
		Timestamp: time.Unix(unix, 0),
	}
}

// TestCalcNextRequiredBitsOnTargetTime checks that a block arriving exactly on
// the target timespan leaves the difficulty unchanged.
func TestCalcNextRequiredBitsOnTargetTime(t *testing.T) {
	target := int64(chaincfg.MainNetParams.TargetTimespan / time.Second)
	perBlock := int64(chaincfg.MainNetParams.TargetTimePerBlock / time.Second)
	if target/perBlock != 1 {
		t.Skipf("retarget interval changed: %d blocks", target/perBlock)
	}

	bits := chaincfg.MainNetParams.GenesisBlock.Header.Bits
	parent := newHeaderWith(bits, 1000000)
	first := newHeaderWith(bits, 1000000-target) // actual == target

	got, err := CalcNextRequiredBits(&chaincfg.MainNetParams, parent, first)
	if err != nil {
		t.Fatal(err)
	}
	if got != bits {
		t.Errorf("on-target retarget changed bits %#08x -> %#08x", bits, got)
	}
}

// TestCalcNextRequiredBitsFastBlock checks that blocks arriving too quickly
// raise difficulty (target shrinks) to exactly the clamped one-eighth minimum.
// The comparison is on encoded bits, not decoded targets: compact encoding
// drops up to one mantissa byte when its top bit is set (Bitcoin SetCompact
// behavior), so a round trip through BigToCompact/CompactToBig can land just
// below the exact target.
func TestCalcNextRequiredBitsFastBlock(t *testing.T) {
	target := int64(chaincfg.MainNetParams.TargetTimespan / time.Second)
	bits := chaincfg.MainNetParams.GenesisBlock.Header.Bits
	parent := newHeaderWith(bits, 1000000)
	first := newHeaderWith(bits, 999999) // actual == 1s, far below target

	got, err := CalcNextRequiredBits(&chaincfg.MainNetParams, parent, first)
	if err != nil {
		t.Fatal(err)
	}
	if got == bits {
		t.Fatal("fast block left difficulty unchanged")
	}

	oldTarget := CompactToBig(bits)
	minRetarget := target - target/8
	want := BigToCompact(new(big.Int).Div(new(big.Int).Mul(oldTarget, big.NewInt(minRetarget)), big.NewInt(target)))
	if got != want {
		t.Errorf("fast block bits %#08x want clamped minimum %#08x", got, want)
	}
	if CompactToBig(got).Cmp(oldTarget) >= 0 {
		t.Errorf("fast block did not raise difficulty: %#08x -> %#08x", bits, got)
	}
}

// TestCalcNextRequiredBitsSlowBlockClampsAtPowLimit checks that blocks arriving
// far too slowly cannot push the target above the pow limit. Starting from a
// genesis-difficulty parent (target == pow limit), any slowdown clamps back to
// the same bits.
func TestCalcNextRequiredBitsSlowBlockClampsAtPowLimit(t *testing.T) {
	target := int64(chaincfg.MainNetParams.TargetTimespan / time.Second)
	bits := chaincfg.MainNetParams.GenesisBlock.Header.Bits
	parent := newHeaderWith(bits, 1000000)
	first := newHeaderWith(bits, 1000000-target*100) // actual == 100x target

	got, err := CalcNextRequiredBits(&chaincfg.MainNetParams, parent, first)
	if err != nil {
		t.Fatal(err)
	}
	if got != bits {
		t.Errorf("slow block clamped to wrong bits: %#08x want %#08x", got, bits)
	}
}

// TestCalcNextRequiredBitsRejectsNonPositiveParentTarget catches removal of the
// parent-target guard: a malformed parent (zero mantissa or sign-flagged bits)
// must be rejected instead of yielding expected Bits that VerifyDifficulty
// could accept for an equally malformed child.
func TestCalcNextRequiredBitsRejectsNonPositiveParentTarget(t *testing.T) {
	first := &wire.BlockHeader{Bits: 0x1f00ffff, Timestamp: time.Now()}
	cases := []struct {
		name string
		bits uint32
	}{
		{"zero bits", 0},
		{"sign-flagged negative target", 0x01800000},
	}
	for _, tc := range cases {
		parent := &wire.BlockHeader{Bits: tc.bits, Timestamp: first.Timestamp.Add(time.Hour)}
		_, err := CalcNextRequiredBits(&chaincfg.MainNetParams, parent, first)
		if err == nil || !strings.Contains(err.Error(), "non-positive parent target") {
			t.Errorf("%s: expected rejection of parent bits %08x, got %v", tc.name, tc.bits, err)
		}
	}
}

// TestCalcNextRequiredBitsUsesProvidedParams catches a regression to implicit
// mainnet constants: the retarget interval must come from the caller's params.
func TestCalcNextRequiredBitsUsesProvidedParams(t *testing.T) {
	params := &chaincfg.Params{
		PowLimit:           chaincfg.MainNetParams.PowLimit,
		TargetTimespan:     300 * time.Second,
		TargetTimePerBlock: 150 * time.Second,
	}
	parent := &wire.BlockHeader{Bits: 0x1f00ffff, Timestamp: time.Now()}
	first := &wire.BlockHeader{Bits: 0x1f00ffff, Timestamp: parent.Timestamp.Add(-time.Hour)}
	if _, err := CalcNextRequiredBits(params, parent, first); err == nil || !strings.Contains(err.Error(), "unsupported retarget interval") {
		t.Fatalf("expected unsupported interval error, got %v", err)
	}
}

// TestVerifyDifficultyTestNetParams runs the real fixture over testnet params:
// the testnet chain params are accepted and behave per their own constants.
func TestVerifyDifficultyTestNetParams(t *testing.T) {
	headers, _ := loadFixtureHeaders(t)
	checked, err := VerifyDifficulty(&chaincfg.TestNet3Params, headers)
	if err != nil {
		t.Fatalf("testnet verify: %v", err)
	}
	if checked == 0 {
		t.Fatal("expected some checked headers")
	}
}

// TestCalcNextRequiredBitsRejectsInvalidTimespans catches the division-by-zero
// panic on partially-built params: a TargetTimePerBlock that truncates to zero
// whole seconds (zero or sub-second) must be an error, not a crash. Both
// retarget entry points share the defect and are covered.
func TestCalcNextRequiredBitsRejectsInvalidTimespans(t *testing.T) {
	parent := &wire.BlockHeader{Bits: 0x1f00ffff, Timestamp: time.Now()}
	first := &wire.BlockHeader{Bits: 0x1f00ffff, Timestamp: parent.Timestamp.Add(-time.Hour)}
	cases := []struct {
		name   string
		params *chaincfg.Params
	}{
		{"zero timespans", &chaincfg.Params{PowLimit: chaincfg.MainNetParams.PowLimit}},
		{"sub-second per-block", &chaincfg.Params{
			PowLimit:           chaincfg.MainNetParams.PowLimit,
			TargetTimespan:     150 * time.Second,
			TargetTimePerBlock: 500 * time.Millisecond,
		}},
	}
	for _, tc := range cases {
		if _, err := CalcNextRequiredBits(tc.params, parent, first); err == nil || !strings.Contains(err.Error(), "invalid retarget") {
			t.Errorf("%s: CalcNextRequiredBits expected invalid-retarget error, got %v", tc.name, err)
		}
		if _, err := VerifyDifficulty(tc.params, []*wire.BlockHeader{parent}); err == nil || !strings.Contains(err.Error(), "invalid retarget") {
			t.Errorf("%s: VerifyDifficulty expected invalid-retarget error, got %v", tc.name, err)
		}
	}
}
