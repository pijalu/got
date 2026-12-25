// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"errors"
	"flag"
	"os"
	"strings"

	"github.com/pijalu/got/internal/daemon"
	"github.com/pijalu/got/internal/dhtx"
	"github.com/pijalu/got/internal/swarm"
)

// networkFlags is the daemon's swarm/DHT/announce policy surface: --profile,
// --listen, --bootstrap, --offline, and --no-announce
// on `daemon start`. Only flags the operator actually named are explicit,
// which is what lets a later start reload the saved policy untouched while an
// explicit replacement wins field by field.
type networkFlags struct {
	profile        string
	listen         string
	bootstrap      string
	offline        bool
	noAnnounce     bool
	localDiscovery bool
	superSeed      bool
	advertise      string
	relay          string
	relayKey       string
	relayCertPin   string
	relayAuto      bool
	webseedListen  string
	metricsListen  string
	blocklist      string
	encryption     string
}

// registerNetworkFlags adds the daemon network policy flags to a flag set
// and returns the handle that reads them back as explicit overrides.
func registerNetworkFlags(fs *flag.FlagSet) *networkFlags {
	f := &networkFlags{}
	f.register(fs)
	return f
}

// register adds the network policy flags to one flag set.
func (f *networkFlags) register(fs *flag.FlagSet) {
	fs.StringVar(&f.profile, "profile", "",
		"swarm posture: internet (default: public listener, discovery on) or loopback (host-only, no discovery; or GOT_DAEMON_PROFILE)")
	fs.StringVar(&f.listen, "listen", "",
		"swarm listen address for the daemon (default the profile's: :0 for internet, 127.0.0.1:0 for loopback)")
	fs.StringVar(&f.bootstrap, "bootstrap", "",
		"comma-separated DHT nodes to start from instead of the public routers (default GOT_DHT_BOOTSTRAP)")
	fs.BoolVar(&f.offline, "offline", false,
		"run the daemon with no discovery at all: no DHT node, no public routers")
	fs.BoolVar(&f.noAnnounce, "no-announce", false,
		"seed without announcing peers or trackers; the signed name item is unaffected")
	fs.BoolVar(&f.localDiscovery, "local-discovery", false,
		"discover peers on the local network only (BEP 14 multicast, default off; or GOT_LSD=1): announces got's non-private torrents to every machine on the LAN, so it broadcasts where nothing else does")
	fs.BoolVar(&f.superSeed, "super-seed", false,
		"seed as a BEP 16 initial seeder (default off; or GOT_SUPER_SEED=1): each peer is offered one piece at a time, so one publisher uploads each piece about once; slower in a small swarm, where consumers wait their turn")
	fs.StringVar(&f.advertise, "advertise", "",
		"announce this address instead of the automatic one (default GOT_ADVERTISE): your static public IP when the router forward is configured by hand")
	fs.StringVar(&f.relay, "relay", "", "got-relay endpoint for outbound publisher reachability (default GOT_RELAY; explicit --relay= disables saved relay configuration)")
	fs.StringVar(&f.relayKey, "relay-key-file", "", "32-byte got-relay publisher key file for a private relay (default GOT_RELAY_KEY_FILE; contents are never logged)")
	fs.StringVar(&f.relayCertPin, "relay-cert-pin", "", "SHA-256 pin of got-relay leaf certificate DER (hex, sha256:<hex>, or comma-separated pins; default GOT_RELAY_CERT_PIN; explicit --relay-cert-pin= removes a saved pin)")
	fs.BoolVar(&f.relayAuto, "relay-auto", false,
		"discover public keyless got-relay exits on the DHT relay directory when no public direct address is proven (default GOT_RELAY_AUTO; explicit --relay-auto=false disables saved relay auto)")
	fs.StringVar(&f.webseedListen, "webseed-listen", "",
		"serve the staged artifacts over HTTP at this host:port (default off, or GOT_WEBSEED_LISTEN): an explicit host is required and a wildcard is refused, because a webseed publishes artifacts to whoever can reach the address; explicit --webseed-listen= turns a saved origin off")
	fs.StringVar(&f.metricsListen, "metrics-listen", "",
		"serve a Prometheus text-format scrape endpoint at /metrics on this host:port, or on a bare port which binds loopback (default off, or GOT_METRICS_LISTEN): a wildcard host is refused, and an explicit --metrics-listen= turns a saved endpoint off")
	fs.StringVar(&f.blocklist, "blocklist", "",
		"file of IP addresses and ranges the daemon refuses to dial or accept (default off, or GOT_BLOCKLIST): one entry per line, as an address, a CIDR range, or a PeerGuardian label:first-last range; explicit --blocklist= turns a saved blocklist off")
	fs.StringVar(&f.encryption, "encryption", "",
		"BitTorrent header obfuscation posture: prefer (default), require, or disable (default GOT_ENCRYPTION): require refuses a peer whose handshake is not obfuscated, disable offers plaintext first")
}

// overrides folds the parsed flags into explicit daemon.PolicyOverrides,
// using fs.Visit to tell "explicitly given" from "left at its default" for
// the boolean switches.
func (f *networkFlags) overrides(fs *flag.FlagSet) daemon.PolicyOverrides {
	var ov daemon.PolicyOverrides
	if f.profile != "" {
		ov.Profile = f.profile
	}
	if f.listen != "" {
		ov.Listen = f.listen
	}
	if nodes := swarm.SplitList(f.bootstrap); len(nodes) > 0 {
		ov.Bootstrap = nodes
	}
	set := make(map[string]struct{})
	fs.Visit(func(fl *flag.Flag) { set[fl.Name] = struct{}{} })
	f.applyBoolOverrides(&ov, set)
	f.applyAddressOverrides(&ov, set)
	return ov
}

// applyBoolOverrides records the boolean switches that were given explicitly:
// fs.Visit is the only thing that separates --local-discovery=false from the
// switch never having been named.
func (f *networkFlags) applyBoolOverrides(ov *daemon.PolicyOverrides, set map[string]struct{}) {
	if _, ok := set["offline"]; ok {
		offline := f.offline
		ov.Offline = &offline
	}
	if _, ok := set["no-announce"]; ok {
		noAnnounce := f.noAnnounce
		ov.NoAnnounce = &noAnnounce
	}
	if _, ok := set["local-discovery"]; ok {
		localDiscovery := f.localDiscovery
		ov.LocalDiscovery = &localDiscovery
	}
	if _, ok := set["super-seed"]; ok {
		superSeed := f.superSeed
		ov.SuperSeed = &superSeed
	}
	if _, ok := set["relay-auto"]; ok {
		relayAuto := f.relayAuto
		ov.RelayAuto = &relayAuto
	}
}

// applyAddressOverrides records the string switches, including the explicit-empty
// forms (--relay=, --webseed-listen=) that clear a saved value rather than leave
// it alone.
func (f *networkFlags) applyAddressOverrides(ov *daemon.PolicyOverrides, set map[string]struct{}) {
	if f.advertise != "" {
		ov.Advertise = f.advertise
	}
	applyCarrier(ov, set, "relay", f.relay, &ov.ClearRelay, &ov.RelayEndpoint)
	if f.relayKey != "" {
		ov.RelayKeyFile = f.relayKey
	}
	applyCarrier(ov, set, "relay-cert-pin", f.relayCertPin, &ov.ClearRelayCertPin, &ov.RelayCertPin)
	applyCarrier(ov, set, "webseed-listen", f.webseedListen, &ov.ClearWebseed, &ov.WebseedListen)
	applyCarrier(ov, set, "metrics-listen", f.metricsListen, &ov.ClearMetrics, &ov.MetricsListen)
	applyCarrier(ov, set, "blocklist", f.blocklist, &ov.ClearBlocklist, &ov.Blocklist)
	// Encryption has no clear form: an explicit empty value is the default
	// posture, not "off", so only a named value is an override.
	if f.encryption != "" {
		ov.Encryption = f.encryption
	}
}

// applyCarrier records one carrier flag: named empty it clears a saved value,
// named with a value it names that value, and unnamed it says nothing at all so
// the environment or the saved policy decides.
func applyCarrier(ov *daemon.PolicyOverrides, set map[string]struct{}, name, value string,
	clear *bool, target *string,
) {
	if _, ok := set[name]; ok && value == "" {
		*clear = true
	}
	if value != "" {
		*target = value
	}
}

// advertiseFromDHTFlags applies the same flag-over-environment rule to the
// foreground seeder that daemon handoff already uses.
func advertiseFromDHTFlags(f *dhtFlags) string {
	if f != nil && f.advertise != "" {
		return f.advertise
	}
	return os.Getenv(daemon.EnvAdvertise)
}

func relayCertPinFromDHTFlags(f *dhtFlags) string {
	if f != nil && f.relayCertPin != "" {
		return f.relayCertPin
	}
	return strings.TrimSpace(os.Getenv(daemon.EnvRelayCertPin))
}

// relayAutoFromDHTFlags resolves foreground --relay-auto: an explicit true flag
// wins, otherwise GOT_RELAY_AUTO decides (truthy 1/true/yes/on, case-insensitive).
func relayAutoFromDHTFlags(f *dhtFlags) bool {
	if f != nil && f.relayAuto {
		return true
	}
	return envTruthy(os.Getenv(daemon.EnvRelayAuto))
}

func envTruthy(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

// relayBootstrapFromDHTFlags reuses the exact DHT bootstrap list discovery
// resolves, so relay directory lookup and the DHT node share one list.
func relayBootstrapFromDHTFlags(f *dhtFlags) []string {
	if f != nil {
		return f.options().Bootstrap
	}
	return swarm.SplitList(os.Getenv(dhtx.EnvBootstrap))
}

// validateForegroundRelayAuto refuses --relay-auto combinations before tracker
// resolution, staging, or opening any peer socket.
func validateForegroundRelayAuto(f *dhtFlags) error {
	if !relayAutoFromDHTFlags(f) {
		return nil
	}
	if f.offline || dhtx.Off() {
		return errors.New("relay-auto requires the DHT (incompatible with --offline); omit --relay-auto or enable the DHT")
	}
	if !f.announcing() {
		return errors.New("relay-auto cannot be combined with --no-announce; omit --no-announce or --relay-auto")
	}
	return nil
}

func relayFromDHTFlags(f *dhtFlags) (string, string) {
	if f != nil && (f.relay != "" || f.relayKey != "") {
		endpoint, keyFile := f.relay, f.relayKey
		if endpoint == "" {
			endpoint = os.Getenv(daemon.EnvRelay)
		}
		if keyFile == "" {
			keyFile = os.Getenv(daemon.EnvRelayKeyFile)
		}
		return endpoint, keyFile
	}
	return os.Getenv(daemon.EnvRelay), os.Getenv(daemon.EnvRelayKeyFile)
}

// networkOverridesFromDHTFlags renders the network policy a publishing or
// serving command's own discovery flags ask the daemon to serve. --offline
// must not hand a seed to a discovery-enabled daemon, --no-announce must not
// hand one to an announcing daemon, and a private bootstrap list must not
// attach to a daemon pointed at other nodes (§8.2 preflight).
func networkOverridesFromDHTFlags(f *dhtFlags) daemon.PolicyOverrides {
	var ov daemon.PolicyOverrides
	if f.offline {
		offline := true
		ov.Offline = &offline
	}
	if !f.announcing() {
		noAnnounce := true
		ov.NoAnnounce = &noAnnounce
	}
	if nodes := swarm.SplitList(f.bootstrap); len(nodes) > 0 {
		ov.Bootstrap = nodes
	}
	if f.advertise != "" {
		ov.Advertise = f.advertise
	}
	ov.RelayEndpoint = f.relay
	ov.RelayKeyFile = f.relayKey
	ov.RelayCertPin = f.relayCertPin
	if f.relayAuto {
		relayAuto := true
		ov.RelayAuto = &relayAuto
	}
	return ov
}

// mergeOverrides folds the command-line network desires over the ones the
// environment names: an explicit flag wins, matching the repository-wide
// flag-over-environment precedence.
func mergeOverrides(env, flags daemon.PolicyOverrides) daemon.PolicyOverrides {
	flags.Profile = firstNonEmpty(flags.Profile, env.Profile)
	flags.Listen = firstNonEmpty(flags.Listen, env.Listen)
	flags.Advertise = firstNonEmpty(flags.Advertise, env.Advertise)
	flags.Offline = firstBool(flags.Offline, env.Offline)
	flags.NoAnnounce = firstBool(flags.NoAnnounce, env.NoAnnounce)
	flags.LocalDiscovery = firstBool(flags.LocalDiscovery, env.LocalDiscovery)
	flags.SuperSeed = firstBool(flags.SuperSeed, env.SuperSeed)
	flags.RelayAuto = firstBool(flags.RelayAuto, env.RelayAuto)
	flags.Encryption = firstNonEmpty(flags.Encryption, env.Encryption)
	if len(flags.Bootstrap) == 0 {
		flags.Bootstrap = env.Bootstrap
	}
	mergeCarrierOverrides(&flags, env)
	return mergeRelayOverrides(env, flags)
}

// firstNonEmpty keeps an explicit flag value and falls back to the environment's.
func firstNonEmpty(flagValue, envValue string) string {
	if flagValue != "" {
		return flagValue
	}
	return envValue
}

// firstBool keeps an explicit switch and falls back to the environment's: a flag
// that was named false is explicit, and must not read as unset.
func firstBool(flagValue, envValue *bool) *bool {
	if flagValue != nil {
		return flagValue
	}
	return envValue
}

// mergeCarrierOverrides folds the carrier flags that have an explicit empty form:
// a flag that neither names a value nor clears one leaves the environment's.
func mergeCarrierOverrides(flags *daemon.PolicyOverrides, env daemon.PolicyOverrides) {
	if flags.Blocklist == "" && !flags.ClearBlocklist {
		flags.Blocklist = env.Blocklist
		flags.ClearBlocklist = env.ClearBlocklist
	}
	if flags.MetricsListen == "" && !flags.ClearMetrics {
		flags.MetricsListen = env.MetricsListen
		flags.ClearMetrics = env.ClearMetrics
	}
}

func mergeRelayOverrides(env, flags daemon.PolicyOverrides) daemon.PolicyOverrides {
	if flags.RelayEndpoint == "" && flags.RelayKeyFile == "" && flags.RelayCertPin == "" && !flags.ClearRelayCertPin {
		flags.ClearRelay = flags.ClearRelay || env.ClearRelay
	}
	if flags.ClearRelay {
		flags.RelayCertPin = ""
		flags.ClearRelayCertPin = false
		return flags
	}
	if flags.RelayEndpoint == "" {
		flags.RelayEndpoint = env.RelayEndpoint
	}
	if flags.RelayKeyFile == "" {
		flags.RelayKeyFile = env.RelayKeyFile
	}
	mergeRelayPinOverrides(&flags, env)
	return flags
}

func mergeRelayPinOverrides(flags *daemon.PolicyOverrides, env daemon.PolicyOverrides) {
	if flags.ClearRelayCertPin {
		if flags.RelayCertPin != "" {
			flags.ClearRelayCertPin = false
		}
		return
	}
	if flags.RelayCertPin == "" {
		flags.RelayCertPin = env.RelayCertPin
		flags.ClearRelayCertPin = env.ClearRelayCertPin
	}
}
