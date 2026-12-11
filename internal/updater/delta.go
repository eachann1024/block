package updater

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"block/internal/files"
	"block/internal/updater/bpatch"
)

const (
	ApplyModeFull        = ""
	ApplyModeDeltaBundle = "delta_bundle"
	ApplyModeDeltaExe    = "delta_exe"

	deltaWindowsStagedName = "block.exe.new"
)

var (
	deltaAssetNameRe = regexp.MustCompile(`^block-(macos-arm64|macos-x64|windows-x64|linux-x64)-delta-(\d+\.\d+\.\d+)-to-(\d+\.\d+\.\d+)\.bpatch$`)

	deltaTargetToFullAsset = map[string]string{
		"macos-arm64": "block-macos-arm64.dmg",
		"macos-x64":   "block-macos-x64.dmg",
		"windows-x64": "block-windows-x64-setup.exe",
		"linux-x64":   "block-linux-x64.AppImage",
	}
)

func isStrictLowerHexSHA256(s string) bool {
	if len(s) != 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

func decodeSHA256Hex32(s string) ([32]byte, error) {
	var out [32]byte
	if !isStrictLowerHexSHA256(s) {
		return out, errors.New("invalid sha256 hex")
	}
	b, err := hex.DecodeString(s)
	if err != nil || len(b) != 32 {
		return out, errors.New("invalid sha256 hex")
	}
	copy(out[:], b)
	return out, nil
}

func isDeltaAssetName(name string) bool {
	return deltaAssetNameRe.MatchString(strings.TrimSpace(name))
}

func parseDeltaAssetName(name string) (target, fullAsset, fromVer, toVer string, ok bool) {
	m := deltaAssetNameRe.FindStringSubmatch(name)
	if len(m) != 4 {
		return "", "", "", "", false
	}
	fullAsset = deltaTargetToFullAsset[m[1]]
	if fullAsset == "" || !allowlistedInstallers[fullAsset] {
		return "", "", "", "", false
	}
	return m[1], fullAsset, m[2], m[3], true
}

func matchesOfficialReleaseURL(downloadURL, tag, assetName string) bool {
	cleanTag := strings.TrimSpace(tag)
	if cleanTag == "" || assetName == "" {
		return false
	}
	vTag := cleanTag
	if !strings.HasPrefix(strings.ToLower(cleanTag), "v") {
		vTag = "v" + cleanTag
	}
	expected := fmt.Sprintf("https://github.com/%s/releases/download/%s/%s", PublicRepo, url.PathEscape(cleanTag), assetName)
	expectedV := fmt.Sprintf("https://github.com/%s/releases/download/%s/%s", PublicRepo, url.PathEscape(vTag), assetName)
	return downloadURL == expected || downloadURL == expectedV
}

// IsTrustedDeltaAsset verifies that an incremental patch entry belongs to the official repo,
// matches the strict filename & version allowlist, carries valid lowercase SHA-256 digests,
// and uses a supported bpatch format.
func IsTrustedDeltaAsset(tag string, delta DeltaAsset) bool {
	_, expectedAsset, fromVer, toVer, ok := parseDeltaAssetName(delta.Name)
	if !ok {
		return false
	}
	if delta.Asset != expectedAsset {
		return false
	}
	if delta.FromVersion != fromVer || CompareVersion(fromVer, toVer) >= 0 {
		return false
	}
	tagVer, _, _, tagOK := ParseReleaseTag(tag)
	if !tagOK || tagVer != toVer {
		return false
	}
	if !matchesOfficialReleaseURL(delta.DownloadURL, tag, delta.Name) {
		return false
	}
	if delta.SHA256 != "" {
		if !isStrictLowerHexSHA256(delta.SHA256) {
			return false
		}
	} else if !isStrictLowerHexSHA256(strings.TrimPrefix(delta.Digest, "sha256:")) {
		return false
	}
	if !isStrictLowerHexSHA256(delta.FromSHA256) || !isStrictLowerHexSHA256(delta.ToSHA256) {
		return false
	}
	if delta.Format != bpatch.FormatBrotli && delta.Format != bpatch.FormatXZ {
		return false
	}
	if delta.Size < bpatch.HeaderSize || delta.Size > maxUpdateBytes {
		return false
	}
	return true
}

func deltaFormatCodec(format string) (uint8, bool) {
	switch format {
	case bpatch.FormatBrotli:
		return bpatch.CodecBrotli, true
	case bpatch.FormatXZ:
		return bpatch.CodecXZ, true
	default:
		return 0, false
	}
}

type deltaSelection struct {
	Delta       DeltaAsset
	BasePath    string
	BaseSHA256  string
	ApplyMode   string
	ExpectedHdr bpatch.Header
}

// selectDeltaForDownload performs zero-traffic local preflight checks and picks the best
// matching trusted delta patch for the running installation. Returns nil when ineligible
// or no local baseline matches, allowing the caller to fall back cleanly to full download.
func selectDeltaForDownload(entry ReleaseEntry, asset ReleaseAsset, currentVersion string) (*deltaSelection, string) {
	if len(entry.Deltas) == 0 || asset.Size <= 0 {
		return nil, ""
	}
	candidates := make([]DeltaAsset, 0, len(entry.Deltas))
	for _, d := range entry.Deltas {
		if !IsTrustedDeltaAsset(entry.Tag, d) {
			continue
		}
		if d.Asset != asset.Name {
			continue
		}
		if d.Size <= 0 || d.Size >= asset.Size {
			continue
		}
		candidates = append(candidates, d)
	}
	if len(candidates) == 0 {
		return nil, ""
	}

	var (
		basePath  string
		baseHex   string
		applyMode string
		kind      uint8
	)

	switch runtime.GOOS {
	case "darwin":
		bundle, err := installedMacBundle()
		if err != nil || livesInUpdateStage(bundle) {
			return nil, "mac_not_bundle"
		}
		if strings.Contains(bundle, "/AppTranslocation/") || strings.HasPrefix(bundle, "/Volumes/") {
			return nil, "mac_readonly_location"
		}
		parent := filepath.Dir(bundle)
		probe, err := os.CreateTemp(parent, ".block-writecheck-*")
		if err != nil {
			return nil, "mac_parent_unwritable"
		}
		probeName := probe.Name()
		_ = probe.Close()
		_ = os.Remove(probeName)

		_, hexDigest, err := bpatch.HashMacBundleBase(bundle)
		if err != nil || !isStrictLowerHexSHA256(hexDigest) {
			return nil, "mac_base_hash_failed"
		}
		basePath = bundle
		baseHex = hexDigest
		applyMode = ApplyModeDeltaBundle
		kind = bpatch.KindMacBundle

	case "windows":
		exePath, ok := isWindowsDeltaEligible()
		if !ok {
			return nil, "windows_ineligible"
		}
		_, hexDigest, err := bpatch.HashFile(exePath)
		if err != nil || !isStrictLowerHexSHA256(hexDigest) {
			return nil, "windows_base_hash_failed"
		}
		basePath = exePath
		baseHex = hexDigest
		applyMode = ApplyModeDeltaExe
		kind = bpatch.KindFile

	case "linux":
		if asset.Name != "block-linux-x64.AppImage" {
			return nil, "linux_not_appimage"
		}
		appImage := strings.TrimSpace(os.Getenv("APPIMAGE"))
		if appImage == "" {
			return nil, "linux_no_appimage_env"
		}
		st, err := os.Stat(appImage)
		if err != nil || !st.Mode().IsRegular() {
			return nil, "linux_appimage_unreadable"
		}
		_, hexDigest, err := bpatch.HashFile(appImage)
		if err != nil || !isStrictLowerHexSHA256(hexDigest) {
			return nil, "linux_base_hash_failed"
		}
		basePath = appImage
		baseHex = hexDigest
		applyMode = ApplyModeFull
		kind = bpatch.KindFile

	default:
		return nil, "unsupported_os"
	}

	fullAssetSHA := asset.EffectiveSHA256()
	var best *DeltaAsset
	for i := range candidates {
		d := candidates[i]
		if d.FromSHA256 != baseHex {
			continue
		}
		// Linux AppImage delta restores the exact official full AppImage file.
		if runtime.GOOS == "linux" && fullAssetSHA != "" && d.ToSHA256 != fullAssetSHA {
			continue
		}
		if best == nil {
			cp := d
			best = &cp
			continue
		}
		curBestMatchesVer := best.FromVersion == currentVersion
		candMatchesVer := d.FromVersion == currentVersion
		if candMatchesVer && !curBestMatchesVer {
			cp := d
			best = &cp
		} else if candMatchesVer == curBestMatchesVer && d.Size < best.Size {
			cp := d
			best = &cp
		}
	}
	if best == nil {
		return nil, "no_baseline_match"
	}

	codec, ok := deltaFormatCodec(best.Format)
	if !ok {
		return nil, "unsupported_format"
	}
	fromBytes, err := decodeSHA256Hex32(best.FromSHA256)
	if err != nil {
		return nil, "invalid_from_hash"
	}
	toBytes, err := decodeSHA256Hex32(best.ToSHA256)
	if err != nil {
		return nil, "invalid_to_hash"
	}

	return &deltaSelection{
		Delta:      *best,
		BasePath:   basePath,
		BaseSHA256: baseHex,
		ApplyMode:  applyMode,
		ExpectedHdr: bpatch.Header{
			Codec:      codec,
			Kind:       kind,
			Flags:      0,
			FromSHA256: fromBytes,
			ToSHA256:   toBytes,
		},
	}, ""
}

func verifyDeltaDigestAgainstOfficialGitHub(ctx context.Context, entry ReleaseEntry, delta DeltaAsset) error {
	lookupTags := []string{entry.Tag}
	if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(entry.Tag)), "v") {
		lookupTags = append(lookupTags, "v"+entry.Version)
	}
	relCh := ReleaseStable
	if entry.IsNightly() {
		relCh = ReleaseNightly
	}
	expectedSHA := delta.EffectiveSHA256()
	for _, tag := range lookupTags {
		verifyCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
		rel, rawAssets, err := fetchOfficialReleaseRawByTagForChannel(verifyCtx, tag, relCh)
		cancel()
		if err != nil {
			if errors.Is(err, errReleaseNotFound) {
				continue
			}
			if errors.Is(err, errReleaseRejected) {
				logError("download.official_release_rejected", "version", entry.Version, "tag", tag, "err", err.Error())
				return fmt.Errorf("%w: release is not published on this update channel", errStagedIntegrity)
			}
			// Network-level failure reaching GitHub API: allow mirror fallback so users
			// without direct GitHub connectivity can still apply verified updates.
			logWarn("download.official_digest_check_unreachable", "version", entry.Version, "tag", tag, "asset", delta.Name, "err", SanitizeNetworkError(err))
			return nil
		}
		if rel == nil {
			continue
		}
		for _, a := range rawAssets {
			if a.Name == delta.Name {
				if a.DownloadURL != delta.DownloadURL || !strings.EqualFold(a.EffectiveSHA256(), expectedSHA) {
					logError("download.official_digest_mismatch", "version", entry.Version, "asset", delta.Name)
					return fmt.Errorf("%w: delta digest does not match official GitHub release", errStagedIntegrity)
				}
				return nil
			}
		}
		logError("download.official_asset_missing", "version", entry.Version, "asset", delta.Name)
		return fmt.Errorf("%w: delta asset not listed in official GitHub release", errStagedIntegrity)
	}
	return nil
}

func downloadAndApplyDelta(
	ctx context.Context,
	dataDir string,
	entry ReleaseEntry,
	asset ReleaseAsset,
	sel *deltaSelection,
	mode SourceMode,
	mirrorHint, githubHint ChannelProbe,
	onProgress DownloadProgressCallback,
	commitGuard ...func(commit func() error) error,
) (*VerifiedRecord, error) {
	if sel == nil {
		return nil, errors.New("missing delta selection")
	}
	delta := sel.Delta
	expectedPatchSHA := delta.EffectiveSHA256()
	cands := downloadCandidates(delta.DownloadURL, delta.COSPath, mode, mirrorHint, githubHint)
	if len(cands) == 0 {
		return nil, errors.New("untrusted delta download URL")
	}

	verDir := filepath.Join(updatesRoot(dataDir), entry.Version)
	if err := os.MkdirAll(verDir, 0o700); err != nil {
		return nil, err
	}
	markMacNeverIndex(updatesRoot(dataDir))
	markMacNeverIndex(verDir)

	tempDir, err := os.MkdirTemp(verDir, ".delta-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tempDir)
	patchPartPath := filepath.Join(tempDir, delta.Name)

	logInfo("download.delta_start",
		"version", entry.Version,
		"asset", delta.Name,
		"format", delta.Format,
		"delta_bytes", delta.Size,
		"full_bytes", asset.Size,
		"mode", mode,
		"candidates", len(cands),
	)

	var usedChannel string
	var lastErr error
	for idx, cand := range cands {
		if ctx.Err() != nil {
			_ = os.Remove(patchPartPath)
			return nil, ctx.Err()
		}
		_ = os.Remove(patchPartPath)
		started := time.Now()
		err := downloadOneSource(ctx, cand, patchPartPath, delta.Size, expectedPatchSHA, onProgress)
		elapsedMs := time.Since(started).Milliseconds()
		if err == nil {
			usedChannel = cand.Channel
			lastErr = nil
			logInfo("download.delta_verified", "version", entry.Version, "asset", delta.Name, "channel", cand.Channel, "elapsed_ms", elapsedMs)
			break
		}
		if errors.Is(err, context.Canceled) && ctx.Err() != nil {
			_ = os.Remove(patchPartPath)
			return nil, ctx.Err()
		}
		_, sanErr := classifyNetworkError(err, 0)
		logWarn("download.delta_source_failover", "attempt", idx+1, "asset", delta.Name, "channel", cand.Channel, "elapsed_ms", elapsedMs, "err", sanErr)
		lastErr = err
	}
	if lastErr != nil {
		return nil, lastErr
	}

	if usedChannel == ChannelMirror && !entry.signedMirror {
		if verifyErr := verifyDeltaDigestAgainstOfficialGitHub(ctx, entry, delta); verifyErr != nil {
			return nil, verifyErr
		}
	}

	hdr, err := bpatch.ReadHeaderFile(patchPartPath)
	if err != nil {
		return nil, fmt.Errorf("read delta header failed: %w", err)
	}
	if hdr.FormatName() != delta.Format ||
		hdr.Kind != sel.ExpectedHdr.Kind ||
		hdr.FromHex() != delta.FromSHA256 ||
		hdr.ToHex() != delta.ToSHA256 {
		return nil, errors.New("delta header does not match feed metadata")
	}

	recRelCh := ReleaseStable
	if entry.IsNightly() {
		recRelCh = ReleaseNightly
	}

	runCommit := func(doCommit func() error) error {
		if len(commitGuard) > 0 && commitGuard[0] != nil {
			return commitGuard[0](doCommit)
		}
		return doCommit()
	}

	applyStart := time.Now()
	switch runtime.GOOS {
	case "darwin":
		parent := filepath.Dir(sel.BasePath)
		stage, err := os.MkdirTemp(parent, stageDirPrefix)
		if err != nil {
			return nil, fmt.Errorf("create macOS delta stage failed: %w", err)
		}
		stageCommitted := false
		defer func() {
			if !stageCommitted {
				_ = os.RemoveAll(stage)
			}
		}()
		markMacNeverIndex(stage)

		nextBundle := filepath.Join(stage, "next.bundle")
		gotToHex, err := bpatch.ApplyMacBundle(patchPartPath, sel.BasePath, nextBundle, &sel.ExpectedHdr)
		if err != nil {
			return nil, fmt.Errorf("apply macOS delta failed: %w", err)
		}
		if !strings.EqualFold(gotToHex, delta.ToSHA256) {
			return nil, errors.New("macOS delta output digest mismatch")
		}
		_ = exec.Command(lsregisterBinary, "-u", nextBundle).Run()
		if err := validateMacBundle(nextBundle, entry.Version); err != nil {
			return nil, fmt.Errorf("validate macOS delta bundle failed: %w", err)
		}
		scriptPath := filepath.Join(stage, "install.sh")
		if err := os.WriteFile(scriptPath, []byte(macSwapInstallerScript), 0o700); err != nil {
			return nil, fmt.Errorf("write macOS swap script failed: %w", err)
		}

		rec := &VerifiedRecord{
			Version:        entry.Version,
			Tag:            entry.Tag,
			AssetName:      asset.Name,
			DownloadURL:    asset.DownloadURL,
			SHA256:         asset.EffectiveSHA256(),
			Size:           delta.Size,
			ArchivePath:    nextBundle,
			PublishedAt:    entry.PublishedAt,
			ReleaseURL:     entry.HTMLURL,
			Channel:        usedChannel,
			ReleaseChannel: recRelCh,
			InPlace:        true,
			ApplyMode:      ApplyModeDeltaBundle,
			DeltaAssetName: delta.Name,
			DeltaSHA256:    expectedPatchSHA,
			TargetSHA256:   delta.ToSHA256,
		}
		if err := runCommit(func() error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			discardPreparedStage(dataDir)
			p := preparedStageRecord{
				Path:        stage,
				Bundle:      sel.BasePath,
				Version:     entry.Version,
				ArchivePath: nextBundle,
				SHA256:      rec.SHA256,
				ApplyMode:   ApplyModeDeltaBundle,
			}
			if err := writePreparedStage(dataDir, p); err != nil {
				return err
			}
			raw, err := json.MarshalIndent(rec, "", "  ")
			if err != nil {
				return err
			}
			if err := files.WriteFileAtomic(readyRecordPath(dataDir), raw, 0o600); err != nil {
				return err
			}
			stageCommitted = true
			return nil
		}); err != nil {
			return nil, err
		}
		logInfo("download.delta_applied",
			"version", entry.Version,
			"asset", delta.Name,
			"apply_mode", ApplyModeDeltaBundle,
			"elapsed_ms", time.Since(applyStart).Milliseconds(),
		)
		return rec, nil

	case "windows":
		nextExeTmp := filepath.Join(tempDir, deltaWindowsStagedName)
		gotToHex, err := bpatch.ApplyFile(patchPartPath, sel.BasePath, nextExeTmp, &sel.ExpectedHdr)
		if err != nil {
			return nil, fmt.Errorf("apply Windows delta failed: %w", err)
		}
		if !strings.EqualFold(gotToHex, delta.ToSHA256) {
			return nil, errors.New("Windows delta output digest mismatch")
		}
		finalExePath := filepath.Join(verDir, deltaWindowsStagedName)
		rec := &VerifiedRecord{
			Version:        entry.Version,
			Tag:            entry.Tag,
			AssetName:      asset.Name,
			DownloadURL:    asset.DownloadURL,
			SHA256:         asset.EffectiveSHA256(),
			Size:           delta.Size,
			ArchivePath:    finalExePath,
			PublishedAt:    entry.PublishedAt,
			ReleaseURL:     entry.HTMLURL,
			Channel:        usedChannel,
			ReleaseChannel: recRelCh,
			InPlace:        true,
			ApplyMode:      ApplyModeDeltaExe,
			DeltaAssetName: delta.Name,
			DeltaSHA256:    expectedPatchSHA,
			TargetSHA256:   delta.ToSHA256,
		}
		if err := runCommit(func() error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			_ = os.Remove(finalExePath)
			if err := os.Rename(nextExeTmp, finalExePath); err != nil {
				return err
			}
			raw, err := json.MarshalIndent(rec, "", "  ")
			if err != nil {
				return err
			}
			return files.WriteFileAtomic(readyRecordPath(dataDir), raw, 0o600)
		}); err != nil {
			return nil, err
		}
		logInfo("download.delta_applied",
			"version", entry.Version,
			"asset", delta.Name,
			"apply_mode", ApplyModeDeltaExe,
			"elapsed_ms", time.Since(applyStart).Milliseconds(),
		)
		return rec, nil

	case "linux":
		nextAppImageTmp := filepath.Join(tempDir, asset.Name)
		gotToHex, err := bpatch.ApplyFile(patchPartPath, sel.BasePath, nextAppImageTmp, &sel.ExpectedHdr)
		if err != nil {
			return nil, fmt.Errorf("apply Linux AppImage delta failed: %w", err)
		}
		expectedFullSHA := asset.EffectiveSHA256()
		if !strings.EqualFold(gotToHex, expectedFullSHA) {
			return nil, errors.New("Linux AppImage delta output digest mismatch")
		}
		finalPath := filepath.Join(verDir, asset.Name)
		rec := &VerifiedRecord{
			Version:        entry.Version,
			Tag:            entry.Tag,
			AssetName:      asset.Name,
			DownloadURL:    asset.DownloadURL,
			SHA256:         expectedFullSHA,
			Size:           asset.Size,
			ArchivePath:    finalPath,
			PublishedAt:    entry.PublishedAt,
			ReleaseURL:     entry.HTMLURL,
			Channel:        usedChannel,
			ReleaseChannel: recRelCh,
			InPlace:        true,
		}
		if err := runCommit(func() error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			_ = os.Remove(finalPath)
			if err := os.Rename(nextAppImageTmp, finalPath); err != nil {
				return err
			}
			raw, err := json.MarshalIndent(rec, "", "  ")
			if err != nil {
				return err
			}
			return files.WriteFileAtomic(readyRecordPath(dataDir), raw, 0o600)
		}); err != nil {
			return nil, err
		}
		logInfo("download.delta_applied",
			"version", entry.Version,
			"asset", delta.Name,
			"apply_mode", "appimage_full",
			"elapsed_ms", time.Since(applyStart).Milliseconds(),
		)
		return rec, nil

	default:
		return nil, errors.New("unsupported platform for delta apply")
	}
}

func validateDeltaReadyFromOfficialSourceForChannel(dataDir string, rec *VerifiedRecord, relCh ReleaseChannel) error {
	switch rec.ApplyMode {
	case ApplyModeDeltaBundle:
		if runtime.GOOS != "darwin" {
			return fmt.Errorf("%w: delta bundle record is not valid on this platform", errStagedIntegrity)
		}
	case ApplyModeDeltaExe:
		if runtime.GOOS != "windows" {
			return fmt.Errorf("%w: delta executable record is not valid on this platform", errStagedIntegrity)
		}
	default:
		return fmt.Errorf("%w: unknown staged apply mode", errStagedIntegrity)
	}

	_, expectedFullAsset, fromVer, toVer, ok := parseDeltaAssetName(rec.DeltaAssetName)
	if !ok || expectedFullAsset != rec.AssetName || toVer != rec.Version || CompareVersion(fromVer, toVer) >= 0 {
		return fmt.Errorf("%w: staged delta asset metadata is invalid", errStagedIntegrity)
	}
	deltaSHA := normalizeSHA256Hex(rec.DeltaSHA256)
	targetSHA := normalizeSHA256Hex(rec.TargetSHA256)
	if deltaSHA == "" || targetSHA == "" {
		return fmt.Errorf("%w: staged delta digests are missing or invalid", errStagedIntegrity)
	}

	// Verify local staged payload first before contacting GitHub.
	switch rec.ApplyMode {
	case ApplyModeDeltaBundle:
		bundle, err := installedMacBundle()
		if err != nil || livesInUpdateStage(bundle) {
			return fmt.Errorf("%w: cannot locate installed macOS bundle", errStagedIntegrity)
		}
		cleanArchive := filepath.Clean(rec.ArchivePath)
		stage := filepath.Dir(cleanArchive)
		if filepath.Base(cleanArchive) != "next.bundle" ||
			filepath.Dir(stage) != filepath.Dir(bundle) ||
			!stageDirPattern.MatchString(filepath.Base(stage)) {
			return fmt.Errorf("%w: staged macOS delta bundle path is outside expected stage", errStagedIntegrity)
		}
		stageInfo, err := os.Lstat(stage)
		if err != nil || !stageInfo.IsDir() || stageInfo.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%w: staged macOS delta stage directory is invalid", errStagedIntegrity)
		}
		st, err := os.Lstat(cleanArchive)
		if err != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%w: staged macOS delta bundle is missing or invalid", errStagedIntegrity)
		}
		if err := validateMacBundle(cleanArchive, rec.Version); err != nil {
			return fmt.Errorf("%w: %v", errStagedIntegrity, err)
		}
		_, gotHex, err := bpatch.HashMacBundle(cleanArchive)
		if err != nil || !strings.EqualFold(gotHex, targetSHA) {
			return fmt.Errorf("%w: staged macOS delta bundle hash mismatch", errStagedIntegrity)
		}

	case ApplyModeDeltaExe:
		if _, eligible := isWindowsDeltaEligible(); !eligible {
			return fmt.Errorf("%w: current Windows installation is not eligible for delta apply", errStagedIntegrity)
		}
		expected := filepath.Join(updatesRoot(dataDir), rec.Version, deltaWindowsStagedName)
		if filepath.Clean(rec.ArchivePath) != expected {
			return fmt.Errorf("%w: staged Windows delta path does not match cache directory", errStagedIntegrity)
		}
		root, err := filepath.EvalSymlinks(updatesRoot(dataDir))
		if err != nil {
			return fmt.Errorf("%w: %v", errStagedIntegrity, err)
		}
		resolved, err := filepath.EvalSymlinks(expected)
		if err != nil || resolved != filepath.Join(root, rec.Version, deltaWindowsStagedName) {
			return fmt.Errorf("%w: staged Windows delta must stay in its cache directory", errStagedIntegrity)
		}
		info, err := os.Stat(expected)
		if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > maxUpdateBytes {
			return fmt.Errorf("%w: staged Windows delta file is missing or invalid", errStagedIntegrity)
		}
		_, gotHex, err := bpatch.HashFile(expected)
		if err != nil || !strings.EqualFold(gotHex, targetSHA) {
			return fmt.Errorf("%w: staged Windows delta hash mismatch", errStagedIntegrity)
		}
	}

	// Corroborate delta metadata against official GitHub feed (ToSHA256 + DeltaSHA256)
	// and official GitHub Release API (DeltaAssetName official digest == DeltaSHA256).
	ctx, cancel := context.WithTimeout(context.Background(), 18*time.Second)
	defer cancel()
	var feedRes FeedFetchResult
	var fetchErr error
	if rec.Channel == ChannelMirror {
		if release := signedMirrorRelease(ctx, relCh, rec.Tag); release != nil {
			feedRes = FeedFetchResult{Host: cosHost, Entries: []ReleaseEntry{*release}}
		}
	}
	if len(feedRes.Entries) == 0 {
		feedRes, fetchErr = FetchReleasesRoutedForChannel(ctx, SourceGitHub, relCh, ChannelProbe{}, ChannelProbe{}, nil)
	}
	signed := feedRes.Host == cosHost
	fetchedOfficialFeed := signed || (fetchErr == nil && strings.EqualFold(strings.TrimSpace(feedRes.Host), "raw.githubusercontent.com"))
	var feedUnavailableErr error
	if fetchErr != nil {
		feedUnavailableErr = fetchErr
	} else if !fetchedOfficialFeed {
		// raw.githubusercontent.com failed and FetchReleasesRoutedForChannel fell back to
		// api.github.com (which does not carry feed-level delta ToSHA256 metadata).
		feedUnavailableErr = errors.New("official raw feed unavailable (fell back to GitHub API)")
	}

	feedDeltaVerified := false
	matchedReleaseTag := rec.Tag
	if fetchedOfficialFeed {
		for _, release := range feedRes.Entries {
			if release.Version != rec.Version {
				continue
			}
			tagMatches := release.Tag == rec.Tag
			if !tagMatches {
				normRecVer, _, _, ok := ParseReleaseTag(rec.Tag)
				tagMatches = ok && normRecVer == release.Version && strings.EqualFold(release.Tag, "v"+release.Version)
			}
			if !tagMatches {
				continue
			}
			official, inPlace, _ := PickPlatformAsset(release.Assets, runtime.GOOS, runtime.GOARCH)
			if !inPlace || official == nil || official.Name != rec.AssetName ||
				official.DownloadURL != rec.DownloadURL || !strings.EqualFold(official.EffectiveSHA256(), rec.SHA256) {
				return fmt.Errorf("%w: staged delta parent release asset mismatch", errStagedIntegrity)
			}
			for _, d := range release.Deltas {
				if d.Name == rec.DeltaAssetName &&
					d.Asset == rec.AssetName &&
					strings.EqualFold(d.EffectiveSHA256(), deltaSHA) &&
					strings.EqualFold(d.ToSHA256, targetSHA) {
					feedDeltaVerified = true
					matchedReleaseTag = release.Tag
					rec.Tag = release.Tag
					break
				}
			}
			break
		}
	}

	if signed {
		if feedDeltaVerified {
			return nil
		}
		return fmt.Errorf("%w: delta differs from signed release", errStagedIntegrity)
	}

	// Verify official GitHub Release API attachment digest for DeltaAssetName.
	lookupTags := []string{matchedReleaseTag}
	if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(matchedReleaseTag)), "v") {
		lookupTags = append(lookupTags, "v"+rec.Version)
	}
	apiVerified := false
	var apiTransientErr error
	for _, tag := range lookupTags {
		tagCtx, tagCancel := context.WithTimeout(context.Background(), 15*time.Second)
		rel, rawAssets, tagErr := fetchOfficialReleaseRawByTagForChannel(tagCtx, tag, relCh)
		tagCancel()
		if tagErr != nil {
			if errors.Is(tagErr, errReleaseRejected) {
				return fmt.Errorf("%w: %v", errStagedIntegrity, tagErr)
			}
			if !errors.Is(tagErr, errReleaseNotFound) {
				apiTransientErr = tagErr
			}
			continue
		}
		if rel == nil {
			continue
		}
		foundDelta := false
		for _, a := range rawAssets {
			if a.Name == rec.DeltaAssetName {
				foundDelta = true
				if !matchesOfficialReleaseURL(a.DownloadURL, rel.Tag, rec.DeltaAssetName) ||
					!strings.EqualFold(a.EffectiveSHA256(), deltaSHA) {
					return fmt.Errorf("%w: staged delta digest does not match official GitHub release", errStagedIntegrity)
				}
				apiVerified = true
				rec.Tag = rel.Tag
				break
			}
		}
		if !foundDelta {
			return fmt.Errorf("%w: staged delta asset not found in official GitHub release", errStagedIntegrity)
		}
		break
	}

	if feedDeltaVerified && apiVerified {
		return nil
	}
	if feedDeltaVerified && apiTransientErr != nil {
		// Official raw.githubusercontent.com feed verified DeltaSHA256 + ToSHA256;
		// GitHub API hit a transient error or rate limit.
		logWarn("restore.delta_api_unreachable", "version", rec.Version, "asset", rec.DeltaAssetName, "err", SanitizeNetworkError(apiTransientErr))
		return nil
	}
	if !fetchedOfficialFeed && feedUnavailableErr != nil {
		return fmt.Errorf("cannot verify the staged delta update with GitHub: %w", feedUnavailableErr)
	}
	if !feedDeltaVerified {
		return fmt.Errorf("%w: staged delta update does not match official release feed", errStagedIntegrity)
	}
	if !apiVerified && apiTransientErr != nil {
		return fmt.Errorf("cannot verify the staged delta update with GitHub: %w", apiTransientErr)
	}
	return fmt.Errorf("%w: staged delta update does not match official release metadata", errStagedIntegrity)
}

func cleanupDeltaBundleStage(rec *VerifiedRecord) {
	if runtime.GOOS != "darwin" || rec == nil || rec.ApplyMode != ApplyModeDeltaBundle || rec.ArchivePath == "" {
		return
	}
	cleanArchive := filepath.Clean(rec.ArchivePath)
	if filepath.Base(cleanArchive) != "next.bundle" {
		return
	}
	stage := filepath.Dir(cleanArchive)
	if !stageDirPattern.MatchString(filepath.Base(stage)) {
		return
	}
	_ = os.RemoveAll(stage)
}
