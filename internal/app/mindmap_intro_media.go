package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"time"

	"block/internal/model"
	"block/internal/theme"
	"block/internal/updater"
	"github.com/egoist/mygo/ui"
)

const (
	introStallLimit = 6 * time.Second
	introFinalLimit = 20 * time.Second
	introSite       = "https://block.cooool.top/assets/block-"
)

// Only the GitHub Contents API needs a custom media header and a verified
// in-memory download. The native player can stream the other URLs directly.
type introSource struct {
	url           string
	contentSHA256 string
}

func (s introSource) direct() bool {
	return s.contentSHA256 == ""
}

func introHDSources(file, digest string) []introSource {
	return []introSource{
		{url: introSite + file},
		{url: "https://raw.githubusercontent.com/" + updater.PublicRepo + "/main/assets/remote/" + file},
		{url: "https://api.github.com/repos/" + updater.PublicRepo + "/contents/assets/remote/" + file, contentSHA256: digest},
	}
}

// Prefer 4K, then the same H.264 film on Cloudflare and GitHub.
func introSources(lang model.LanguageMode) []introSource {
	suffix := "-zh.mp4"
	digest := "d28b14f2db9016b3407e092d0d77cd85e970f57e752f36d1606128518baa0c42"
	if lang == model.LangEn {
		suffix = "-en.mp4"
		digest = "e7c8394f2b7e59802beb9f35a0dcd8261bf7c1bd36d781c3009363c9e7e45bba"
	}
	return append([]introSource{{url: introSite + "mindmap-v2" + suffix}}, introHDSources("mindmap-v1"+suffix, digest)...)
}

// Nothing is written to disk. Only the last resort holds a full film in memory.
type introStream struct {
	sources []introSource
	next    int
	waiting time.Time     // when the picture stopped moving
	at      time.Duration // last position that played
	resume  bool
	cancel  context.CancelFunc // set while a fallback request is in flight
}

// watchIntroStream moves on to the next source when one fails or stalls, and
// reports false once none is left.
func (w *Workspace) watchIntroStream(c *ui.Context, p *introPlayback) bool {
	s, player := &p.stream, p.player
	if s.cancel != nil {
		return true
	}
	if player.Err() == nil {
		if player.Ready() && s.resume {
			s.resume = false
			player.Seek(s.at)
		}
		if player.Ready() && !player.Buffering() {
			s.at, s.waiting = player.Position(), time.Time{}
			return true
		}
		if !player.Playing() {
			s.waiting = time.Time{}
			return true
		}
		now := c.Now()
		if s.waiting.IsZero() {
			s.waiting = now
		}
		limit := introStallLimit
		if s.next >= len(s.sources) {
			if player.Ready() {
				return true // Nothing left to try. Let it catch up.
			}
			limit = introFinalLimit
		}
		if now.Sub(s.waiting) < limit {
			c.After(250 * time.Millisecond)
			return true
		}
	}
	return w.openNextIntroSource(p)
}

func (w *Workspace) openNextIntroSource(p *introPlayback) bool {
	s := &p.stream
	for s.next < len(s.sources) {
		source := s.sources[s.next]
		s.next++
		if source.direct() {
			if p.switchTo(source.url, nil) {
				return true
			}
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		s.cancel = cancel
		go func() {
			defer cancel()
			data := introContents(ctx, source)
			w.RunOnMain(func() {
				if w.introPlayer != p {
					return
				}
				s.cancel = nil
				// A slow stream can recover during the fetch. Don't rewind it.
				if p.player.Err() == nil && p.player.Ready() && !p.player.Buffering() {
					s.waiting = time.Time{}
					return
				}
				if !p.switchTo("", data) && !w.openNextIntroSource(p) {
					w.closeIntroPlayer()
					w.introPlaybackFailed(p.kind)
				}
				w.RequestRedraw()
			})
		}()
		return true
	}
	return false
}

func introContents(ctx context.Context, source introSource) []byte {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, source.url, nil)
	if err != nil {
		return nil
	}
	req.Header.Set("Accept", "application/vnd.github.raw+json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil
	}
	defer res.Body.Close()
	const maxBytes = 25 << 20
	if res.StatusCode != http.StatusOK || res.ContentLength > maxBytes {
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, maxBytes+1))
	if err != nil || len(data) == 0 || len(data) > maxBytes {
		return nil
	}
	digest := sha256.Sum256(data)
	if hex.EncodeToString(digest[:]) != source.contentSHA256 {
		return nil
	}
	return data
}

// playIntroFilm is only reached from the play button. Showing the card never
// opens a connection or prepares a player.
func (w *Workspace) playIntroFilm() {
	m := w.mindMapIntro
	if m == nil || w.introPlayer != nil {
		return
	}
	m.failed = false
	w.playIntroStream(mindMapFilm, introSources(theme.Language()), false)
}
