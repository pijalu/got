// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

// This file is the daemon's one persistent network policy: what the swarm
// socket binds, whether discovery runs and against which
// nodes, and whether the daemon announces at all. It is the configuration the
// detached daemon actually serves, so it is resolved the same way on every
// path that starts one — explicit `daemon start`, and the automatic handoff
// after publish/clone/pull/seed — persisted in daemon.json, and compared
// before a start or a handoff attaches to a process already running.

package daemon

import (
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"

	"github.com/pijalu/got/internal/dhtx"
	"github.com/pijalu/got/internal/swarm"
	"github.com/pijalu/got/internal/torrentx"
)

// NetworkProfile names the swarm posture a daemon runs with. The internet
// profile is the production default: the swarm socket binds every interface,
// and discovery runs unless the operator switched it off. The loopback
// profile exists for explicit local and test use only; nothing in production
// selects it implicitly.
const (
	ProfileInternet = "internet"
	ProfileLoopback = "loopback"
)

// DHT mode values as persisted and displayed.
const (
	DHTOn  = "on"
	DHTOff = "off"
)

// dialableHostOf names a single machine when the address does, and "" for
// a wildcard, an empty value, or garbage — the same rule torrentx's
// dialableHost applies to listen hosts, kept local so the daemon policy
// never imports the torrent stack.
func dialableHostOf(host string) string {
	host = strings.TrimSpace(host)
	if host == "" || host == "0.0.0.0" || host == "::" || host == "[::]" {
		return ""
	}
	if ip := net.ParseIP(strings.Trim(host, "[]")); ip != nil {
		if ip.IsUnspecified() {
			return ""
		}
		return ip.String()
	}
	if strings.ContainsAny(host, " 	/") {
		return ""
	}
	return host
}

// EnvNetworkProfile selects the profile from the environment, the same way
// the DHT switches do. Tests and hermetic setups set loopback explicitly;
// the empty variable means the internet default.
const EnvNetworkProfile = "GOT_DAEMON_PROFILE"

// EnvAdvertise is GOT_ADVERTISE: the operator-pinned announce address
// (transmission's announce-ip) for a host whose router forwards a fixed
// port that UPnP cannot prove. Empty keeps the automatic public-first
// ladder.
const EnvAdvertise = "GOT_ADVERTISE"

// EnvLocalDiscovery is GOT_LSD: the opt-in for BEP 14 local service discovery.
// It exists because multicast is the one discovery carrier that reaches a
// network got does not otherwise touch, so a LAN broadcast must be asked for
// explicitly. Off unset.
const EnvLocalDiscovery = "GOT_LSD"

// EnvSuperSeed is GOT_SUPER_SEED: the opt-in for BEP 16 initial seeding. It is
// an upload policy, not a discovery one, and it is off unset because it trades
// throughput for upload volume and only pays off in a one-seeder swarm.
const EnvSuperSeed = "GOT_SUPER_SEED"

// EnvRelay and EnvRelayKeyFile opt the publisher daemon into an
// authenticated outbound route relay. Only the key path is configuration;
// key contents never enter policy, status, logs, or detached arguments.
const EnvRelay = "GOT_RELAY"
const EnvRelayKeyFile = "GOT_RELAY_KEY_FILE"
const EnvRelayCertPin = "GOT_RELAY_CERT_PIN"

// EnvRelayAuto is GOT_RELAY_AUTO: the publisher's explicit opt-in to discovering
// public keyless relays from the DHT relay directory when no public direct edge
// is proven. Off unset; wired into policy resolution by the --relay-auto feature.
const EnvRelayAuto = "GOT_RELAY_AUTO"

// EnvBlocklist is GOT_BLOCKLIST: the IP blocklist file the daemon refuses peers
// from. Unset leaves the daemon unlisted.
const EnvBlocklist = "GOT_BLOCKLIST"

// EnvEncryption is GOT_ENCRYPTION: the BitTorrent header obfuscation posture the
// daemon serves and fetches under, spelled the way --encryption spells it (prefer,
// require, or disable). Unset is the default posture, and the value is the
// torrentx constant so one spelling configures every process.
const EnvEncryption = torrentx.EnvEncryption

// ErrBadNetworkPolicy reports a policy combination the daemon refuses: a
// usage error, never a half-started daemon.
var ErrBadNetworkPolicy = errors.New("invalid daemon network policy")

// NetworkPolicy is the daemon's complete non-secret swarm configuration. It
// carries no credentials and no publisher key material; it is safe to persist
// and to print.
type NetworkPolicy struct {
	// Profile is the posture this policy came from: internet or loopback.
	Profile string `json:"profile"`
	// Listen is the BitTorrent listen address. The internet profile binds
	// every interface on a random port (":0"); the loopback profile binds
	// 127.0.0.1:0. An explicit listen overrides the profile default while
	// keeping the profile's discovery posture.
	Listen string `json:"swarmListen"`
	// DHT is "on" or "off". "off" is --offline: no DHT node, no public
	// routers, no discovery of any kind.
	DHT string `json:"dht"`
	// Bootstrap lists the DHT nodes to start from. Empty with the DHT on
	// means the public routers. A configured private bootstrap list never
	// falls back to the public routers.
	Bootstrap []string `json:"dhtBootstrap,omitempty"`
	// NoAnnounce suppresses peer and tracker announces. It does not suppress
	// the publisher's signed name item, which is the publication's name, not
	// an announce (§9.3).
	NoAnnounce bool `json:"noAnnounce,omitempty"`
	// Advertise pins the address publications announce — the operator's
	// statement "peers reach me here" (transmission's announce-ip): a
	// static public IP behind a router with a manually configured forward.
	// Empty keeps the automatic ladder (proven UPnP edge, then LAN).
	Advertise string `json:"advertise,omitempty"`
	// LocalDiscovery enables BEP 14 local service discovery: multicast
	// announces on the LAN, so two machines on one network find each other with
	// no tracker, DHT entry, or hand-supplied hint. Off by default: it is the
	// only carrier that broadcasts, and it is refused in the loopback and
	// offline postures, which promise no discovery at all.
	LocalDiscovery bool `json:"localDiscovery,omitempty"`
	// SuperSeed makes the daemon an initial seeder (BEP 16): each peer is
	// offered one piece at a time, so a single publisher uploads each piece
	// about once instead of once per consumer. Off by default, and it is an
	// optimization for a one-seeder swarm: with two or three peers it costs
	// throughput, because consumers wait their turn for one offered piece.
	// Persisted like every other explicit field, so a restart does not silently
	// change how the daemon uploads.
	SuperSeed bool `json:"superSeed,omitempty"`
	// RelayEndpoint is the public got-relay host:port. RelayKeyFile is the
	// non-secret path to the 32-byte publisher authentication key.
	// RelayCertPin optionally pins the SHA-256 of the relay leaf certificate.
	RelayEndpoint string `json:"relayEndpoint,omitempty"`
	RelayKeyFile  string `json:"relayKeyFile,omitempty"`
	RelayCertPin  string `json:"relayCertPin,omitempty"`
	// WebseedListen is the opt-in publisher webseed origin: host:port the
	// daemon serves staged artifacts on (docs/archive/plan/reachability-implementation.md
	// §6). Empty is the default and means no listener at all. The host must be
	// explicit — a wildcard bind would publish every staged artifact on every
	// interface, so it is refused rather than assumed.
	WebseedListen string `json:"webseedListen,omitempty"`
	// MetricsListen is the opt-in Prometheus text-format scrape endpoint:
	// host:port the daemon serves /metrics on. Empty is the default and means
	// no listener at all. A bare port or ":port" binds loopback — a metrics
	// endpoint is for the machine it runs on unless the operator names another
	// address — and a wildcard host is refused, like the webseed origin's.
	MetricsListen string `json:"metricsListen,omitempty"`
	// Blocklist is the operator's IP blocklist file: an address inside one of
	// its ranges is never dialled or accepted by the swarm peer. Empty means no
	// blocklist is in force. The path is configuration, never content: the
	// daemon reads the file when it starts, so an edit takes effect on the next
	// start, and an unreadable or malformed file refuses that start instead of
	// silently filtering nothing.
	Blocklist string `json:"blocklist,omitempty"`
	// Encryption is the BitTorrent header obfuscation posture (--encryption):
	// prefer, require, or disable. Empty is the default posture, which is what
	// status reports once the daemon is running, so a saved policy that never
	// named it still answers with the mode in force.
	Encryption string `json:"encryption,omitempty"`
}

// InternetPolicy is the production default: a public-capable swarm listener
// and discovery through the public routers.
func InternetPolicy() NetworkPolicy {
	return NetworkPolicy{Profile: ProfileInternet, Listen: ":0", DHT: DHTOn}
}

// LoopbackPolicy keeps a daemon entirely on the host: loopback swarm socket
// and no discovery. Tests and explicit local runs use it; production never
// selects it implicitly.
func LoopbackPolicy() NetworkPolicy {
	return NetworkPolicy{Profile: ProfileLoopback, Listen: "127.0.0.1:0", DHT: DHTOff}
}

// Public reports whether the profile serves beyond this host. The swarm
// engine derives its listener posture from this, and status reports it.
func (p NetworkPolicy) Public() bool { return p.Profile == ProfileInternet }

// Offline reports whether discovery is switched off entirely.
func (p NetworkPolicy) Offline() bool { return p.DHT != DHTOn }

// PolicyOverrides carries the settings an operator (or a command's flags and
// environment) explicitly named. Nil pointers and empty values mean "not
// specified", which is what makes "reload the saved policy unless the
// operator explicitly supplies a replacement" decidable field by field.
type PolicyOverrides struct {
	// Profile is an explicit --profile / GOT_DAEMON_PROFILE value.
	Profile string
	// Listen is an explicit --listen address.
	Listen string
	// Bootstrap is an explicit --bootstrap / GOT_DHT_BOOTSTRAP list.
	Bootstrap []string
	// Offline is an explicit --offline / GOT_DHT=off request: no discovery.
	Offline *bool
	// NoAnnounce is an explicit --no-announce request. Explicit false is
	// meaningful: it re-enables announcing against a saved no-announce
	// policy.
	NoAnnounce *bool
	// Advertise is an explicit --advertise / GOT_ADVERTISE pin. It is a
	// knowing override of the automatic public-first ladder and is treated
	// like every other explicit field: it must match a saved policy exactly.
	Advertise string
	// LocalDiscovery is an explicit --local-discovery / GOT_LSD request.
	// Explicit false is meaningful: it disables a saved local discovery.
	LocalDiscovery *bool
	// SuperSeed is an explicit --super-seed / GOT_SUPER_SEED request. Explicit
	// false is meaningful: it turns off a saved super-seeding policy.
	SuperSeed         *bool
	RelayEndpoint     string
	RelayKeyFile      string
	RelayCertPin      string
	ClearRelayCertPin bool
	// WebseedListen is an explicit --webseed-listen / GOT_WEBSEED_LISTEN
	// value. Explicit false is meaningful: an empty value with ClearWebseed
	// turns off a saved webseed origin.
	WebseedListen string
	ClearWebseed  bool
	// MetricsListen is an explicit --metrics-listen / GOT_METRICS_LISTEN
	// value. ClearMetrics records an explicitly empty value, which turns off a
	// saved scrape endpoint.
	MetricsListen string
	ClearMetrics  bool
	// Blocklist is an explicit --blocklist / GOT_BLOCKLIST path. ClearBlocklist
	// records an explicitly empty value, which removes a saved blocklist.
	Blocklist      string
	ClearBlocklist bool
	// Encryption is an explicit --encryption / GOT_ENCRYPTION posture. It is
	// the mode the daemon serves and fetches under, and it has no clear form:
	// an empty value is the default posture, not "off".
	Encryption string
	// ClearRelay records an explicitly empty --relay= / GOT_RELAY value.
	// Unlike an unset value, it removes both saved relay fields.
	ClearRelay bool
}

// Empty reports whether the operator named nothing at all, in which case a
// start or handoff accepts whatever policy is saved. The two halves are split by
// kind (addresses vs switches) so a new field has an obvious home and this
// predicate stays readable.
func (ov PolicyOverrides) Empty() bool {
	return ov.emptyAddresses() && ov.emptySwitches()
}

// emptyAddresses reports that no address, profile, or key file was named.
func (ov PolicyOverrides) emptyAddresses() bool {
	return ov.Profile == "" && ov.Listen == "" && len(ov.Bootstrap) == 0 &&
		ov.Advertise == "" && ov.WebseedListen == "" && ov.Blocklist == "" &&
		ov.MetricsListen == "" && ov.Encryption == "" && ov.emptyRelay()
}

// emptySwitches reports that no switch was named, whether it set a value or
// explicitly cleared a saved one.
func (ov PolicyOverrides) emptySwitches() bool {
	return ov.Offline == nil && ov.NoAnnounce == nil && ov.LocalDiscovery == nil &&
		ov.SuperSeed == nil && !ov.ClearRelay && !ov.ClearWebseed && !ov.ClearBlocklist &&
		!ov.ClearMetrics && !ov.ClearRelayCertPin
}

// OverridesFromEnv reads the network policy the environment names explicitly.
// The daemon child keeps these variables (only daemon-client settings are
// sanitized away), so an env-configured handoff needs no argument channel;
// the values below are what the daemon resolves again on its own side.
func OverridesFromEnv() PolicyOverrides {
	var ov PolicyOverrides
	if profile := strings.TrimSpace(os.Getenv(EnvNetworkProfile)); profile != "" {
		ov.Profile = profile
	}
	if bootstrap := swarm.SplitList(os.Getenv(dhtx.EnvBootstrap)); len(bootstrap) > 0 {
		ov.Bootstrap = bootstrap
	}
	if dhtx.Off() {
		offline := true
		ov.Offline = &offline
	}
	if advertise := strings.TrimSpace(os.Getenv(EnvAdvertise)); advertise != "" {
		ov.Advertise = advertise
	}
	if lsd, present := os.LookupEnv(EnvLocalDiscovery); present {
		local := envTruthy(lsd)
		ov.LocalDiscovery = &local
	}
	if superSeed, present := os.LookupEnv(EnvSuperSeed); present {
		super := envTruthy(superSeed)
		ov.SuperSeed = &super
	}
	if endpoint, present := os.LookupEnv(EnvRelay); present {
		ov.RelayEndpoint = strings.TrimSpace(endpoint)
		ov.ClearRelay = ov.RelayEndpoint == ""
	}
	ov.RelayKeyFile = strings.TrimSpace(os.Getenv(EnvRelayKeyFile))
	ov.applyEnvRelayPin()
	if listen, present := os.LookupEnv(EnvWebseedListen); present {
		ov.WebseedListen = strings.TrimSpace(listen)
		ov.ClearWebseed = ov.WebseedListen == ""
	}
	if listen, present := os.LookupEnv(EnvMetricsListen); present {
		ov.MetricsListen = strings.TrimSpace(listen)
		ov.ClearMetrics = ov.MetricsListen == ""
	}
	if blocklist, present := os.LookupEnv(EnvBlocklist); present {
		ov.Blocklist = strings.TrimSpace(blocklist)
		ov.ClearBlocklist = ov.Blocklist == ""
	}
	if encryption, present := os.LookupEnv(EnvEncryption); present {
		ov.Encryption = strings.TrimSpace(encryption)
	}
	return ov
}

// ResolveNetworkPolicy resolves the effective policy for one state root:
// the saved policy (or the internet default on a first start) with the
// environment applied underneath and explicit overrides applied on top.
//
// Precedence: an explicit flag beats a first-start
// environment value, and both beat defaults; a later start of a stopped
// daemon reloads the saved effective policy unless the operator explicitly
// supplies a replacement — the environment of a later start does not silently
// reshape a daemon the operator already configured.
func ResolveNetworkPolicy(root string, ov PolicyOverrides) (NetworkPolicy, error) {
	policy := InternetPolicy()
	cfg, err := LoadConfig(root)
	switch {
	case errors.Is(err, ErrNoState):
		// First start on this state root: the environment names the network.
		if profile := strings.TrimSpace(os.Getenv(EnvNetworkProfile)); profile != "" {
			policy.Profile = profile
		}
		if dhtx.Off() {
			policy.DHT = DHTOff
			policy.Bootstrap = nil
		} else if bootstrap := swarm.SplitList(os.Getenv(dhtx.EnvBootstrap)); len(bootstrap) > 0 {
			policy.Bootstrap = bootstrap
		}
		if advertise := strings.TrimSpace(os.Getenv(EnvAdvertise)); advertise != "" {
			policy.Advertise = advertise
		}
		if lsd, present := os.LookupEnv(EnvLocalDiscovery); present {
			policy.LocalDiscovery = envTruthy(lsd)
		}
		if superSeed, present := os.LookupEnv(EnvSuperSeed); present {
			policy.SuperSeed = envTruthy(superSeed)
		}
		policy.RelayEndpoint = strings.TrimSpace(os.Getenv(EnvRelay))
		policy.RelayKeyFile = strings.TrimSpace(os.Getenv(EnvRelayKeyFile))
		policy.RelayCertPin = strings.TrimSpace(os.Getenv(EnvRelayCertPin))
		policy.WebseedListen = strings.TrimSpace(os.Getenv(EnvWebseedListen))
		policy.MetricsListen = strings.TrimSpace(os.Getenv(EnvMetricsListen))
		policy.Blocklist = strings.TrimSpace(os.Getenv(EnvBlocklist))
		policy.Encryption = strings.TrimSpace(os.Getenv(EnvEncryption))
	case err != nil:
		// A corrupt or unsupported state file is not silently replaced.
		return NetworkPolicy{}, fmt.Errorf("read saved daemon policy: %w", err)
	default:
		if cfg.Network != nil {
			policy = *cfg.Network
		}
	}
	return applyOverrides(policy, ov)
}

// applyOverrides folds explicit settings onto a resolved base, applies the
// discovery posture, the listener default, and the announce pin, and
// validates the result.
func applyOverrides(policy NetworkPolicy, ov PolicyOverrides) (NetworkPolicy, error) {
	if ov.Profile != "" {
		policy.Profile = ov.Profile
		// The profile is the posture: switching profiles switches the default
		// discovery mode with it. Field overrides below still win.
		if policy.Profile == ProfileLoopback {
			policy.DHT = DHTOff
		} else {
			policy.DHT = DHTOn
		}
	}
	if ov.Listen != "" {
		policy.Listen = ov.Listen
	} else {
		// A profile switch without an explicit listen keeps the posture but
		// takes the new profile's listener default.
		policy.Listen = profileListener(policy.Profile)
	}
	policy, err := applyDiscoveryOverrides(policy, ov)
	if err != nil {
		return NetworkPolicy{}, err
	}
	if ov.Advertise != "" {
		policy.Advertise = ov.Advertise
	}
	policy, err = applyRelayOverrides(policy, ov)
	if err != nil {
		return NetworkPolicy{}, err
	}
	policy, err = applyWebseedOverrides(policy, ov)
	if err != nil {
		return NetworkPolicy{}, err
	}
	policy, err = applyMetricsOverrides(policy, ov)
	if err != nil {
		return NetworkPolicy{}, err
	}
	policy, err = applyBlocklistOverrides(policy, ov)
	if err != nil {
		return NetworkPolicy{}, err
	}
	policy, err = applyEncryptionOverrides(policy, ov)
	if err != nil {
		return NetworkPolicy{}, err
	}
	if err := policy.Validate(); err != nil {
		return NetworkPolicy{}, err
	}
	return policy, nil
}

// profileListener is the listen default of one posture. An unknown profile
// keeps whatever is recorded; Validate rejects that combination later.
func profileListener(profile string) string {
	if profile == ProfileLoopback {
		return "127.0.0.1:0"
	}
	return ":0"
}

// applyDiscoveryOverrides folds the discovery-related explicit settings —
// offline, bootstrap, no-announce — onto the policy. Refusals here are
// usage errors: the combinations name no coherent network.
func applyDiscoveryOverrides(policy NetworkPolicy, ov PolicyOverrides) (NetworkPolicy, error) {
	if ov.Offline != nil {
		if *ov.Offline {
			policy.DHT = DHTOff
			policy.Bootstrap = nil
		} else {
			policy.DHT = DHTOn
		}
	}
	if len(ov.Bootstrap) > 0 {
		if ov.Offline != nil && *ov.Offline {
			return NetworkPolicy{}, fmt.Errorf("%w: --offline forbids --bootstrap; drop one of them", ErrBadNetworkPolicy)
		}
		policy.Bootstrap = ov.Bootstrap
		policy.DHT = DHTOn
	}
	if ov.NoAnnounce != nil {
		policy.NoAnnounce = *ov.NoAnnounce
	}
	if ov.LocalDiscovery != nil {
		policy.LocalDiscovery = *ov.LocalDiscovery
	}
	if ov.SuperSeed != nil {
		policy.SuperSeed = *ov.SuperSeed
	}
	return policy, nil
}

// envTruthy reads an environment switch the way the other GOT_* booleans are
// read: "1", "true", "yes", "on" mean yes, anything else no.
func envTruthy(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

// applyRelayOverrides distinguishes an unset relay from an explicit return to
// direct mode, which must remove the saved key-file path as well as endpoint.
func applyRelayOverrides(policy NetworkPolicy, ov PolicyOverrides) (NetworkPolicy, error) {
	if ov.ClearRelay && (ov.RelayEndpoint != "" || ov.RelayKeyFile != "" || ov.RelayCertPin != "") {
		return NetworkPolicy{}, fmt.Errorf("%w: explicit relay disable cannot be combined with an endpoint, key file, or cert pin", ErrBadNetworkPolicy)
	}
	if ov.ClearRelay {
		policy.RelayEndpoint = ""
		policy.RelayKeyFile = ""
		policy.RelayCertPin = ""
		return policy, nil
	}
	if ov.RelayEndpoint != "" {
		policy.RelayEndpoint = ov.RelayEndpoint
	}
	if ov.RelayKeyFile != "" {
		policy.RelayKeyFile = ov.RelayKeyFile
	}
	return applyRelayPinOverrides(policy, ov)
}

// applyWebseedOverrides folds an explicit webseed origin onto the policy. Two
// spellings are meaningful: a value names the origin to serve, and an
// explicitly empty value turns a saved origin off. Naming both is a usage
// error, the same rule the relay switch follows.
func applyWebseedOverrides(policy NetworkPolicy, ov PolicyOverrides) (NetworkPolicy, error) {
	if ov.ClearWebseed && ov.WebseedListen != "" {
		return NetworkPolicy{}, fmt.Errorf("%w: --webseed-listen cannot be both empty and %q", ErrBadNetworkPolicy, ov.WebseedListen)
	}
	if ov.ClearWebseed {
		policy.WebseedListen = ""
		return policy, nil
	}
	if ov.WebseedListen != "" {
		policy.WebseedListen = ov.WebseedListen
	}
	return policy, nil
}

// applyMetricsOverrides folds an explicit scrape endpoint onto the policy, with
// the two spellings the webseed origin uses: a value names the address to bind,
// and an explicitly empty value turns a saved endpoint off.
func applyMetricsOverrides(policy NetworkPolicy, ov PolicyOverrides) (NetworkPolicy, error) {
	if ov.ClearMetrics && ov.MetricsListen != "" {
		return NetworkPolicy{}, fmt.Errorf("%w: --metrics-listen cannot be both empty and %q", ErrBadNetworkPolicy, ov.MetricsListen)
	}
	if ov.ClearMetrics {
		policy.MetricsListen = ""
		return policy, nil
	}
	if ov.MetricsListen != "" {
		policy.MetricsListen = ov.MetricsListen
	}
	return policy, nil
}

// applyBlocklistOverrides folds an explicit blocklist path onto the policy,
// with the same two spellings the webseed origin uses: a value names the file,
// and an explicitly empty value turns a saved blocklist off.
func applyBlocklistOverrides(policy NetworkPolicy, ov PolicyOverrides) (NetworkPolicy, error) {
	if ov.ClearBlocklist && ov.Blocklist != "" {
		return NetworkPolicy{}, fmt.Errorf("%w: --blocklist cannot be both empty and %q", ErrBadNetworkPolicy, ov.Blocklist)
	}
	if ov.ClearBlocklist {
		policy.Blocklist = ""
		return policy, nil
	}
	if ov.Blocklist != "" {
		policy.Blocklist = ov.Blocklist
	}
	return policy, nil
}

// validateLocalDiscovery refuses BEP 14 in a posture that promises no discovery:
// a LAN broadcast from a daemon told to stay offline (or bound to loopback) would
// contradict what the operator asked for.
func (p NetworkPolicy) validateLocalDiscovery() error {
	if !p.LocalDiscovery {
		return nil
	}
	if p.Offline() || p.Profile == ProfileLoopback {
		return fmt.Errorf("%w: local discovery needs discovery, and the %s profile with dht %s has none",
			ErrBadNetworkPolicy, p.Profile, p.DHT)
	}
	return nil
}

// validateBootstrap refuses a bootstrap list entry that is not host:port, which is
// the only shape the DHT dialer can use.
func (p NetworkPolicy) validateBootstrap() error {
	for _, addr := range p.Bootstrap {
		if _, _, err := net.SplitHostPort(addr); err != nil {
			return fmt.Errorf("%w: bootstrap node %q is not host:port", ErrBadNetworkPolicy, addr)
		}
	}
	return nil
}

// Validate refuses combinations that name no coherent network: an unknown
// profile, an unusable listen address, bootstrap nodes with the DHT off, or
// discovery with no way to run it in the loopback posture.
func (p NetworkPolicy) Validate() error {
	switch p.Profile {
	case ProfileInternet, ProfileLoopback:
	default:
		return fmt.Errorf("%w: profile %q (want %q or %q)", ErrBadNetworkPolicy, p.Profile, ProfileInternet, ProfileLoopback)
	}
	if _, _, err := net.SplitHostPort(p.Listen); err != nil {
		return fmt.Errorf("%w: swarm listen address %q: %v", ErrBadNetworkPolicy, p.Listen, err)
	}
	if port, err := strconv.Atoi(portOf(p.Listen)); err != nil || port < 0 || port > 65535 {
		return fmt.Errorf("%w: swarm listen port %q", ErrBadNetworkPolicy, p.Listen)
	}
	if err := p.validateDiscovery(); err != nil {
		return err
	}
	if err := p.validateLocalDiscovery(); err != nil {
		return err
	}
	if err := p.validateBootstrap(); err != nil {
		return err
	}
	if err := validateAdvertise(p); err != nil {
		return err
	}
	if err := validateWebseedListen(p.WebseedListen); err != nil {
		return err
	}
	if err := validateMetricsListen(p.MetricsListen); err != nil {
		return err
	}
	return p.validateTail()
}

// validateTail holds the checks that close Validate: the obfuscation posture and
// the relay policy. They are one call so the list of validators stays readable.
func (p NetworkPolicy) validateTail() error {
	if err := p.validateEncryption(); err != nil {
		return err
	}
	return validateRelayPolicy(p)
}

func (p NetworkPolicy) validateDiscovery() error {
	switch p.DHT {
	case DHTOn:
		if p.Profile == ProfileLoopback {
			return fmt.Errorf("%w: the loopback profile does not run discovery; use the internet profile or --offline", ErrBadNetworkPolicy)
		}
	case DHTOff:
		if len(p.Bootstrap) > 0 {
			return fmt.Errorf("%w: bootstrap nodes are configured but the dht is off", ErrBadNetworkPolicy)
		}
	default:
		return fmt.Errorf("%w: dht mode %q (want %q or %q)", ErrBadNetworkPolicy, p.DHT, DHTOn, DHTOff)
	}
	return nil
}

// validateAdvertise refuses an announce address that is not a concrete host:
// a bare host names the announce address (the port comes from the swarm
// socket, or its mapped edge port), and host:port pins both. Wildcards and
// garbage are refused — an operator pin must be a knowing, specific choice.
func validateAdvertise(p NetworkPolicy) error {
	if p.Advertise == "" {
		return nil
	}
	host, _, err := net.SplitHostPort(p.Advertise)
	if err != nil {
		if h := dialableHostOf(p.Advertise); h == "" {
			return fmt.Errorf("%w: advertise %q is not a host or host:port", ErrBadNetworkPolicy, p.Advertise)
		}
		return nil
	}
	if h := dialableHostOf(host); h == "" {
		return fmt.Errorf("%w: advertise %q must name a host, not a wildcard", ErrBadNetworkPolicy, p.Advertise)
	}
	return nil
}

// portOf returns the port part of a host:port address, or "" when it does
// not split.
func portOf(addr string) string {
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return ""
	}
	return port
}

// ChildArgs renders the explicit parts of an override set as daemon-start
// arguments, so a detached child resolves the same policy its starter
// promised: the command line is the lossless channel that survives the
// child's environment sanitation. Only explicit fields travel; unspecified
// ones stay unspecified so the child's own precedence applies.
func (ov PolicyOverrides) ChildArgs() []string {
	if ov.Empty() {
		return nil
	}
	args := ov.addressArgs()
	args = append(args, ov.switchArgs()...)
	return append(args, ov.carrierArgs()...)
}

// addressArgs renders the named address, profile, and boot-strap fields.
func (ov PolicyOverrides) addressArgs() []string {
	var args []string
	if ov.Profile != "" {
		args = append(args, "--profile", ov.Profile)
	}
	if ov.Listen != "" {
		args = append(args, "--listen", ov.Listen)
	}
	if len(ov.Bootstrap) > 0 {
		args = append(args, "--bootstrap", strings.Join(ov.Bootstrap, ","))
	}
	if ov.Advertise != "" {
		args = append(args, "--advertise="+ov.Advertise)
	}
	return args
}

// switchArgs renders the boolean switches that were named explicitly, including
// an explicit false, which must not read as "unset" in the child.
func (ov PolicyOverrides) switchArgs() []string {
	var args []string
	for _, sw := range []struct {
		name  string
		value *bool
	}{
		{"--offline", ov.Offline},
		{"--no-announce", ov.NoAnnounce},
		{"--local-discovery", ov.LocalDiscovery},
		{"--super-seed", ov.SuperSeed},
	} {
		if sw.value != nil {
			args = append(args, sw.name+"="+strconv.FormatBool(*sw.value))
		}
	}
	return args
}

// carrierArgs renders the relay and webseed origin fields, where an explicit
// empty value clears a saved one instead of leaving it alone.
func (ov PolicyOverrides) carrierArgs() []string {
	var args []string
	if ov.ClearRelay {
		args = append(args, "--relay=")
	} else if ov.RelayEndpoint != "" {
		args = append(args, "--relay="+ov.RelayEndpoint)
	}
	if ov.RelayKeyFile != "" {
		args = append(args, "--relay-key-file="+ov.RelayKeyFile)
	}
	args = append(args, ov.relayPinArgs()...)
	if ov.ClearWebseed {
		args = append(args, "--webseed-listen=")
	} else if ov.WebseedListen != "" {
		args = append(args, "--webseed-listen="+ov.WebseedListen)
	}
	if ov.ClearMetrics {
		args = append(args, "--metrics-listen=")
	} else if ov.MetricsListen != "" {
		args = append(args, "--metrics-listen="+ov.MetricsListen)
	}
	if ov.ClearBlocklist {
		args = append(args, "--blocklist=")
	} else if ov.Blocklist != "" {
		args = append(args, "--blocklist="+ov.Blocklist)
	}
	if ov.Encryption != "" {
		args = append(args, "--encryption="+ov.Encryption)
	}
	return args
}

// CheckNetworkPolicyMatches refuses a start (or a handoff) whose explicit
// settings disagree with the policy a daemon at this state root already
// serves: a second start must never silently accept settings the running
// process ignores, and an automatic handoff must never silently attach a
// restricted request to a daemon configured differently. An absent state
// matches anything; a daemon whose persisted policy predates item 8 refuses
// any explicit request, because the process on disk proves it serves no
// recorded policy at all.
func CheckNetworkPolicyMatches(root string, ov PolicyOverrides) error {
	if ov.Empty() {
		return nil
	}
	cfg, err := LoadConfig(root)
	if errors.Is(err, ErrNoState) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read running daemon policy: %w", err)
	}
	if cfg.Network == nil {
		return fmt.Errorf(
			"running daemon serves no recorded network policy; stop it with 'got daemon stop' and start it again to record one")
	}
	saved := *cfg.Network
	conflicts := policyConflicts(ov, saved)
	if len(conflicts) == 0 {
		return nil
	}
	return fmt.Errorf("running daemon uses %s; %s; stop it with 'got daemon stop' and start it again",
		saved.Describe(), strings.Join(conflicts, "; "))
}

// policyConflicts compares an explicit override set field-wise against the
// policy a running daemon already serves, naming each disagreement the way a
// human would read it: what the daemon does first, what the request asks
// second.
func policyConflicts(ov PolicyOverrides, saved NetworkPolicy) []string {
	var conflicts []string
	conflicts = append(conflicts, scalarConflicts(ov, saved)...)
	if c := offlineConflict(ov, saved); c != "" {
		conflicts = append(conflicts, c)
	}
	conflicts = append(conflicts, bootstrapConflict(ov, saved)...)
	if c := noAnnounceConflict(ov, saved); c != "" {
		conflicts = append(conflicts, c)
	}
	if c := advertiseConflict(ov, saved); c != "" {
		conflicts = append(conflicts, c)
	}
	if c := localDiscoveryConflict(ov, saved); c != "" {
		conflicts = append(conflicts, c)
	}
	if c := superSeedConflict(ov, saved); c != "" {
		conflicts = append(conflicts, c)
	}
	if c := encryptionConflict(ov, saved); c != "" {
		conflicts = append(conflicts, c)
	}
	return append(conflicts, clearedConflicts(ov, saved)...)
}

// clearedConflicts names each saved carrier a request explicitly turns off.
// They live apart from policyConflicts so the list stays one line per field.
func clearedConflicts(ov PolicyOverrides, saved NetworkPolicy) []string {
	var conflicts []string
	if ov.ClearRelay && (saved.RelayEndpoint != "" || saved.RelayKeyFile != "" || saved.RelayCertPin != "") {
		conflicts = append(conflicts, "relay is configured but this request names --relay=")
	}
	if ov.ClearWebseed && saved.WebseedListen != "" {
		conflicts = append(conflicts, "a webseed origin is configured but this request turns it off")
	}
	if ov.ClearMetrics && saved.MetricsListen != "" {
		conflicts = append(conflicts, "a metrics endpoint is configured but this request turns it off")
	}
	if ov.ClearBlocklist && saved.Blocklist != "" {
		conflicts = append(conflicts, "a blocklist is configured but this request turns it off")
	}
	return append(conflicts, relayClearConflicts(ov, saved)...)
}

// scalarConflicts names the pinned string fields a request may re-pin with a
// different value. Keeping them together preserves the field order of the
// rendered conflict list.
func scalarConflicts(ov PolicyOverrides, saved NetworkPolicy) []string {
	var out []string
	pair := func(label, savedVal, requestVal string) {
		if requestVal != "" && requestVal != savedVal {
			out = append(out, fmt.Sprintf("%s %q but this request names %q", label, savedVal, requestVal))
		}
	}
	pair("profile", saved.Profile, ov.Profile)
	pair("swarm listen", saved.Listen, ov.Listen)
	pair("relay endpoint", saved.RelayEndpoint, ov.RelayEndpoint)
	pair("relay key file", saved.RelayKeyFile, ov.RelayKeyFile)
	pair("relay cert pin", saved.RelayCertPin, ov.RelayCertPin)
	pair("webseed listen", saved.WebseedListen, ov.WebseedListen)
	pair("metrics listen", saved.MetricsListen, ov.MetricsListen)
	pair("blocklist", saved.Blocklist, ov.Blocklist)
	return out
}

func offlineConflict(ov PolicyOverrides, saved NetworkPolicy) string {
	if ov.Offline == nil || *ov.Offline == saved.Offline() {
		return ""
	}
	if *ov.Offline {
		return fmt.Sprintf("dht %s but this request names offline", saved.DHT)
	}
	return fmt.Sprintf("dht %s but this request names it on", saved.DHT)
}

func bootstrapConflict(ov PolicyOverrides, saved NetworkPolicy) []string {
	if len(ov.Bootstrap) == 0 || bootstrapEqual(ov.Bootstrap, saved.Bootstrap) {
		return nil
	}
	return []string{fmt.Sprintf("bootstrap %s but this request names %s",
		describeBootstrap(saved.Bootstrap), describeBootstrap(ov.Bootstrap))}
}

func noAnnounceConflict(ov PolicyOverrides, saved NetworkPolicy) string {
	if ov.NoAnnounce == nil || *ov.NoAnnounce == saved.NoAnnounce {
		return ""
	}
	if *ov.NoAnnounce {
		return "announcing is on but this request names --no-announce"
	}
	return "announcing is off but this request enables it"
}

func localDiscoveryConflict(ov PolicyOverrides, saved NetworkPolicy) string {
	if ov.LocalDiscovery == nil || *ov.LocalDiscovery == saved.LocalDiscovery {
		return ""
	}
	if *ov.LocalDiscovery {
		return "local discovery is off but this request enables it"
	}
	return "local discovery is on but this request disables it"
}

func superSeedConflict(ov PolicyOverrides, saved NetworkPolicy) string {
	if ov.SuperSeed == nil || *ov.SuperSeed == saved.SuperSeed {
		return ""
	}
	if *ov.SuperSeed {
		return "super-seeding is off but this request enables it"
	}
	return "super-seeding is on but this request disables it"
}

func advertiseConflict(ov PolicyOverrides, saved NetworkPolicy) string {
	if ov.Advertise == "" || ov.Advertise == saved.Advertise {
		return ""
	}
	return fmt.Sprintf("announce address %q but this request names %q", saved.Advertise, ov.Advertise)
}

// Describe renders the policy the way errors and status name it.
func (p NetworkPolicy) Describe() string {
	parts := []string{"profile " + p.Profile, "swarm listen " + p.Listen, "dht " + p.DHT}
	if len(p.Bootstrap) > 0 {
		parts = append(parts, "bootstrap "+describeBootstrap(p.Bootstrap))
	}
	if p.NoAnnounce {
		parts = append(parts, "no-announce")
	}
	if p.Advertise != "" {
		parts = append(parts, "announce "+p.Advertise)
	}
	if p.LocalDiscovery {
		parts = append(parts, "local discovery")
	}
	if p.SuperSeed {
		parts = append(parts, "super-seed")
	}
	if p.RelayEndpoint != "" {
		parts = append(parts, "relay "+p.RelayEndpoint, "relay key file "+p.RelayKeyFile)
	}
	if p.WebseedListen != "" {
		parts = append(parts, "webseed listen "+p.WebseedListen)
	}
	if p.MetricsListen != "" {
		parts = append(parts, "metrics listen "+p.MetricsListen)
	}
	if p.Blocklist != "" {
		parts = append(parts, "blocklist "+p.Blocklist)
	}
	if p.Encryption != "" {
		parts = append(parts, "encryption "+p.EncryptionPolicy().String())
	}
	return strings.Join(parts, ", ")
}

// describeBootstrap renders a bootstrap list for display.
func describeBootstrap(nodes []string) string {
	if len(nodes) == 0 {
		return "the public routers"
	}
	return "nodes " + strings.Join(nodes, ",")
}

// bootstrapEqual compares two bootstrap lists order-sensitively: the first
// node is the one discovery tries first.
func bootstrapEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
