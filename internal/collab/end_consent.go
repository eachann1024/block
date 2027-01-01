package collab

import "time"

// Only a freshly created room has a complete vote history. A restored room,
// an unsupported guest or a guest leaving without opting in fails closed.
// Store only aggregate participation in memory after a connection closes.
type endVotes struct {
	enabled      bool
	participated bool
	missing      int
}

func (v *endVotes) join() {
	v.participated = true
	v.missing++
}

func (v *endVotes) set(c *relayConn, consent bool) {
	if c.consent == consent {
		return
	}
	c.consent = consent
	if consent {
		v.missing--
	} else {
		v.missing++
	}
}

func (v endVotes) agreed() bool { return v.enabled && v.participated && v.missing == 0 }

// Host consent stays local. Guests see only their own acknowledged vote.
func (rc *RoomClient) SetEndConsent(allow bool) bool {
	rc.mu.Lock()
	defer rc.mu.Unlock()
	if !rc.endConsent || rc.phase != PhaseConnected || rc.ending || rc.consentPending {
		return false
	}
	if rc.mode != ModePlan1Guest {
		rc.consentGiven = allow
		return true
	}
	raw, err := marshalEnvelope(WireEnvelope{Type: MsgEndConsent, Consent: allow})
	if err != nil {
		return false
	}
	select {
	case rc.sendCh <- raw:
		rc.consentPending = true
		return true
	default:
		return false
	}
}

// Check consent and detach under the same relay lock. For a standalone
// relay, wait for its dedicated close code off the UI thread. A disconnect,
// timeout or ordinary close never counts as consent.
func (rc *RoomClient) endNote(srv *RelayServer) {
	rc.mu.Lock()
	path := rc.notePath
	opted := rc.phase == PhaseConnected && rc.endConsent && rc.consentGiven && !rc.ending
	rc.previewProvider = nil
	rc.previewRevision++
	if opted && rc.mode == ModePlan2Connect {
		raw, _ := marshalEnvelope(WireEnvelope{Type: MsgEndRequest})
		select {
		case rc.sendCh <- raw:
			rc.ending = true
			rc.mu.Unlock()
			go func() {
				select {
				case <-rc.ctx.Done():
				case <-time.After(2 * time.Second):
					rc.Close()
				}
			}()
			return
		default:
		}
	}
	rc.mu.Unlock()
	if rc.mode == ModePlan1Host && srv != nil {
		agreed := srv.EndRoom(rc.roomID)
		if agreed && opted && rc.callbacks.OnConsentedEnd != nil {
			rc.callbacks.OnConsentedEnd(path)
		}
	}
	rc.Close()
}
