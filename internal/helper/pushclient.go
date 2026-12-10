// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package helper

// The built-in receive-pack client. When no canonical git is on PATH there is
// no send-pack to drive the remote helper, so `got push` runs the same
// conversation itself: it rides the daemon's authenticated
// Publisher.ReceivePack stream (§12.2) — the identical session the helper
// pipes Git's bytes through — and got's own engine builds and streams the
// pack. Nothing here is a second protocol: advertisement, command frames,
// pack frames and the report-status reply are exactly what Git speaks, seen
// from the other side of the pipe.

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/pijalu/got/internal/daemon"
	"github.com/pijalu/got/internal/gitproto"
	gotdv1 "github.com/pijalu/got/internal/gotd/v1"
	"github.com/pijalu/got/internal/pointer"
)

// PushClient is one built-in push conversation against the daemon that holds
// the signing key. Dial once, open the session, read the advertisement, send
// commands and pack, then read the report.
type PushClient struct {
	client *daemon.Client
	stream gotdv1.Publisher_ReceivePackClient
	closer func()
}

// DialPush connects to the daemon a push is addressed to: a remote endpoint
// when one is configured, otherwise the local daemon behind the state root.
// It never starts a daemon; a missing daemon is the push-refusal error, not a
// reason to spawn one.
func DialPush(ctx context.Context, settings daemon.Settings) (*PushClient, func(), error) {
	client, closeClient, err := dialPushDaemonWith(ctx, settings)
	if err != nil {
		return nil, nil, err
	}
	return &PushClient{client: client, closer: closeClient}, closeClient, nil
}

// dialPushDaemonWith dials the daemon for the resolved settings: the remote
// endpoint when one is configured, otherwise the local daemon behind the
// state root. The helper's flag-driven path (dialPushDaemon) resolves its own
// settings; the built-in push resolves the command's flag set first so
// --daemon-state-dir behaves like every other command's.
func dialPushDaemonWith(ctx context.Context, settings daemon.Settings) (*daemon.Client, func(), error) {
	if !settings.UseDaemon {
		return nil, nil, fmt.Errorf("%w: no daemon policy; start one with 'got daemon start' and register the repository with 'got daemon repo add'", ErrPushNeedsDaemon)
	}
	if settings.Endpoint != "" {
		target := daemon.RemoteTarget{
			Addr:     settings.Endpoint,
			CACert:   os.Getenv(daemon.EnvRemoteCA),
			User:     os.Getenv(daemon.EnvRemoteUser),
			Password: os.Getenv(daemon.EnvPassword),
		}
		c, err := daemon.DialRemote(ctx, target)
		if err != nil {
			return nil, nil, err
		}
		return c, func() { _ = c.Close() }, nil
	}
	c, err := daemon.DialLocal(ctx, settings.StateDir)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: dial the local daemon (%v); start one with 'got daemon start' and register the repository with 'got daemon repo add'", ErrPushNeedsDaemon, err)
	}
	return c, func() { _ = c.Close() }, nil
}

// ReceivePack opens the receive-pack stream and sends the session header for
// one repository identity.
func (p *PushClient) ReceivePack(ctx context.Context, repositoryID string) error {
	stream, err := p.client.ReceivePack(ctx)
	if err != nil {
		return fmt.Errorf("open receive-pack stream: %w", err)
	}
	p.stream = stream
	header := &gotdv1.ReceiveFrame{Payload: &gotdv1.ReceiveFrame_Header{Header: &gotdv1.ReceiveHeader{
		Header:       &gotdv1.RequestHeader{Protocol: daemon.ProtocolVersion, IdempotencyKey: sessionKey()},
		RepositoryId: repositoryID,
	}}}
	if err := p.stream.Send(header); err != nil {
		return fmt.Errorf("send receive-pack header: %w", err)
	}
	return nil
}

// Advertisement receives and parses the daemon's ref advertisement: pkt-lines
// of "<oid> <ref>", the first carrying the server capabilities after a NUL,
// ending at a flush. A repository with no refs advertises
// "<zero> capabilities^{}" instead.
func (p *PushClient) Advertisement() (map[string]string, string, error) {
	ev, err := p.stream.Recv()
	if err != nil {
		return nil, "", explainReadOnly(fmt.Errorf("receive-pack advertisement: %w", err))
	}
	if st := ev.GetStatus(); st != nil {
		return nil, "", explainReadOnly(refusalError(st))
	}
	refs := make(map[string]string)
	var capabilities string
	dec := gitproto.NewDecoder(ev.GetData())
	for {
		payload, isFlush, ok := dec.Next()
		if isFlush || !ok {
			break
		}
		if payload == "" {
			continue
		}
		line := payload
		if idx := strings.IndexByte(line, 0); idx >= 0 {
			capabilities = line[idx+1:]
			line = line[:idx]
		}
		fields := strings.Fields(line)
		if len(fields) != 2 || fields[1] == "capabilities^{}" {
			continue
		}
		refs[fields[1]] = fields[0]
	}
	return refs, capabilities, nil
}

// SendCommand sends one "<old> <new> <ref>" update line. The client
// capabilities attach to the first line only, the way Git sends them.
func (p *PushClient) SendCommand(line, capabilities string) error {
	payload := line
	if capabilities != "" {
		payload += "\x00" + capabilities
	}
	return p.stream.Send(&gotdv1.ReceiveFrame{Payload: &gotdv1.ReceiveFrame_Data{
		Data: []byte(gitproto.Encode(payload)),
	}})
}

// FlushCommands ends the command section: the pack follows.
func (p *PushClient) FlushCommands() error {
	return p.stream.Send(&gotdv1.ReceiveFrame{Payload: &gotdv1.ReceiveFrame_Data{
		Data: []byte(gitproto.Flush()),
	}})
}

// StreamPack streams the pack bytes as data frames and closes the send side,
// which is the pack's delimiter.
func (p *PushClient) StreamPack(pack io.Reader) error {
	buf := make([]byte, 64*1024)
	for {
		n, err := pack.Read(buf)
		if n > 0 {
			if serr := sendPackFrame(p.stream, buf[:n]); serr != nil {
				return serr
			}
		}
		if err == io.EOF {
			return p.stream.CloseSend()
		}
		if err != nil {
			return err
		}
	}
}

// RefReport is the daemon's per-ref result from the report-status reply.
type RefReport struct {
	Ref    string
	OK     bool
	Reason string
}

// Report reads the reply: the per-ref report lines (when report-status was
// negotiated) and the terminal status. The returned error carries a refusal;
// an OK status with per-ref failures reports them through the results.
func (p *PushClient) Report() ([]RefReport, error) {
	var results []RefReport
	for {
		ev, err := p.stream.Recv()
		if err != nil {
			return results, fmt.Errorf("receive-pack reply: %w", err)
		}
		if d := ev.GetData(); d != nil {
			results = appendReportLines(results, d)
		}
		if st := ev.GetStatus(); st != nil {
			if st.Code != gotdv1.ErrorCode_ERROR_CODE_OK {
				return results, refusalError(st)
			}
			return results, nil
		}
	}
}

// appendReportLines parses report-status pkt-lines ("unpack ok", "ok <ref>",
// "ng <ref> <reason>") out of one reply event.
func appendReportLines(results []RefReport, data []byte) []RefReport {
	dec := gitproto.NewDecoder(data)
	for {
		payload, isFlush, ok := dec.Next()
		if isFlush || !ok {
			break
		}
		payload = strings.TrimRight(payload, "\n")
		switch {
		case payload == "" || payload == "unpack ok":
			continue
		case strings.HasPrefix(payload, "unpack "):
			results = append(results, RefReport{Ref: "*", OK: false, Reason: strings.TrimPrefix(payload, "unpack ")})
		case strings.HasPrefix(payload, "ok "):
			results = append(results, RefReport{Ref: strings.TrimPrefix(payload, "ok "), OK: true})
		case strings.HasPrefix(payload, "ng "):
			rest := strings.TrimPrefix(payload, "ng ")
			ref, reason, _ := strings.Cut(rest, " ")
			results = append(results, RefReport{Ref: ref, OK: false, Reason: reason})
		}
	}
	return results
}

// Close releases the RPC connection.
func (p *PushClient) Close() {
	if p.closer != nil {
		p.closer()
	}
}

// RepositoryIDOfPointer reads the repository identity a push is addressed to:
// the remote URL carries the pointer path after the got:: prefix, and the
// pointer names the repository.
func RepositoryIDOfPointer(pointerPath string) (string, error) {
	if pointerPath == "" {
		return "", ErrPushNeedsPointer
	}
	ptr, err := pointer.ReadFile(pointerPath)
	if err != nil {
		return "", fmt.Errorf("%w: %s: %v", ErrPushNeedsPointer, pointerPath, err)
	}
	return ptr.Repository, nil
}
