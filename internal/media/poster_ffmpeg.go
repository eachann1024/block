package media

import (
	"bytes"
	"context"
	"errors"
	"image"
	"io"
	"os/exec"
	"time"
)

const ffmpegPosterTimeout = 4 * time.Second

func extractPosterViaFFmpeg(ctx context.Context, absPath string) (image.Image, error) {
	ffmpegPath, err := exec.LookPath("ffmpeg")
	if err != nil || ffmpegPath == "" {
		return nil, ErrNoPoster
	}

	runCtx, cancel := context.WithTimeout(ctx, ffmpegPosterTimeout)
	defer cancel()

	// Try t=0 first. If visually rich, return immediately without a second decode.
	firstImg, err := runFFmpegSingleFrame(runCtx, ffmpegPath, absPath, "")
	if err != nil {
		return nil, ErrNoPoster
	}
	firstScore, firstUniform := scorePosterFrame(firstImg)
	if !firstUniform {
		return firstImg, nil
	}

	// Frame 0 is uniform (e.g., fade-in from black); probe 1s if time permits.
	if runCtx.Err() == nil {
		if secondImg, err2 := runFFmpegSingleFrame(runCtx, ffmpegPath, absPath, "1"); err2 == nil {
			secondScore, secondUniform := scorePosterFrame(secondImg)
			if !secondUniform || secondScore > firstScore {
				return secondImg, nil
			}
		}
	}
	return firstImg, nil
}

func runFFmpegSingleFrame(ctx context.Context, ffmpegPath, absPath, seekSec string) (image.Image, error) {
	args := []string{
		"-hide_banner",
		"-loglevel", "error",
		"-nostdin",
	}
	if seekSec != "" {
		args = append(args, "-ss", seekSec)
	}
	args = append(args,
		"-i", absPath,
		"-frames:v", "1",
		"-vf", "scale='min(1280,iw)':'min(1280,ih)':force_original_aspect_ratio=decrease",
		"-f", "image2pipe",
		"-vcodec", "mjpeg",
		"-",
	)

	cmd := exec.CommandContext(ctx, ffmpegPath, args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}

	var buf bytes.Buffer
	_, copyErr := io.Copy(&buf, io.LimitReader(stdout, MaxImageBytes+1))
	waitErr := cmd.Wait()
	if copyErr != nil && !errors.Is(copyErr, io.EOF) {
		return nil, copyErr
	}
	if waitErr != nil || buf.Len() == 0 || buf.Len() > MaxImageBytes {
		return nil, ErrNoPoster
	}

	img, _, _, err := DecodeRaster(buf.Bytes())
	if err != nil {
		return nil, ErrNoPoster
	}
	return img, nil
}
