// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"

	"github.com/pijalu/got/internal/gotrelay"
)

func validateRelayPolicy(p NetworkPolicy) error {
	if err := validateRelayAutoPolicy(p); err != nil {
		return err
	}
	pin := strings.TrimSpace(p.RelayCertPin)
	if err := validateRelayPinSyntax(pin); err != nil {
		return err
	}
	if p.RelayEndpoint == "" {
		return validateRelayNoEndpoint(p.RelayKeyFile, pin)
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

func validateRelayPinSyntax(pin string) error {
	if pin == "" {
		return nil
	}
	if _, err := gotrelay.ParseCertPins(pin); err != nil {
		return fmt.Errorf("%w: %v", ErrBadNetworkPolicy, err)
	}
	return nil
}

func validateRelayNoEndpoint(keyFile, pin string) error {
	if keyFile != "" {
		return fmt.Errorf("%w: got-relay key file requires an endpoint", ErrBadNetworkPolicy)
	}
	if pin != "" {
		return fmt.Errorf("%w: relay cert pin requires an endpoint", ErrBadNetworkPolicy)
	}
	return nil
}

func (ov PolicyOverrides) emptyRelay() bool {
	return ov.RelayEndpoint == "" && ov.RelayKeyFile == "" && ov.RelayCertPin == "" && ov.RelayAuto == nil
}

func (ov *PolicyOverrides) applyEnvRelay() {
	if endpoint, present := os.LookupEnv(EnvRelay); present {
		ov.RelayEndpoint = strings.TrimSpace(endpoint)
		ov.ClearRelay = ov.RelayEndpoint == ""
	}
	ov.RelayKeyFile = strings.TrimSpace(os.Getenv(EnvRelayKeyFile))
	ov.applyEnvRelayPin()
	if value, present := os.LookupEnv(EnvRelayAuto); present {
		auto := envTruthy(value)
		ov.RelayAuto = &auto
	}
}

func (ov *PolicyOverrides) applyEnvRelayPin() {
	if pin, present := os.LookupEnv(EnvRelayCertPin); present {
		ov.RelayCertPin = strings.TrimSpace(pin)
		ov.ClearRelayCertPin = ov.RelayCertPin == ""
	}
}

func applyRelayPinOverrides(policy NetworkPolicy, ov PolicyOverrides) (NetworkPolicy, error) {
	if ov.ClearRelayCertPin && ov.RelayCertPin != "" {
		return NetworkPolicy{}, fmt.Errorf("%w: --relay-cert-pin cannot be both empty and %q", ErrBadNetworkPolicy, ov.RelayCertPin)
	}
	if ov.ClearRelayCertPin {
		policy.RelayCertPin = ""
	} else if ov.RelayCertPin != "" {
		policy.RelayCertPin = strings.TrimSpace(ov.RelayCertPin)
	}
	return policy, nil
}

func (ov PolicyOverrides) relayPinArgs() []string {
	if ov.ClearRelay {
		return nil
	}
	if ov.ClearRelayCertPin {
		return []string{"--relay-cert-pin="}
	}
	if ov.RelayCertPin != "" {
		return []string{"--relay-cert-pin=" + ov.RelayCertPin}
	}
	return nil
}

func relayClearConflicts(ov PolicyOverrides, saved NetworkPolicy) []string {
	if ov.ClearRelayCertPin && saved.RelayCertPin != "" {
		return []string{"a relay cert pin is configured but this request turns it off"}
	}
	return nil
}
