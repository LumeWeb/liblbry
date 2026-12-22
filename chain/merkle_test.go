package chain

import (
	"strings"
	"testing"

	"github.com/lbryio/lbcd/chaincfg/chainhash"
	"github.com/lbryio/lbcd/wire"
)

// dummyTx builds a transaction with one input and one output so TxHash is
// well-defined without a chain fixture.
func dummyTx(seed byte) *wire.MsgTx {
	tx := &wire.MsgTx{}
	tx.TxIn = []*wire.TxIn{{PreviousOutPoint: wire.OutPoint{Index: ^uint32(0)}}}
	tx.TxOut = []*wire.TxOut{{Value: int64(seed), PkScript: []byte{seed}}}
	return tx
}

func hashOfByte(b byte) chainhash.Hash {
	var h chainhash.Hash
	h[0] = b
	return h
}

// TestMerkleRootSingleTx checks the one-tx case. Leaves are transaction IDs,
// so a single-transaction block's root is the coinbase txid itself — not its
// hash.
func TestMerkleRootSingleTx(t *testing.T) {
	tx := dummyTx(1)
	id := tx.TxHash()
	if got := MerkleRoot([]*wire.MsgTx{tx}); got != id {
		t.Errorf("single-tx root %s want coinbase txid %s", got, id)
	}
	if got := MerkleRootFromIDs([]chainhash.Hash{id}); got != id {
		t.Errorf("single-id root %s want %s", got, id)
	}
}

// TestMerkleRootTwoTxs checks the pair case against a hand-built level:
// DoubleHashH(txidA || txidB) over the transactions' own ids.
func TestMerkleRootTwoTxs(t *testing.T) {
	txA, txB := dummyTx(0xaa), dummyTx(0xbb)
	a, b := txA.TxHash(), txB.TxHash()

	var pair [64]byte
	copy(pair[:32], a[:])
	copy(pair[32:], b[:])
	want := chainhash.DoubleHashH(pair[:])

	if got := MerkleRoot([]*wire.MsgTx{txA, txB}); got != want {
		t.Errorf("two-tx root %s want %s", got, want)
	}
	if got := MerkleRootFromIDs([]chainhash.Hash{a, b}); got != want {
		t.Errorf("two-id root %s want %s", got, want)
	}
}

// TestMerkleRootOddDuplication checks a three-tx tree against hand-built
// levels, including the duplicated odd node at level 1:
// level0 = [a, b, c] -> level1 = [H(a||b), H(c||c)] -> root = H(level1).
func TestMerkleRootOddDuplication(t *testing.T) {
	a, b, c := hashOfByte(0xaa), hashOfByte(0xbb), hashOfByte(0xcc)

	var ab [64]byte
	copy(ab[:32], a[:])
	copy(ab[32:], b[:])
	abHash := chainhash.DoubleHashH(ab[:])

	var cc [64]byte
	copy(cc[:32], c[:])
	copy(cc[32:], c[:]) // odd last node duplicated
	ccHash := chainhash.DoubleHashH(cc[:])

	var rootPair [64]byte
	copy(rootPair[:32], abHash[:])
	copy(rootPair[32:], ccHash[:])
	want := chainhash.DoubleHashH(rootPair[:])

	if got := MerkleRootFromIDs([]chainhash.Hash{a, b, c}); got != want {
		t.Errorf("odd-count root %s want %s", got, want)
	}
}

// TestVerifyMerkleProofRejectsOverlongBranch catches removal of the branch
// cap: an over-long branch from untrusted explorer input must be rejected
// before folding work is spent, not folded into a root mismatch.
func TestVerifyMerkleProofRejectsOverlongBranch(t *testing.T) {
	txid, err := chainhash.NewHashFromStr("722b652c3404e554c5dad34db6c008204890f7906fc1de0fc1ff3aa2ae0ce5ac")
	if err != nil {
		t.Fatal(err)
	}
	branch := make([]chainhash.Hash, 33) // one past maxMerkleBranchLen
	for i := range branch {
		branch[i] = chainhash.Hash{}
	}
	err = VerifyMerkleProof(*txid, 0, branch, chainhash.Hash{})
	if err == nil || !strings.Contains(err.Error(), "too long") {
		t.Fatalf("expected over-long branch rejection, got %v", err)
	}
}

// TestVerifyMerkleProofRealVector checks a real mainnet proof: block 2244900,
// tx 722b652c... at position 0, with its explorer branch and header root.
func TestVerifyMerkleProofRealVector(t *testing.T) {
	txid, err := chainhash.NewHashFromStr("722b652c3404e554c5dad34db6c008204890f7906fc1de0fc1ff3aa2ae0ce5ac")
	if err != nil {
		t.Fatal(err)
	}
	hexBranch := []string{
		"5ad611795b89e416a140daaabfc87de85b3cb3c12574bd6f3f273e2443de6f75",
		"4ecca382d4fc22db736fa44a0fc91d98bb34532ad566c4640852162b5ea7cd33",
		"2e2e93f75b37d1862b402abadc49b8e3810c587a386316c1a48896f54c080248",
		"94deeb9c2220131b55ff385dda3ad0f200f6c337cbb97a4a36ff99702c53eaaf",
		"f7d5028ab7aab4768c725be91c1f373953b4c16274f6ef917dc1fc29718509a3",
		"abb9a453e34f9f95f7eb2e90ae00a16a6c582b952e556f5c215e34b3af3a8899",
	}
	branch := make([]chainhash.Hash, len(hexBranch))
	for i, s := range hexBranch {
		h, err := chainhash.NewHashFromStr(s)
		if err != nil {
			t.Fatalf("branch %d: %v", i, err)
		}
		branch[i] = *h
	}
	root, err := chainhash.NewHashFromStr("5b0f68584baf8989b36b9b61123eff97c82801d5689a4ab92be575cb238b0f3f")
	if err != nil {
		t.Fatal(err)
	}

	if err := VerifyMerkleProof(*txid, 0, branch, *root); err != nil {
		t.Fatal(err)
	}
	badRoot := *root
	badRoot[0] ^= 1
	if err := VerifyMerkleProof(*txid, 0, branch, badRoot); err == nil {
		t.Fatal("expected mismatch")
	}
}

// TestVerifyMerkleProofSingleTxEmptyBranch checks that an empty branch proves
// only the identity: root must equal the txid itself.
func TestVerifyMerkleProofSingleTxEmptyBranch(t *testing.T) {
	txid := hashOfByte(0x42)
	if err := VerifyMerkleProof(txid, 0, nil, txid); err != nil {
		t.Fatalf("identity proof rejected: %v", err)
	}
	other := hashOfByte(0x43)
	if err := VerifyMerkleProof(txid, 0, nil, other); err == nil {
		t.Fatal("mismatched root accepted")
	}
}

// TestVerifyMerkleProofNegativePos rejects a negative position instead of
// folding it as an even index.
func TestVerifyMerkleProofNegativePos(t *testing.T) {
	txid := hashOfByte(0x42)
	if err := VerifyMerkleProof(txid, -1, nil, txid); err == nil {
		t.Fatal("negative pos accepted")
	}
}
