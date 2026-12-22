package chain

// LBRY difficulty adjustment (retarget) rules. Pure data: no I/O, no storage
// deps. lbcd has the same rule in blockchain/difficulty.go, but its retarget
// logic is a method on *BlockChain that pulls storage dependencies with it,
// so the rule is copied here rather than imported.

import (
	"fmt"
	"math/big"
	"time"

	"github.com/lbryio/lbcd/chaincfg"
	"github.com/lbryio/lbcd/wire"
)

// CalcNextRequiredBits implements LBRY's per-block difficulty retarget against
// the caller's chain params (e.g. &chaincfg.MainNetParams or
// &chaincfg.TestNet3Params). LBRY sets TargetTimespan == TargetTimePerBlock on
// both nets, so the retarget interval is one block; the parent and the block
// before it are enough history. Any other interval is unsupported and returns
// an error rather than guessing.
func CalcNextRequiredBits(params *chaincfg.Params, parent, first *wire.BlockHeader) (uint32, error) {
	if params == nil || params.PowLimit == nil {
		return 0, fmt.Errorf("missing chain params or pow limit")
	}
	target := int64(params.TargetTimespan / time.Second)
	perBlock := int64(params.TargetTimePerBlock / time.Second)
	if target <= 0 || perBlock <= 0 {
		return 0, fmt.Errorf("invalid retarget timespans")
	}
	blocksBack := target / perBlock
	if blocksBack != 1 {
		return 0, fmt.Errorf("unsupported retarget interval %d blocks", blocksBack)
	}

	actual := parent.Timestamp.Unix() - first.Timestamp.Unix()
	adjusted := target + (actual-target)/8
	minRetarget := target - target/8
	maxRetarget := target + target/2
	if adjusted < minRetarget {
		adjusted = minRetarget
	} else if adjusted > maxRetarget {
		adjusted = maxRetarget
	}

	oldTarget := CompactToBig(parent.Bits)
	if oldTarget.Sign() <= 0 {
		return 0, fmt.Errorf("non-positive parent target: bits %08x", parent.Bits)
	}
	newTarget := new(big.Int).Mul(oldTarget, big.NewInt(adjusted))
	newTarget.Div(newTarget, big.NewInt(target))
	if newTarget.Cmp(params.PowLimit) > 0 {
		newTarget.Set(params.PowLimit)
	}
	return BigToCompact(newTarget), nil
}

// VerifyDifficulty checks the expected Bits for every header that has enough
// predecessors, and returns the number of headers actually checked. Chain params
// come from the caller, like CalcNextRequiredBits. The first blocksBack+1
// headers cannot be checked and are skipped.
func VerifyDifficulty(params *chaincfg.Params, headers []*wire.BlockHeader) (int, error) {
	if params == nil || params.PowLimit == nil {
		return 0, fmt.Errorf("missing chain params or pow limit")
	}
	target := int64(params.TargetTimespan / time.Second)
	perBlock := int64(params.TargetTimePerBlock / time.Second)
	if target <= 0 || perBlock <= 0 {
		return 0, fmt.Errorf("invalid retarget timespans")
	}
	blocksBack := int(target / perBlock)
	if blocksBack < 1 {
		return 0, fmt.Errorf("invalid retarget interval")
	}
	checked := 0
	for i := blocksBack + 1; i < len(headers); i++ {
		want, err := CalcNextRequiredBits(params, headers[i-1], headers[i-1-blocksBack])
		if err != nil {
			return checked, err
		}
		if headers[i].Bits != want {
			return checked, fmt.Errorf("height index %d: bits %08x want %08x",
				i, headers[i].Bits, want)
		}
		checked++
	}
	return checked, nil
}
