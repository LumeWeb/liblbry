package chain

// Block header parsing for LBRY blocks. Pure data: no I/O, no storage deps.
// Built on lbcd/wire so consensus byte layout stays authoritative.

import (
	"bytes"
	"fmt"

	"github.com/lbryio/lbcd/wire"
)

// HeaderSize is the serialized LBRY block-header size in bytes.
const HeaderSize = 112

// ParseHeader decodes a raw LBRY block header of exactly HeaderSize bytes.
// Any other length is rejected before deserialization.
func ParseHeader(raw []byte) (*wire.BlockHeader, error) {
	if len(raw) != HeaderSize {
		return nil, fmt.Errorf("header length %d, want %d", len(raw), HeaderSize)
	}
	var h wire.BlockHeader
	if err := h.Deserialize(bytes.NewReader(raw)); err != nil {
		return nil, fmt.Errorf("deserialize header: %w", err)
	}
	return &h, nil
}

// HeaderInfo is a decoded block header with display-order hashes — the form
// explorers and RPCs print (byte-reversed internal order). Hash fields are
// hex strings; use chainhash.NewHashFromStr to get them back as internal
// bytes.
type HeaderInfo struct {
	Version    int32  `json:"version"`
	PrevHash   string `json:"prevHash"`
	MerkleRoot string `json:"merkleRoot"`
	Timestamp  int64  `json:"timestamp"`
	Bits       uint32 `json:"bits"`
	Nonce      uint32 `json:"nonce"`
	Hash       string `json:"hash"`
}

// NewHeaderInfo decodes a parsed header into display-order fields. The block
// hash comes from wire.BlockHeader.BlockHash (the LBRY PoW hash), which is
// what explorers list as the block hash.
func NewHeaderInfo(h *wire.BlockHeader) HeaderInfo {
	return HeaderInfo{
		Version:    h.Version,
		PrevHash:   h.PrevBlock.String(),
		MerkleRoot: h.MerkleRoot.String(),
		Timestamp:  h.Timestamp.Unix(),
		Bits:       h.Bits,
		Nonce:      h.Nonce,
		Hash:       h.BlockHash().String(),
	}
}
