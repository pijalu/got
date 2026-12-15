// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package artifact_test

import (
	"bytes"
	"crypto/sha1"
	"encoding/hex"
	"testing"

	"github.com/anacrolix/torrent/bencode"
	"github.com/anacrolix/torrent/metainfo"

	"github.com/pijalu/got/internal/artifact"
)

func FuzzParseMetainfoDoesNotPanic(f *testing.F) {
	v1Piece := sha1.Sum([]byte{0})
	legacy := metainfo.Info{Name: "got-1.bundle", Length: 1, PieceLength: artifact.PieceLengthFloor, Pieces: v1Piece[:]}
	root, err := hex.DecodeString(hybridVectors[0].root)
	if err != nil {
		f.Fatal(err)
	}
	hybrid := legacy
	hybrid.MetaVersion = 2
	hybrid.FileTree = metainfo.FileTree{File: metainfo.FileTreeFile{Length: 1, PiecesRoot: string(root)}}
	v2Only := hybrid
	v2Only.Length = 0
	v2Only.Pieces = nil
	shortRoot := hybrid
	shortRoot.FileTree.File.PiecesRoot = "short"
	for _, info := range []metainfo.Info{legacy, hybrid, v2Only, shortRoot} {
		infoBytes, err := bencode.Marshal(&info)
		if err != nil {
			f.Fatal(err)
		}
		var out bytes.Buffer
		if err := (&metainfo.MetaInfo{InfoBytes: infoBytes}).Write(&out); err != nil {
			f.Fatal(err)
		}
		f.Add(out.Bytes())
	}
	f.Add([]byte("d4:infode4:infodee"))
	f.Add([]byte("not a torrent"))
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > artifact.MaxMetainfoBytes+1 {
			t.Skip("input already exceeds the metainfo bound")
		}
		_, _ = artifact.Parse(data)
		_ = artifact.VerifyData(nil, data)
	})
}
