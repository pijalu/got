// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"fmt"
	"net"
	"strconv"
)

func validateProxyPolicy(p NetworkPolicy) error {
	if (p.ProxyEndpoint == "") != (p.ProxyKeyFile == "") {
		return fmt.Errorf("%w: got-proxy requires both endpoint and key file", ErrBadNetworkPolicy)
	}
	if p.ProxyEndpoint == "" {
		return nil
	}
	if p.Advertise != "" {
		return fmt.Errorf("%w: got-proxy cannot be combined with advertise", ErrBadNetworkPolicy)
	}
	host, portText, err := net.SplitHostPort(p.ProxyEndpoint)
	if err != nil || dialableHostOf(host) == "" {
		return fmt.Errorf("%w: proxy endpoint %q must be a dialable host:port", ErrBadNetworkPolicy, p.ProxyEndpoint)
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port <= 0 || port > 65535 {
		return fmt.Errorf("%w: proxy endpoint port %q", ErrBadNetworkPolicy, portText)
	}
	return nil
}
