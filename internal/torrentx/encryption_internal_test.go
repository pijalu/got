// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx

import (
	"testing"

	"github.com/anacrolix/torrent"
)

// TestClientConfigMapsEveryEncryptionPolicy pins the three modes on the library
// config the peer actually runs: prefer obfuscates but accepts a plaintext peer,
// require refuses one, and disable turns the obfuscated handshake off altogether.
func TestClientConfigMapsEveryEncryptionPolicy(t *testing.T) {
	cases := []struct {
		name    string
		policy  EncryptionPolicy
		want    torrent.HeaderObfuscationPolicy
		display string
	}{
		{name: "prefer", policy: EncryptionPrefer, display: "prefer",
			want: torrent.HeaderObfuscationPolicy{Preferred: true, RequirePreferred: false}},
		{name: "require", policy: EncryptionRequire, display: "require",
			want: torrent.HeaderObfuscationPolicy{Preferred: true, RequirePreferred: true}},
		{name: "disable", policy: EncryptionDisable, display: "disable",
			want: torrent.HeaderObfuscationPolicy{Preferred: false, RequirePreferred: false}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := clientConfigFor(PeerConfig{DataDir: t.TempDir()})
			if want := (torrent.HeaderObfuscationPolicy{Preferred: true}); cfg.HeaderObfuscationPolicy != want {
				t.Fatalf("an unset policy mapped to %+v, want the library default %+v",
					cfg.HeaderObfuscationPolicy, want)
			}
			cfg = clientConfigFor(PeerConfig{DataDir: t.TempDir(), Encryption: tc.policy})
			if cfg.HeaderObfuscationPolicy != tc.want {
				t.Errorf("%s mapped to %+v, want %+v", tc.name, cfg.HeaderObfuscationPolicy, tc.want)
			}
			if tc.policy.String() != tc.display {
				t.Errorf("%d prints %q, want %q", tc.policy, tc.policy.String(), tc.display)
			}
		})
	}
}

// TestPeerReportsTheEncryptionPolicyItRuns pins the effective policy readback:
// status reports what the client was started with, which is the resolved
// policy and not the operator's request.
func TestPeerReportsTheEncryptionPolicyItRuns(t *testing.T) {
	peer, err := OpenPeer(PeerConfig{DataDir: t.TempDir(), ListenAddr: "127.0.0.1:0", Encryption: EncryptionRequire})
	if err != nil {
		t.Fatalf("OpenPeer: %v", err)
	}
	t.Cleanup(func() { _ = peer.Close() })
	if got := peer.EncryptionPolicy(); got != EncryptionRequire {
		t.Fatalf("peer reports encryption %q, want require", got)
	}
}
