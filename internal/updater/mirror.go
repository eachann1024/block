package updater

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"
)

const (
	cosHost         = "block-store-1257312034.cos.ap-guangzhou.myqcloud.com"
	cosPrefix       = "api/store/desktop/"
	edgeHost        = "block.cooool.top"
	edgeRoot        = "https://" + edgeHost + "/api/updates/"
	mirrorPublicKey = "hkVK3PpzB5my39hV+jrBGuKj9cjRPs5n+DwgH52+Fgk="
)

func feedFilename(ch ReleaseChannel) string {
	if ch == ReleaseNightly {
		return "nightly-feed.json"
	}
	return "feed.json"
}

func mirrorFeed(host string, ch ReleaseChannel) LabeledURL {
	root := edgeRoot
	if host == cosHost {
		root = "https://" + cosHost + "/" + cosPrefix + "updates/"
	}
	return LabeledURL{URL: root + feedFilename(ch), Host: host, Channel: ChannelMirror, Kind: "feed", ReleaseChannel: ch}
}

// The sync job signs the exact bytes and the object key only after comparing
// every asset with the GitHub release. Neither bucket writes nor an unsigned
// on-disk cache alone can authorize installation. Reject old signed snapshots.
func verifyMirrorFeed(ch ReleaseChannel, raw []byte, signature string) error {
	key, _ := base64.StdEncoding.DecodeString(mirrorPublicKey)
	sig, err := base64.StdEncoding.DecodeString(signature)
	prefix := cosPrefix + "updates/" + feedFilename(ch) + "\n"
	if err != nil || !ed25519.Verify(key, append([]byte(prefix), raw...), sig) {
		return errors.New("invalid mirror feed signature")
	}
	var doc struct {
		Checked  int64  `json:"cos_checked"`
		Repo     string `json:"repo"`
		Tag      string `json:"latest_tag"`
		Releases []struct {
			Tag string `json:"tag"`
		} `json:"releases"`
	}
	now := time.Now().Unix()
	if json.Unmarshal(raw, &doc) != nil || doc.Repo != PublicRepo || len(doc.Releases) == 0 || doc.Releases[0].Tag != doc.Tag ||
		doc.Checked > now+600 || doc.Checked < now-7*86400 {
		return errors.New("expired or invalid mirror feed")
	}
	return nil
}

// Only the head release was checked against GitHub's asset digests by the
// signing workflow. Older or superseded downloads use exact-tag verification.
func signedMirrorRelease(ctx context.Context, ch ReleaseChannel, tag string) *ReleaseEntry {
	entries, _, _, err := fetchOneCandidateDetailed(ctx, mirrorFeed(cosHost, ch), 2500*time.Millisecond, false)
	if err != nil || len(entries) == 0 || entries[0].Tag != tag || !entries[0].signedMirror {
		return nil
	}
	return &entries[0]
}

var mirrorSlot = regexp.MustCompile(`^(stable|nightly)/[ab]/(delta-([0-9]|[1-3][0-9])\.bpatch|block-[a-zA-Z0-9.-]+)$`)

func downloadCandidates(canonical, slot string, mode SourceMode, mirrorHint, githubHint ChannelProbe) []LabeledURL {
	candidates := CandidateAssetURLsRouted(canonical, mode, mirrorHint, githubHint)
	if mode == SourceGitHub || len(candidates) == 0 || !mirrorSlot.MatchString(slot) {
		return candidates
	}
	// The signed slot is just a location hint. A reused slot must still match
	// the expected response length, COS digest header and downloaded SHA-256.
	cos := LabeledURL{Host: cosHost, URL: "https://" + cosHost + "/" + cosPrefix + slot, Channel: ChannelMirror, Kind: "asset"}
	if candidates[0].Channel == ChannelGitHub && mirrorHint.BestHost != cosHost {
		return slices.Insert(candidates, 1, cos)
	}
	return slices.Insert(candidates, 0, cos)
}

func edgeAssetURL(canonical string) string {
	return edgeRoot + strings.TrimPrefix(canonical, "https://github.com/"+PublicRepo+"/releases/download/")
}
