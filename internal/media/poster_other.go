//go:build !darwin && !windows

package media

import (
	"context"
	"image"
	"os"
	"os/exec"
)

func extractPlatformVideoPoster(ctx context.Context, absPath string) (image.Image, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if img, err := extractPosterViaFFmpeg(ctx, absPath); err == nil && img != nil {
		return img, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return extractPosterViaFFmpegThumbnailer(ctx, absPath)
}

func extractPosterViaFFmpegThumbnailer(ctx context.Context, absPath string) (image.Image, error) {
	bin, err := exec.LookPath("ffmpegthumbnailer")
	if err != nil || bin == "" {
		return nil, ErrNoPoster
	}

	runCtx, cancel := context.WithTimeout(ctx, ffmpegPosterTimeout)
	defer cancel()

	tmp, err := os.CreateTemp("", "block-poster-*.jpg")
	if err != nil {
		return nil, ErrNoPoster
	}
	tmpPath := tmp.Name()
	_ = tmp.Close()
	defer os.Remove(tmpPath)

	cmd := exec.CommandContext(runCtx, bin, "-i", absPath, "-o", tmpPath, "-s", "1280", "-q", "8")
	if err := cmd.Run(); err != nil {
		return nil, ErrNoPoster
	}

	raw, err := os.ReadFile(tmpPath)
	if err != nil || len(raw) == 0 || len(raw) > MaxImageBytes {
		return nil, ErrNoPoster
	}
	img, _, _, err := DecodeRaster(raw)
	if err != nil {
		return nil, ErrNoPoster
	}
	return img, nil
}
