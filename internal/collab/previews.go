package collab

import (
	"context"
	"strconv"
	"time"
)

// PreviewProvider only sees a content digest and the current shared document.
// No request can supply a filename, a renderer or arbitrary render input.
type PreviewProvider func(ctx context.Context, key, markdown string) []byte

func (rc *RoomClient) SetPreviewProvider(fn PreviewProvider) {
	rc.mu.Lock()
	rc.previewRevision++
	rc.previewProvider = fn
	rc.mu.Unlock()
}

// Snapshot sharing lasts for this invitation. A change also invalidates any
// in-flight render, even if sharing is turned back on before it completes.
func (rc *RoomClient) SetSnapshots(enabled bool) {
	rc.mu.Lock()
	defer rc.mu.Unlock()
	if rc.mode != ModePlan1Guest && !rc.isFolder && !rc.ending && rc.phase == PhaseConnected {
		rc.snapshots = enabled
		rc.previewRevision++
	}
}

// PreviewSource returns the note and its sharing choice under one lock.
func (rc *RoomClient) PreviewSource() (string, bool) {
	rc.mu.RLock()
	defer rc.mu.RUnlock()
	return rc.notePath, rc.snapshots
}

func (rc *RoomClient) previewAAD(kind, guest string, seq uint64) []byte {
	return []byte(kind + ":" + guest + ":" + strconv.FormatUint(seq, 10) + ":" + rc.roomID)
}

// One worker per host connection keeps rendering and disk reads out of the
// document reader. Limit preview traffic so edits always have queue space.
func (rc *RoomClient) servePreviews(ctx context.Context, jobs <-chan WireEnvelope) {
	for {
		select {
		case <-ctx.Done():
			return
		case env := <-jobs:
			rc.mu.RLock()
			provider, k, epoch, ch := rc.previewProvider, rc.keys, rc.keyEpoch, rc.sendCh
			revision := rc.previewRevision
			rc.mu.RUnlock()
			if ctx.Err() != nil || env.KeyEpoch != epoch || len(env.CipherPayload) > 128 || len(ch) > 16 {
				continue
			}
			ep, key, err := DecryptPayload(k.E2EEKey, rc.previewAAD("request", env.PeerID, env.Seq), env.CipherPayload)
			if err != nil || ep != epoch || len(key) != 43 && string(key) != "catalog" {
				continue
			}
			if provider == nil {
				continue
			}
			body := provider(ctx, string(key), rc.Markdown())
			if ctx.Err() != nil {
				return
			}
			if len(body) == 0 || len(body) > 10<<20 {
				body = []byte("{}")
			}
			out, err := EncryptPayload(k.E2EEKey, epoch, rc.previewAAD("preview", env.PeerID, env.Seq), body)
			if err != nil {
				continue
			}
			raw, err := marshalEnvelope(WireEnvelope{Type: MsgPreview, RoomID: rc.roomID, PeerID: env.PeerID, Seq: env.Seq, KeyEpoch: epoch, CipherPayload: out})
			rc.mu.RLock()
			if err == nil && revision == rc.previewRevision && ch == rc.sendCh && epoch == rc.keyEpoch && rc.phase == PhaseConnected {
				select {
				case ch <- raw:
				default:
				}
			}
			rc.mu.RUnlock()
		}
	}
}

// FetchPreview is the native guest counterpart of the browser's lookup.
func (rc *RoomClient) FetchPreview(ctx context.Context, key string) []byte {
	result := make(chan []byte, 1)
	rc.mu.Lock()
	if rc.phase != PhaseConnected || rc.mode != ModePlan1Guest {
		rc.mu.Unlock()
		return nil
	}
	rc.previewSeq++
	seq, k, epoch := rc.previewSeq, rc.keys, rc.keyEpoch
	if rc.previewPending == nil {
		rc.previewPending = make(map[uint64]chan []byte)
	}
	rc.previewPending[seq] = result
	rc.mu.Unlock()
	defer func() { rc.mu.Lock(); delete(rc.previewPending, seq); rc.mu.Unlock() }()
	enc, err := EncryptPayload(k.E2EEKey, epoch, rc.previewAAD("request", rc.peerID, seq), []byte(key))
	if err != nil || !rc.trySendEnvelope(WireEnvelope{Type: MsgPreviewRequest, RoomID: rc.roomID, PeerID: rc.peerID, KeyEpoch: epoch, Seq: seq, CipherPayload: enc}) {
		return nil
	}
	select {
	case raw := <-result:
		return raw
	case <-time.After(10 * time.Second):
	case <-ctx.Done():
	case <-rc.ctx.Done():
	}
	return nil
}

func (rc *RoomClient) receivePreview(env WireEnvelope) {
	rc.mu.RLock()
	result, k, epoch := rc.previewPending[env.Seq], rc.keys, rc.keyEpoch
	rc.mu.RUnlock()
	if result == nil || env.KeyEpoch != epoch {
		return
	}
	ep, raw, err := DecryptPayload(k.E2EEKey, rc.previewAAD("preview", rc.peerID, env.Seq), env.CipherPayload)
	if err == nil && ep == epoch {
		select {
		case result <- raw:
		default:
		}
	}
}
