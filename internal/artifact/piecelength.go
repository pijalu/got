// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package artifact

// pieceCountTarget is the piece count a publication aims not to exceed. Twenty
// bytes of hash per piece is the metainfo cost, so 1024 pieces bound the
// descriptor while keeping piece requests fine enough to spread over a swarm:
// a payload at the bound is one 20 KiB hash list.
const pieceCountTarget = 1024

// PieceLengthFloor is the piece length every publication at or below the
// piece-count target carries, and the value every got publication has carried
// so far. Keeping the floor where it was is what makes the chooser backward
// compatible: a payload already published hashes to the same metainfo, so an
// unchanged source republishes byte-identically instead of minting a new
// info-hash. The published chunk packs are half a megabyte at the default chunk
// size, so a smaller piece would only add piece-hash overhead to a torrent that
// is already small.
const PieceLengthFloor = 256 * 1024

// ChoosePieceLength picks the piece length for a payload of size bytes: a power
// of two inside MinPieceLength..MaxPieceLength, doubling whenever the payload
// would need more than pieceCountTarget pieces. It is deterministic, which is
// required rather than convenient — the piece length is inside the info dict, so
// two publishers of the same bytes must choose the same value or their
// publications have different identities.
//
// A v1 torrent could use a non-power-of-two piece length, but a hybrid one
// cannot (BEP 52), so one choice serves both shapes.
func ChoosePieceLength(size int64) int64 {
	piece := int64(PieceLengthFloor)
	for piece < MaxPieceLength && size > piece*pieceCountTarget {
		piece *= 2
	}
	return piece
}
