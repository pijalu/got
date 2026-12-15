// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"fmt"
	"net"
	"strconv"
)

func validateRelayPolicy(p NetworkPolicy) error {
	if (p.RelayEndpoint == "") != (p.RelayKeyFile == "") {
		return fmt.Errorf("%w: got-relay requires both endpoint and key file", ErrBadNetworkPolicy)
	}
	if p.RelayEndpoint == "" {
		return nil
	}
	if p.Advertise != "" {
		return fmt.Errorf("%w: got-relay cannot be combined with advertise", ErrBadNetworkPolicy)
	}
	host, portText, err := net.SplitHostPort(p.RelayEndpoint)
	if err != nil || dialableHostOf(host) == "" {
		return fmt.Errorf("%w: relay endpoint %q must be a dialable host:port", ErrBadNetworkPolicy, p.RelayEndpoint)
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port <= 0 || port > 65535 {
		return fmt.Errorf("%w: relay endpoint port %q", ErrBadNetworkPolicy, portText)
	}
	return nil
}
