// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package docsgen

import (
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestNormalizePathsPrefersResolvedTemporaryRoot(t *testing.T) {
	root := t.TempDir()
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	r := terminalRecorder{root: root}
	got := r.normalizePaths(filepath.Join(resolved, "publisher", ".git", "got"))
	if got != "/work/publisher/.git/got" {
		t.Fatalf("normalized path = %q, want one /work prefix (resolved root %q)", got, resolved)
	}
	argv := r.normalizeArgv([]string{"got", "clone", "--pointer", filepath.Join(resolved, "publisher", "pointer.json")})
	if got := argv[3]; got != "/work/publisher/pointer.json" {
		t.Fatalf("normalized argv path = %q, want /work path", got)
	}
}

func TestTerminalComparisonNormalizesJSONEncodedCacheBytes(t *testing.T) {
	input := `{"stdout":"chunks 1 packs 245 bytes\nrepositories 1 total 39796 bytes\n  bytes 39551\n"}`
	got := normalizeTerminalComparison(input)
	for _, want := range []string{"packs <cache-bytes>", "total <cache-bytes>", `\n  bytes <cache-bytes>\n`} {
		if !strings.Contains(got, want) {
			t.Errorf("normalized JSON %q lacks %q", got, want)
		}
	}
}

func TestRedactTerminalPublicAddressesIncludesMagnets(t *testing.T) {
	actual := "2a02:1811:2c0b:d200::1234"
	input := "seeders [[" + actual + "]:6881 192.168.0.137:6881]\n" +
		"magnet:?x.pe=" + url.QueryEscape("["+actual+"]:6881") + "\n"
	got := redactTerminalPublicAddresses(input, []terminalAddressReplacement{{actual: actual, replacement: "2001:db8::1"}})
	if strings.Contains(got, actual) || strings.Contains(got, url.QueryEscape(actual)) {
		t.Fatalf("recording retained the public interface address: %s", got)
	}
	for _, want := range []string{"[2001:db8::1]:6881", url.QueryEscape("[2001:db8::1]:6881"), "192.168.0.137:6881"} {
		if !strings.Contains(got, want) {
			t.Errorf("redacted recording lacks %q: %s", want, got)
		}
	}
}

func TestTerminalComparisonNormalizesHostDependentAdvertisedAddressLists(t *testing.T) {
	ipv4Only := "seeders [192.168.0.137:6881]\nswarm: announced at 192.168.0.137:6881 (private)\nswarm reachability: private-only; forward the swarm port\n"
	publicAndPrivate := "seeders [[2a02:1811:2c0b:d200::1]:6881 10.0.0.2:6881]\nswarm: announced at [2001:db8::1]:6881 (public), 10.0.0.2:6881 (private)\n"
	if normalizeTerminalComparison(ipv4Only) != normalizeTerminalComparison(publicAndPrivate) {
		t.Fatalf("host-dependent addresses changed the replay:\n%q\n%q", normalizeTerminalComparison(ipv4Only), normalizeTerminalComparison(publicAndPrivate))
	}
	changed := strings.Replace(publicAndPrivate, "seeders [", "peers [", 1)
	if normalizeTerminalComparison(ipv4Only) == normalizeTerminalComparison(changed) {
		t.Fatal("address normalization hid an output-label change")
	}
}

func TestTerminalComparisonNormalizesOnlyRepositoryTransferCounters(t *testing.T) {
	input := "  mounted 2 (snapshots 1, chunks 1, other 0); active peers 3\n  verified downloaded 123 bytes, uploaded 456 bytes\n"
	got := normalizeTerminalComparison(input)
	for _, want := range []string{"snapshots 1, chunks 1, other 0", "active peers <count>", "verified <repository-transfer-totals>"} {
		if !strings.Contains(got, want) {
			t.Errorf("normalized statistics %q lacks %q", got, want)
		}
	}
	changed := strings.Replace(input, "chunks 1", "chunks 2", 1)
	if got == normalizeTerminalComparison(changed) {
		t.Fatal("statistics normalization hid an artifact-count change")
	}
}

func TestTerminalComparisonNormalizesBareRevisionVersion(t *testing.T) {
	event := TerminalEvent{
		ID: "publisher-version", Title: "Version", Directory: "publisher",
		Argv: []string{"got", "version"}, Stdout: "got v0.1.2-176-g6766cc7\n",
		Output: "got v0.1.2-176-g6766cc7\n",
	}
	replayed := event
	replayed.Stdout = "got 6766cc7\n"
	replayed.Output = "got 6766cc7\n"
	if terminalFingerprint(event) != terminalFingerprint(replayed) {
		t.Fatal("shallow CI revision was not normalized like a described version")
	}
	replayed.Stdout = "got 6766cc7 unexpected\n"
	replayed.Output = "got 6766cc7 unexpected\n"
	if terminalFingerprint(event) == terminalFingerprint(replayed) {
		t.Fatal("unexpected version output was normalized away")
	}
}

func TestTerminalComparisonNormalizesUploadReports(t *testing.T) {
	event := TerminalEvent{
		ID: "publisher-publish", Title: "Publish", Directory: "publisher",
		Argv: []string{"got", "publish"},
		Stdout: "upload ddcf2735d71039304534459b69aabb2c1d02064a 245\n" +
			"upload dcfdcd941e7f57e6a1873aa10212c5ff1422329e 10436\n",
	}
	event.Output = event.Stdout
	replayed := event
	replayed.Stdout = "upload b1cc18f2c8ad35702329d50a8d72f658ca7a2576 244\n"
	replayed.Output = replayed.Stdout
	if terminalFingerprint(event) != terminalFingerprint(replayed) {
		t.Fatal("equivalent foreground/daemon upload report delta changed comparison")
	}
}

func TestTerminalComparisonNormalizesSlowActivityReports(t *testing.T) {
	event := TerminalEvent{
		ID: "local-publisher-publish", Title: "Publish", Directory: "local publisher",
		Argv: []string{"got", "publish", "--offline"},
	}
	replayed := event
	// A slow CI machine can push command preparation past the 250 ms
	// activity-reporting delay in either direction.
	replayed.Stderr = "still preparing publication: resolving trackers or packing repository\n"
	if terminalFingerprint(event) != terminalFingerprint(replayed) {
		t.Fatal("slow-machine publish activity report changed comparison")
	}
	cloned := event
	cloned.ID = "consumer-clone"
	cloned.Stderr = "still resolving repository or fetching snapshot\nCloning into 'publisher'...\n"
	still := cloned
	still.Stderr = "Cloning into 'publisher'...\n"
	if terminalFingerprint(cloned) != terminalFingerprint(still) {
		t.Fatal("slow-machine clone activity report changed comparison")
	}
	noisy := cloned
	noisy.Stderr = "still resolving repository or fetching snapshot\nunexpected failure\n"
	if terminalFingerprint(cloned) == terminalFingerprint(noisy) {
		t.Fatal("unexpected stderr output was normalized away")
	}
}

func TestRecordedProcessWaitsForAllUploadReports(t *testing.T) {
	process := recordedProcess{
		event:  TerminalEvent{ID: "publisher-publish"},
		output: &terminalBuffer{}, done: make(chan error, 1),
	}
	if _, err := process.output.Write([]byte("upload first 244\n")); err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(10 * time.Millisecond)
		_, _ = process.output.Write([]byte("upload second 10436\n"))
	}()
	if err := process.waitForUploadReports(20*time.Millisecond, time.Second); err != nil {
		t.Fatalf("wait for both upload reports: %v", err)
	}
}

func TestRecordedProcessSettlesWithoutForegroundUploadReports(t *testing.T) {
	process := recordedProcess{
		event:  TerminalEvent{ID: "publisher-publish"},
		output: &terminalBuffer{}, done: make(chan error, 1),
	}
	started := time.Now()
	if err := process.waitForUploadReports(20*time.Millisecond, time.Second); err != nil {
		t.Fatalf("daemon-only upload reports: %v", err)
	}
	if elapsed := time.Since(started); elapsed < 20*time.Millisecond {
		t.Fatalf("returned before the reporting quiet period: %v", elapsed)
	}
}

func TestTerminalFingerprintIgnoresOnlyCombinedStreamInterleaving(t *testing.T) {
	event := TerminalEvent{ID: "publish", Stdout: "beacon one\n", Stderr: "packing repository\n", Output: "packing repository\nbeacon one\n"}
	reordered := event
	reordered.Output = "beacon one\npacking repository\n"
	if terminalFingerprint(event) != terminalFingerprint(reordered) {
		t.Fatal("combined pipe interleaving changed comparison")
	}
	reordered.Stderr = "unexpected failure\n"
	if terminalFingerprint(event) == terminalFingerprint(reordered) {
		t.Fatal("a real stderr change was normalized away")
	}
}

func TestNormalizeTerminalCollapsesOnlyAdjacentTransferSamples(t *testing.T) {
	input := "downloading artifact pack (1.0KiB/4.0KiB) peers=1\n" +
		"downloading artifact pack (2.0KiB/4.0KiB) peers=1\n" +
		"downloading artifact pack (4.0KiB/4.0KiB) peers=1\n" +
		"verified artifact pack\n"
	want := "downloading artifact pack (bytes normalized) peers=N\nverified artifact pack\n"
	if got := normalizeTerminalComparison(input); got != want {
		t.Fatalf("normalized transfer = %q, want %q", got, want)
	}
	other := strings.ReplaceAll(input, "artifact pack", "artifact other")
	if normalizeTerminalComparison(input) == normalizeTerminalComparison(other) {
		t.Fatal("transfer normalization hid an artifact-label change")
	}
}

func TestTerminalFingerprintNormalizesTransferCadenceBeforeJSONEscaping(t *testing.T) {
	first := TerminalEvent{ID: "clone", Argv: []string{"got", "clone"}, Stderr: "downloading artifact pack peers=0\ndownloading artifact pack (2.0KiB/4.0KiB) peers=1\ndownloading artifact pack (4.0KiB/4.0KiB) peers=0\nverified artifact pack\n"}
	second := TerminalEvent{ID: "clone", Argv: []string{"got", "clone"}, Stderr: "downloading artifact pack (4.0KiB/4.0KiB) peers=1\nverified artifact pack\n"}
	if terminalFingerprint(first) != terminalFingerprint(second) {
		t.Fatal("transfer cadence escaped documented normalization")
	}
	second.Stderr = strings.Replace(second.Stderr, "artifact pack", "artifact changed", 1)
	if terminalFingerprint(first) == terminalFingerprint(second) {
		t.Fatal("fingerprint normalization hid an artifact-label change")
	}
}

func TestCompareTerminalRecordingsIncludesExpectedFailures(t *testing.T) {
	recording := TerminalRecording{Schema: 1, Name: "test", Events: []TerminalEvent{
		{ID: "clone", Title: "Clone", Directory: "consumer", Argv: []string{"got", "clone", "gotp1:first"}},
		{ID: "push-denied", Title: "Denied", Directory: "consumer", Argv: []string{"git", "push"}, ExitStatus: 128, ExpectedStatus: 128, Output: "read-only\n"},
	}}
	for i := range recording.Events {
		recording.Events[i].Fingerprint = terminalFingerprint(recording.Events[i])
	}
	replayed := recording
	replayed.Events = append([]TerminalEvent(nil), recording.Events...)
	replayed.Events[0].Argv = []string{"got", "clone", "gotp1:second"}
	replayed.Events[0].Fingerprint = terminalFingerprint(replayed.Events[0])
	if err := CompareTerminalRecordings(recording, replayed); err != nil {
		t.Fatalf("equivalent dynamic token changed comparison: %v", err)
	}
	replayed.Events[1].Stderr = "unexpected success\n"
	replayed.Events[1].Output = "unexpected success\n"
	replayed.Events[1].Fingerprint = terminalFingerprint(replayed.Events[1])
	if err := CompareTerminalRecordings(recording, replayed); err == nil || !strings.Contains(err.Error(), "push-denied") {
		t.Fatalf("expected-failure output change was not reported: %v", err)
	}
}
