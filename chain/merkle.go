package chain

// Merkle root computation and merkle proof verification for LBRY blocks.
// Pure data: no I/O, no storage deps.

import (
	"bytes"
	"fmt"

	"github.com/lbryio/lbcd/chaincfg/chainhash"
	"github.com/lbryio/lbcd/wire"
)

// MerkleRoot computes the Bitcoin-style transaction merkle root over a block's
// transactions. Leaves are transaction IDs (TxHash), so a single-transaction
// block has a root equal to the coinbase txid — the txid is not hashed again.
// The root is in internal byte order; Hash.String() renders it display-reversed.
func MerkleRoot(txs []*wire.MsgTx) chainhash.Hash {
	ids := make([]chainhash.Hash, len(txs))
	for i, tx := range txs {
		ids[i] = tx.TxHash()
	}
	return MerkleRootFromIDs(ids)
}

// MerkleRootFromIDs folds a list of transaction IDs down to one root, hashing
// adjacent pairs with chainhash.DoubleHashH and duplicating an odd last node
// at each level, as Bitcoin does. An empty level yields the zero hash. The
// input slice is not modified.
func MerkleRootFromIDs(level []chainhash.Hash) chainhash.Hash {
	if len(level) == 0 {
		return chainhash.Hash{}
	}
	for len(level) > 1 {
		next := make([]chainhash.Hash, 0, (len(level)+1)/2)
		for i := 0; i < len(level); i += 2 {
			other := i + 1
			if other == len(level) {
				other = i
			}
			var pair [64]byte
			copy(pair[:32], level[i][:])
			copy(pair[32:], level[other][:])
			next = append(next, chainhash.DoubleHashH(pair[:]))
		}
		level = next
	}
	return level[0]
}

// maxMerkleBranchLen bounds a proof branch. Inclusion proofs for a tree with
// n leaves need at most ceil(log2(n)) siblings, so 32 covers trees up to 2^32
// leaves. An over-long branch cannot fold to a valid root (SHA-256 is
// preimage resistant), so the cap rejects only invalid proofs and bounds the
// work spent on untrusted explorer input.
const maxMerkleBranchLen = 32

// VerifyMerkleProof recomputes a transaction's merkle root from an explorer
// merkle proof and compares it to the header root. txid, branch nodes, and
// wantRoot are all chainhash.Hash in internal byte order — parse display-order
// strings with chainhash.NewHashFromStr, never hex.DecodeString, which does
// not reverse display order. pos is the transaction's index in the block;
// branch holds the sibling hashes from leaf level upward.
func VerifyMerkleProof(txid chainhash.Hash, pos int, branch []chainhash.Hash, wantRoot chainhash.Hash) error {
	if pos < 0 {
		return fmt.Errorf("negative tx position %d", pos)
	}
	if len(branch) > maxMerkleBranchLen {
		return fmt.Errorf("merkle branch too long: %d nodes, max %d", len(branch), maxMerkleBranchLen)
	}
	acc := txid
	for _, node := range branch {
		var pair [64]byte
		if pos%2 == 1 {
			copy(pair[:32], node[:])
			copy(pair[32:], acc[:])
		} else {
			copy(pair[:32], acc[:])
			copy(pair[32:], node[:])
		}
		acc = chainhash.DoubleHashH(pair[:])
		pos /= 2
	}
	if !bytes.Equal(acc[:], wantRoot[:]) {
		return fmt.Errorf("merkle root mismatch: computed %s want %s", acc.String(), wantRoot.String())
	}
	return nil
}
