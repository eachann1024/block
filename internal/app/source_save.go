package app

import (
	"errors"
	"os"
	"strings"
	"sync"
	"time"

	"block/internal/files"
	"block/internal/model"
	"block/internal/theme"
	codeed "github.com/egoist/mygo/ui/editor"
)

const (
	// sourceAsyncSaveThreshold is the byte size above which keystroke export and
	// disk save are debounced and offloaded to a background goroutine.
	// Smaller files remain synchronous so direct readers of Source.Text see updates immediately.
	sourceAsyncSaveThreshold = 256 * 1024
	sourceSaveDebounce       = 250 * time.Millisecond
)

type sourceWriteParams struct {
	path        string
	bom         bool
	encoding    model.TextEncoding
	binaryPlist bool
	expectedFP  int64
	binding     model.VerifiedFileTarget
	hasBind     bool
}

type sourceSaveResult struct {
	version     uint64
	text        string
	newFP       int64
	newInfo     os.FileInfo
	newID       string
	writtenSize int64
	statusMsg   string
	err         error
}

type sourceSaveState struct {
	mu              sync.Mutex
	timer           *time.Timer
	hasPending      bool
	pendingSnap     codeed.Snapshot
	pendingVer      uint64
	pendingParams   sourceWriteParams
	pendingOnRedraw func()
	running         bool
	doneCh          chan struct{}
	result          *sourceSaveResult
	diverged        bool // disk holds a version the buffer has since moved away from
}

func (s *TabSurface) hasUnsettledSave() bool {
	s.saveState.mu.Lock()
	defer s.saveState.mu.Unlock()
	return s.saveState.hasPending || s.saveState.running || s.saveState.result != nil || s.saveState.diverged
}

func (s *TabSurface) setSaveDiverged(v bool) {
	s.saveState.mu.Lock()
	s.saveState.diverged = v
	s.saveState.mu.Unlock()
}

func (s *TabSurface) captureWriteParams() sourceWriteParams {
	expectedFP := s.DiskFingerprint
	if expectedFP == 0 {
		expectedFP = files.SourceTextFingerprint(s.SavedText, s.Source.BOM, s.Source.Encoding)
	}
	var (
		binding model.VerifiedFileTarget
		hasBind bool
	)
	if s.GetBinding != nil {
		binding, hasBind = s.GetBinding()
	}
	return sourceWriteParams{
		path:        s.Path,
		bom:         s.Source.BOM,
		encoding:    s.Source.Encoding,
		binaryPlist: s.Source.BinaryPlist,
		expectedFP:  expectedFP,
		binding:     binding,
		hasBind:     hasBind,
	}
}

func writeSourceTextToDisk(p sourceWriteParams, text string) (newFP int64, newInfo os.FileInfo, newID string, writtenSize int64, statusMsg string, err error) {
	if p.binaryPlist {
		encoded, encErr := files.EncodeBinaryPlist(text)
		if encErr != nil {
			files.LogErrorf("binary plist encode failed: path=%s err=%v", p.path, encErr)
			return 0, nil, "", 0, encErr.Error(), encErr
		}
		if files.ExceedsTextSizeLimit(int64(len(encoded)), int64(len(text))) {
			msg := theme.Tr(
				"文件超过 5 MB 大小上限，未保存",
				"File exceeds 5 MB size limit; changes were not saved",
			)
			files.LogErrorf("source save blocked (size limit): path=%s raw=%d decoded=%d", p.path, len(encoded), len(text))
			return 0, nil, "", 0, msg, errors.New(msg)
		}
		if p.hasBind && p.binding.ConfineRoot != "" {
			newFP, newInfo, newID, err = files.WriteBytesConditionalFingerprintInRoot(
				p.binding.ConfineRoot, p.binding.ConfineRel, encoded, p.expectedFP, p.binding.ConfineRootInfo, p.binding.FileInfo,
			)
		} else if p.hasBind && p.binding.FileInfo != nil {
			newFP, newInfo, newID, err = files.WriteBytesConditionalFingerprintChecked(
				p.path, encoded, p.expectedFP, p.binding.FileInfo,
			)
		} else {
			if err = files.CheckTextVersion(p.path, p.expectedFP); err == nil {
				newFP, err = files.WriteBytesAtomic(p.path, encoded)
				if err == nil {
					if st, stErr := os.Lstat(p.path); stErr == nil {
						newInfo = st
						newID = files.FileIdentityToken(st, nil)
					}
				}
			}
		}
		if err != nil {
			files.LogErrorf("source save failed: path=%s err=%v", p.path, err)
			return 0, nil, "", 0, err.Error(), err
		}
		return newFP, newInfo, newID, int64(len(encoded)), "", nil
	}

	encodedSize := files.EncodedSourceByteLen(text, p.bom, p.encoding)
	decodedSize := int64(len(text))
	if files.ExceedsTextSizeLimit(encodedSize, decodedSize) {
		msg := theme.Tr(
			"文件超过 5 MB 大小上限，未保存",
			"File exceeds 5 MB size limit; changes were not saved",
		)
		files.LogErrorf("source save blocked (size limit): path=%s raw=%d decoded=%d", p.path, encodedSize, decodedSize)
		return 0, nil, "", 0, msg, errors.New(msg)
	}

	if p.hasBind && (p.binding.ConfineRoot != "" || p.binding.FileInfo != nil) {
		rawBytes := files.EncodeSourceText(text, p.bom, p.encoding)
		writtenSize = int64(len(rawBytes))
		if p.binding.ConfineRoot != "" {
			newFP, newInfo, newID, err = files.WriteBytesConditionalFingerprintInRoot(
				p.binding.ConfineRoot, p.binding.ConfineRel, rawBytes, p.expectedFP, p.binding.ConfineRootInfo, p.binding.FileInfo,
			)
		} else {
			newFP, newInfo, newID, err = files.WriteBytesConditionalFingerprintChecked(
				p.path, rawBytes, p.expectedFP, p.binding.FileInfo,
			)
		}
	} else {
		err = files.CheckTextVersion(p.path, p.expectedFP)
		if err == nil {
			newFP, writtenSize, err = files.WriteSourceFileAtomic(p.path, text, p.bom, p.encoding)
			if err == nil {
				if st, stErr := os.Lstat(p.path); stErr == nil {
					newInfo = st
					newID = files.FileIdentityToken(st, nil)
				}
			}
		}
	}
	if err != nil {
		files.LogErrorf("source save failed: path=%s err=%v", p.path, err)
		return 0, nil, "", 0, err.Error(), err
	}
	return newFP, newInfo, newID, writtenSize, "", nil
}

func (s *TabSurface) scheduleAsyncSourceSave(snap codeed.Snapshot, ver uint64) {
	if s == nil || s.Source.ReadOnly {
		return
	}
	params := s.captureWriteParams()
	onRedraw := s.OnRedraw

	s.saveState.mu.Lock()
	s.saveState.hasPending = true
	s.saveState.pendingSnap = snap
	s.saveState.pendingVer = ver
	s.saveState.pendingParams = params
	s.saveState.pendingOnRedraw = onRedraw
	if s.saveState.timer != nil {
		s.saveState.timer.Reset(sourceSaveDebounce)
	} else {
		s.saveState.timer = time.AfterFunc(sourceSaveDebounce, s.kickAsyncSourceSave)
	}
	s.saveState.mu.Unlock()
}

func (s *TabSurface) kickAsyncSourceSave() {
	s.saveState.mu.Lock()
	s.saveState.timer = nil
	if !s.saveState.hasPending || s.saveState.running {
		s.saveState.mu.Unlock()
		return
	}
	s.saveState.running = true
	s.saveState.doneCh = make(chan struct{})
	s.saveState.mu.Unlock()

	go s.runAsyncSourceSave()
}

func (s *TabSurface) runAsyncSourceSave() {
	var (
		hasLastFP bool
		lastFP    int64
		lastInfo  os.FileInfo
	)
	for {
		s.saveState.mu.Lock()
		if !s.saveState.hasPending {
			s.saveState.running = false
			ch := s.saveState.doneCh
			s.saveState.doneCh = nil
			s.saveState.mu.Unlock()
			if ch != nil {
				close(ch)
			}
			return
		}
		snap := s.saveState.pendingSnap
		ver := s.saveState.pendingVer
		params := s.saveState.pendingParams
		onRedraw := s.saveState.pendingOnRedraw
		s.saveState.hasPending = false
		s.saveState.mu.Unlock()

		if hasLastFP {
			params.expectedFP = lastFP
			if lastInfo != nil && params.hasBind {
				params.binding.FileInfo = lastInfo
			}
		}

		var sb strings.Builder
		_, _ = snap.WriteTo(&sb)
		text := sb.String()

		newFP, newInfo, newID, writtenSize, statusMsg, err := writeSourceTextToDisk(params, text)
		if err == nil {
			hasLastFP = true
			lastFP = newFP
			if newInfo != nil {
				lastInfo = newInfo
			}
		}

		s.saveState.mu.Lock()
		s.saveState.result = &sourceSaveResult{
			version:     ver,
			text:        text,
			newFP:       newFP,
			newInfo:     newInfo,
			newID:       newID,
			writtenSize: writtenSize,
			statusMsg:   statusMsg,
			err:         err,
		}
		s.saveState.mu.Unlock()

		if onRedraw != nil {
			onRedraw()
		}
	}
}

func (s *TabSurface) applyPendingSaveResult() {
	if s == nil {
		return
	}
	s.saveState.mu.Lock()
	res := s.saveState.result
	s.saveState.result = nil
	s.saveState.mu.Unlock()
	if res == nil {
		return
	}
	if res.err != nil {
		s.StatusMsg = res.statusMsg
		return
	}
	if res.newInfo != nil && s.OnSavedIdentity != nil {
		s.OnSavedIdentity(res.newInfo, res.newID)
	}
	s.SavedText = res.text
	s.DiskFingerprint = res.newFP
	s.Source.DiskFingerprint = res.newFP
	s.FileSize = res.writtenSize
	s.StatusMsg = ""
	current := s.code != nil && s.code.Buffer != nil && s.code.Buffer.Version() == res.version
	s.setSaveDiverged(!current)
	if current {
		s.Source.Text = res.text
		s.code.Buffer.MarkSaved()
	}
}

func (s *TabSurface) cancelAndWaitAsyncSave() {
	if s == nil {
		return
	}
	s.saveState.mu.Lock()
	if s.saveState.timer != nil {
		s.saveState.timer.Stop()
		s.saveState.timer = nil
	}
	s.saveState.hasPending = false
	var ch chan struct{}
	if s.saveState.running {
		ch = s.saveState.doneCh
	}
	s.saveState.mu.Unlock()
	if ch != nil {
		<-ch
	}
	s.applyPendingSaveResult()
}

func (s *TabSurface) syncBufferToSource() {
	if s == nil || s.Source.ReadOnly || s.code == nil || s.code.Buffer == nil {
		return
	}
	var sb strings.Builder
	_, _ = s.code.Buffer.WriteTo(&sb)
	s.Source.Text = sb.String()
}
