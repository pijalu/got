// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package publish

import (
	"fmt"
	"path/filepath"
	"sync"
	"testing"

	"github.com/pijalu/got/internal/state"
)

func TestNextPublishSequenceCases(t *testing.T) {
	repoID := "got1repoA"
	dir := t.TempDir()
	writePtr := func(name, body string) string {
		p := filepath.Join(dir, name)
		txWrite(t, p, body, 0o644)
		return p
	}
	sameRepoPtr := func(seq int) string {
		return writePtr(fmt.Sprintf("same-%d.json", seq), fmt.Sprintf(`{"format":1,"repository":%q,"sequence":%d}`, repoID, seq))
	}
	cases := []struct {
		name string
		prev *state.Publisher
		file string
		want int64
	}{
		{"nil prev missing pointer", nil, filepath.Join(dir, "missing.json"), 1},
		{"state seq 5 missing pointer", &state.Publisher{Sequence: 5}, filepath.Join(dir, "missing.json"), 6},
		{"state 1 pointer 3 same repo", &state.Publisher{Sequence: 1}, sameRepoPtr(3), 4},
		{"state 5 pointer 2 same repo", &state.Publisher{Sequence: 5}, sameRepoPtr(2), 6},
		{"pointer equal to state", &state.Publisher{Sequence: 4}, sameRepoPtr(4), 5},
		{"foreign repo pointer ignored", &state.Publisher{Sequence: 1},
			writePtr("other.json", `{"repository":"got1other","sequence":99}`), 2},
		{"corrupt pointer ignored", &state.Publisher{Sequence: 2}, writePtr("corrupt.json", `{not json`), 3},
		{"non-positive pointer seq ignored", &state.Publisher{Sequence: 2}, sameRepoPtr(0), 3},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := nextPublishSequence(tc.file, tc.prev, repoID); got != tc.want {
				t.Fatalf("nextPublishSequence = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestConcurrentPublishesSerializeSequences(t *testing.T) {
	ctx := txIntContext(t)
	repoDir, gitDir := txIntRepo(t)

	const n = 3
	results := make(chan *Result, n)
	errs := make(chan error, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := Publish(ctx, txIntOpts(repoDir))
			if err != nil {
				errs <- err
				return
			}
			results <- res
		}()
	}
	wg.Wait()
	close(results)
	close(errs)
	seen := map[int64]bool{}
	for err := range errs {
		t.Errorf("concurrent Publish error: %v", err)
	}
	for res := range results {
		seen[res.Sequence] = true
		t.Cleanup(res.Seeder.Close)
	}
	for seq := int64(1); seq <= n; seq++ {
		if !seen[seq] {
			t.Fatalf("sequence %d missing from concurrent publishes: %v", seq, seen)
		}
	}
	if rec, err := state.LoadPublisher(state.PublisherDir(gitDir)); err != nil || rec.Sequence != n {
		t.Fatalf("final state.json sequence = %+v err %v, want %d", rec, err, n)
	}
}
