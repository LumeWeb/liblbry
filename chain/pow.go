package chain

// LBRY proof-of-work primitives. Pure data: no I/O, no storage deps. Compact
// targets and hashes decode the same way lbcd decodes them for block
// validation, so results stay identical across callers.

import (
	"fmt"
	"math/big"

	"github.com/lbryio/lbcd/chaincfg"
	"github.com/lbryio/lbcd/chaincfg/chainhash"
	"github.com/lbryio/lbcd/wire"
)

// HashToBig reads a chainhash.Hash as a little-endian number: internal byte
// 0 is the least significant byte and byte 31 the most significant.
//
// The byte order is deliberate and not self-evident: hash types store bytes
// in internal (big-endian display-reversed) order, but the PoW comparison
// treats the same bytes as a little-endian integer, because that is how the
// mined hash compares against the compact target. Do not "fix" this by
// reversing bytes inside the hash type; reverse only inside this function.
func HashToBig(h *chainhash.Hash) *big.Int {
	buf := *h
	for i := 0; i < len(buf)/2; i++ {
		buf[i], buf[len(buf)-1-i] = buf[len(buf)-1-i], buf[i]
	}
	return new(big.Int).SetBytes(buf[:])
}

// CompactToBig decodes a compact "bits" difficulty target into a big.Int.
// Format: high byte is the exponent (bytes of significance), the low 3 bytes
// are the mantissa, bit 23 flags a negative target (never used for real
// blocks).
func CompactToBig(compact uint32) *big.Int {
	mantissa := compact & 0x007fffff
	isNegative := compact&0x00800000 != 0
	exponent := uint(compact >> 24)

	var bn *big.Int
	if exponent <= 3 {
		mantissa >>= 8 * (3 - exponent)
		bn = big.NewInt(int64(mantissa))
	} else {
		bn = big.NewInt(int64(mantissa))
		bn.Lsh(bn, 8*(exponent-3))
	}
	if isNegative {
		bn = bn.Neg(bn)
	}
	return bn
}

// BigToCompact encodes a target back into compact "bits" form. It is the
// inverse of CompactToBig for targets that fit the encoding exactly; a
// mantissa whose top bit is set is shifted down and the exponent bumped, as
// in Bitcoin's SetCompact, so a round trip can lose up to one mantissa byte
// of precision (compare encoded bits, not decoded targets, when exactness
// matters).
func BigToCompact(n *big.Int) uint32 {
	if n.Sign() == 0 {
		return 0
	}
	neg := n.Sign() < 0
	m := new(big.Int).Abs(n)
	exponent := uint(len(m.Bytes()))
	var mantissa uint32
	if exponent <= 3 {
		mantissa = uint32(m.Bits()[0]) << (8 * (3 - exponent))
	} else {
		t := new(big.Int).Set(m)
		mantissa = uint32(t.Rsh(t, 8*(exponent-3)).Bits()[0])
	}
	if mantissa&0x00800000 != 0 {
		mantissa >>= 8
		exponent++
	}
	compact := uint32(exponent<<24) | mantissa
	if neg {
		compact |= 0x00800000
	}
	return compact
}

// VerifyPoW checks a single header's proof of work against the caller's chain
// params: its LBRY PoW hash must be less than or equal to the target decoded
// from its own Bits, and the target must not exceed params.PowLimit. Pass
// &chaincfg.MainNetParams or &chaincfg.TestNet3Params; nil params is an error.
//
// This is a per-header check, not a difficulty-adjustment check — it does not
// verify that Bits follows the retarget rule. Use VerifyDifficulty for that.
func VerifyPoW(params *chaincfg.Params, h *wire.BlockHeader) error {
	if params == nil || params.PowLimit == nil {
		return fmt.Errorf("missing chain params or pow limit")
	}
	target := CompactToBig(h.Bits)
	if target.Sign() <= 0 {
		return fmt.Errorf("invalid target: bits %08x", h.Bits)
	}
	if target.Cmp(params.PowLimit) > 0 {
		return fmt.Errorf("target above pow limit: bits %08x", h.Bits)
	}
	pow := h.BlockPoWHash()
	if HashToBig(&pow).Cmp(target) > 0 {
		return fmt.Errorf("insufficient pow: hash %s target %x", pow, target)
	}
	return nil
}
