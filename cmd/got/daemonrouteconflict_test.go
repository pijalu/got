// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestDaemonStatusJSONOmitsZeroRouteConflicts(t *testing.T) {
	zero, err := json.Marshal(daemonStatusJSON{RelayEndpoint: "127.0.0.1:7443", RelayConnected: true})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(zero), "relayRouteConflicts") {
		t.Fatalf("zero conflict count must stay omitted from status JSON: %s", zero)
	}
	withConflict, err := json.Marshal(daemonStatusJSON{
		RelayEndpoint: "127.0.0.1:7443", RelayConnected: true, RelayRouteConflicts: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(withConflict), `"relayRouteConflicts":2`) {
		t.Fatalf("active route conflicts missing from status JSON: %s", withConflict)
	}
}
