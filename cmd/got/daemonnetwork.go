// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"flag"
	"os"

	"github.com/pijalu/got/internal/daemon"
	"github.com/pijalu/got/internal/swarm"
)

// networkFlags is the daemon's swarm/DHT/announce policy surface (bugs.md §8
// phase 8.2): --profile, --listen, --bootstrap, --offline, and --no-announce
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
	proxy          string
	proxyKey       string
	webseedListen  string
	blocklist      string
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
	fs.StringVar(&f.proxy, "proxy", "", "authenticated got-proxy endpoint for outbound publisher reachability (default GOT_PROXY; explicit --proxy= disables saved proxy configuration)")
	fs.StringVar(&f.proxyKey, "proxy-key-file", "", "32-byte got-proxy publisher key file (default GOT_PROXY_KEY_FILE; contents are never logged)")
	fs.StringVar(&f.webseedListen, "webseed-listen", "",
		"serve the staged artifacts over HTTP at this host:port (default off, or GOT_WEBSEED_LISTEN): an explicit host is required and a wildcard is refused, because a webseed publishes artifacts to whoever can reach the address; explicit --webseed-listen= turns a saved origin off")
	fs.StringVar(&f.blocklist, "blocklist", "",
		"file of IP addresses and ranges the daemon refuses to dial or accept (default off, or GOT_BLOCKLIST): one entry per line, as an address, a CIDR range, or a PeerGuardian label:first-last range; explicit --blocklist= turns a saved blocklist off")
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
}

// applyAddressOverrides records the string switches, including the explicit-empty
// forms (--proxy=, --webseed-listen=) that clear a saved value rather than leave
// it alone.
func (f *networkFlags) applyAddressOverrides(ov *daemon.PolicyOverrides, set map[string]struct{}) {
	if f.advertise != "" {
		ov.Advertise = f.advertise
	}
	if _, ok := set["proxy"]; ok && f.proxy == "" {
		ov.ClearProxy = true
	}
	if f.proxy != "" {
		ov.ProxyEndpoint = f.proxy
	}
	if f.proxyKey != "" {
		ov.ProxyKeyFile = f.proxyKey
	}
	if _, ok := set["webseed-listen"]; ok && f.webseedListen == "" {
		ov.ClearWebseed = true
	}
	if f.webseedListen != "" {
		ov.WebseedListen = f.webseedListen
	}
	if _, ok := set["blocklist"]; ok && f.blocklist == "" {
		ov.ClearBlocklist = true
	}
	if f.blocklist != "" {
		ov.Blocklist = f.blocklist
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

func proxyFromDHTFlags(f *dhtFlags) (string, string) {
	if f != nil && (f.proxy != "" || f.proxyKey != "") {
		endpoint, keyFile := f.proxy, f.proxyKey
		if endpoint == "" {
			endpoint = os.Getenv(daemon.EnvProxy)
		}
		if keyFile == "" {
			keyFile = os.Getenv(daemon.EnvProxyKeyFile)
		}
		return endpoint, keyFile
	}
	return os.Getenv(daemon.EnvProxy), os.Getenv(daemon.EnvProxyKeyFile)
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
	ov.ProxyEndpoint = f.proxy
	ov.ProxyKeyFile = f.proxyKey
	return ov
}

// mergeOverrides folds the command-line network desires over the ones the
// environment names: an explicit flag wins, matching the repository-wide
// flag-over-environment precedence.
func mergeOverrides(env, flags daemon.PolicyOverrides) daemon.PolicyOverrides {
	if flags.Profile == "" {
		flags.Profile = env.Profile
	}
	if flags.Listen == "" {
		flags.Listen = env.Listen
	}
	if len(flags.Bootstrap) == 0 {
		flags.Bootstrap = env.Bootstrap
	}
	if flags.Offline == nil {
		flags.Offline = env.Offline
	}
	if flags.NoAnnounce == nil {
		flags.NoAnnounce = env.NoAnnounce
	}
	if flags.LocalDiscovery == nil {
		flags.LocalDiscovery = env.LocalDiscovery
	}
	if flags.SuperSeed == nil {
		flags.SuperSeed = env.SuperSeed
	}
	if flags.Advertise == "" {
		flags.Advertise = env.Advertise
	}
	if flags.Blocklist == "" && !flags.ClearBlocklist {
		flags.Blocklist = env.Blocklist
		flags.ClearBlocklist = env.ClearBlocklist
	}
	return mergeProxyOverrides(env, flags)
}

func mergeProxyOverrides(env, flags daemon.PolicyOverrides) daemon.PolicyOverrides {
	if flags.ProxyEndpoint == "" && flags.ProxyKeyFile == "" {
		flags.ClearProxy = flags.ClearProxy || env.ClearProxy
	}
	if flags.ClearProxy {
		return flags
	}
	if flags.ProxyEndpoint == "" {
		flags.ProxyEndpoint = env.ProxyEndpoint
	}
	if flags.ProxyKeyFile == "" {
		flags.ProxyKeyFile = env.ProxyKeyFile
	}
	return flags
}
