// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import "fmt"

// validateRelayAutoPolicy checks the combinations --relay-auto forbids, in the
// normative order: explicit relay settings, --advertise, loopback profile,
// offline/DHT off, then --no-announce.
func validateRelayAutoPolicy(p NetworkPolicy) error {
	if !p.RelayAuto {
		return nil
	}
	msg := ""
	switch {
	case p.RelayEndpoint != "" || p.RelayKeyFile != "" || p.RelayCertPin != "":
		msg = "relay-auto cannot be combined with --relay, --relay-key-file, or --relay-cert-pin"
	case p.Advertise != "":
		msg = "relay-auto cannot be combined with --advertise"
	case p.Profile == ProfileLoopback:
		msg = "relay-auto cannot be used with the loopback profile"
	case p.Offline():
		msg = "relay-auto requires the DHT (incompatible with --offline)"
	case p.NoAnnounce:
		msg = "relay-auto cannot be combined with --no-announce"
	}
	if msg == "" {
		return nil
	}
	return fmt.Errorf("%w: %s", ErrBadNetworkPolicy, msg)
}

// applyRelayOverrides distinguishes an unset relay from an explicit return to
// direct mode, which must remove the saved key-file path, pin, and auto-relay
// opt-in as well as the endpoint.
func applyRelayOverrides(policy NetworkPolicy, ov PolicyOverrides) (NetworkPolicy, error) {
	if ov.ClearRelay {
		if ov.RelayEndpoint != "" || ov.RelayKeyFile != "" || ov.RelayCertPin != "" {
			return NetworkPolicy{}, fmt.Errorf("%w: explicit relay disable cannot be combined with an endpoint, key file, or cert pin", ErrBadNetworkPolicy)
		}
		if ov.RelayAuto != nil && *ov.RelayAuto {
			return NetworkPolicy{}, fmt.Errorf("%w: explicit relay disable cannot be combined with --relay-auto", ErrBadNetworkPolicy)
		}
		policy.RelayEndpoint = ""
		policy.RelayKeyFile = ""
		policy.RelayCertPin = ""
		policy.RelayAuto = false
		return applyRelayAutoOverrides(policy, ov)
	}
	if ov.RelayEndpoint != "" {
		policy.RelayEndpoint = ov.RelayEndpoint
		// Naming a relay endpoint without naming --relay-auto switches a saved
		// auto policy to that named relay rather than leaving a conflict.
		if ov.RelayAuto == nil {
			policy.RelayAuto = false
		}
	}
	if ov.RelayKeyFile != "" {
		policy.RelayKeyFile = ov.RelayKeyFile
	}
	policy, err := applyRelayPinOverrides(policy, ov)
	if err != nil {
		return NetworkPolicy{}, err
	}
	return applyRelayAutoOverrides(policy, ov)
}

func applyRelayAutoOverrides(policy NetworkPolicy, ov PolicyOverrides) (NetworkPolicy, error) {
	if ov.RelayAuto != nil {
		policy.RelayAuto = *ov.RelayAuto
	}
	return policy, nil
}

// relayAutoConflict compares an explicit --relay-auto (or named --relay
// endpoint) request against the policy a running daemon already serves.
func relayAutoConflict(ov PolicyOverrides, saved NetworkPolicy) string {
	if ov.RelayAuto != nil {
		if *ov.RelayAuto == saved.RelayAuto {
			return ""
		}
		if *ov.RelayAuto {
			return "relay auto is off but this request enables it"
		}
		return "relay auto is on but this request disables it"
	}
	if ov.RelayEndpoint != "" && saved.RelayAuto {
		return "relay auto is on but this request names a relay endpoint"
	}
	return ""
}
