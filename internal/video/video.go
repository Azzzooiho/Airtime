// SPDX-License-Identifier: AGPL-3.0-or-later

// Package video checks uploaded clips, removes private data from them, reads
// the real time of every frame and cuts out frames as pictures. The work is done
// by FFmpeg, run as a separate program at low priority.
package video

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Errors that the app explains to the user.
var (
	ErrNotVideo = errors.New("not_a_video")
	ErrTooLong  = errors.New("video_too_long")
	ErrTimes    = errors.New("frame_times_unreadable")
)

// Limits that keep a small server responsive.
const (
	MaxSeconds = 300.0 // in the file; a slowed-down clip is longer than the real event
	maxFrames  = 60_000
	MaxWindow  = 400 // frames cut out at once
	frameSide  = 960 // longest side of a frame picture
	maxPixels  = 8192 * 4320
)

// Info describes a clip. Ticks holds the time of every frame in units of
// TimeBase seconds, in the order they are shown.
type Info struct {
	Width, Height int
	Duration      float64
	FPS           float64 // from the middle interval between frames
	CaptureFPS    float64 // what the phone says it filmed at; 0 when it does not say
	Uneven        bool    // some intervals between frames differ a lot
	TimeBase      float64
	Ticks         []int64
}

// Times returns the frame times in seconds.
func (i Info) Times() []float64 {
	out := make([]float64, len(i.Ticks))
	for n, t := range i.Ticks {
		out[n] = float64(t) * i.TimeBase
	}
	return out
}

// ModeKey names the kind of recording, so that one stopwatch check covers every
// clip made the same way. An unusual clip never shares a key with a normal one.
func (i Info) ModeKey() string {
	even := "even"
	if i.Uneven {
		even = "uneven"
	}
	long, short := max(i.Width, i.Height), min(i.Width, i.Height)
	return fmt.Sprintf("%dx%d@%.0f/%.0f/%s", long, short, i.FPS, i.CaptureFPS, even)
}

// run starts a tool at low priority, with a clean environment and no input.
func run(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "nice", append([]string{"-n", "15", name}, args...)...) //nolint:gosec // fixed tools, own paths
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "LC_ALL=C"}
	cmd.WaitDelay = 5 * time.Second
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		msg := errOut.String()
		if len(msg) > 600 {
			msg = msg[len(msg)-600:]
		}
		return nil, fmt.Errorf("%s: %w: %s", name, err, strings.TrimSpace(msg))
	}
	return out.Bytes(), nil
}

// Only plain local files in the formats phones make: no playlists or formats
// that can point to other files or the network.
var safeInput = []string{"-protocol_whitelist", "file", "-format_whitelist", "mov,matroska"}

// LooksLikeVideo checks the first bytes of a file before FFmpeg sees it.
func LooksLikeVideo(head []byte) bool {
	if len(head) >= 12 && string(head[4:8]) == "ftyp" {
		return true
	}
	return len(head) >= 4 && bytes.Equal(head[:4], []byte{0x1a, 0x45, 0xdf, 0xa3}) // WebM and MKV
}

// Probe reads a clip's properties and the time of every frame.
func Probe(ctx context.Context, path string) (Info, error) {
	args := append([]string{"-v", "error"}, safeInput...)
	out, err := run(ctx, "ffprobe", append(args, "-select_streams", "v:0",
		"-show_entries", "stream=width,height,time_base:stream_tags=com.android.capture.fps:format=duration:format_tags=com.android.capture.fps:packet=pts,flags",
		"-of", "json", "file:"+path)...)
	if ctx.Err() != nil {
		return Info{}, ctx.Err()
	}
	if err != nil {
		return Info{}, fmt.Errorf("%w: %w", ErrNotVideo, err)
	}
	var p struct {
		Packets []struct {
			PTS   *int64 `json:"pts"`
			Flags string `json:"flags"`
		} `json:"packets"`
		Streams []struct {
			Width    int               `json:"width"`
			Height   int               `json:"height"`
			TimeBase string            `json:"time_base"`
			Tags     map[string]string `json:"tags"`
		} `json:"streams"`
		Format struct {
			Duration string            `json:"duration"`
			Tags     map[string]string `json:"tags"`
		} `json:"format"`
	}
	if err := json.Unmarshal(out, &p); err != nil {
		return Info{}, fmt.Errorf("%w: %w", ErrNotVideo, err)
	}
	if len(p.Streams) == 0 || p.Streams[0].Width <= 0 || p.Streams[0].Height <= 0 ||
		p.Streams[0].Width*p.Streams[0].Height > maxPixels {
		return Info{}, ErrNotVideo
	}
	s := p.Streams[0]
	in := Info{Width: s.Width, Height: s.Height}
	in.Duration, _ = strconv.ParseFloat(p.Format.Duration, 64)
	if in.Duration > MaxSeconds || len(p.Packets) > maxFrames {
		return Info{}, ErrTooLong
	}
	const tag = "com.android.capture.fps"
	for _, v := range []string{p.Format.Tags[tag], s.Tags[tag]} {
		if f, err := strconv.ParseFloat(v, 64); err == nil && f > 0 && f < 10_000 {
			in.CaptureFPS = f
		}
	}
	var num, den float64
	if _, err := fmt.Sscanf(s.TimeBase, "%g/%g", &num, &den); err != nil || num <= 0 || den <= 0 {
		return Info{}, ErrTimes
	}
	in.TimeBase = num / den // Clean writes MP4 files, whose time base is always one over a whole number
	for _, k := range p.Packets {
		if strings.Contains(k.Flags, "D") { // cut away by an edit; never shown
			continue
		}
		if k.PTS == nil {
			return Info{}, ErrTimes
		}
		in.Ticks = append(in.Ticks, *k.PTS)
	}
	slices.Sort(in.Ticks) // stored in decoding order
	if len(in.Ticks) < 3 {
		return Info{}, ErrTimes
	}
	gaps := make([]int64, len(in.Ticks)-1)
	for i := range gaps {
		if gaps[i] = in.Ticks[i+1] - in.Ticks[i]; gaps[i] <= 0 {
			return Info{}, ErrTimes // two frames at one moment: the times are unreliable
		}
	}
	slices.Sort(gaps)
	mid := gaps[len(gaps)/2]
	in.FPS = 1 / (float64(mid) * in.TimeBase)
	odd := 0
	for _, g := range gaps {
		if r := float64(g) / float64(mid); r < 0.6 || r > 1.6 {
			odd++
		}
	}
	// A dropped frame here and there is normal. More than that means that the
	// speed may change inside the clip.
	in.Uneven = odd > max(2, len(gaps)/50)
	return in, nil
}

// Clean writes a copy without sound, location, device names or any other
// extra data. The picture itself is copied unchanged, with its frame times.
func Clean(ctx context.Context, src, dst string) error {
	args := append([]string{"-v", "error", "-nostdin", "-y"}, safeInput...)
	_, err := run(ctx, "ffmpeg", append(args, "-i", "file:"+src,
		"-map", "0:v:0", "-c", "copy", "-map_metadata", "-1", "-map_metadata:s:v", "-1", "-map_chapters", "-1",
		"-fflags", "+bitexact", "-movflags", "+faststart", "-f", "mp4", "file:"+dst)...)
	return err
}

// Frames cuts out frames first to last (at most MaxWindow) as JPEG pictures in
// dir, named after their number: 120.jpg. It checks that every picture belongs
// to exactly the frame that was asked for.
func Frames(ctx context.Context, path string, in Info, first, last int, dir string) error {
	if first < 0 || last < first || last >= len(in.Ticks) || last-first >= MaxWindow {
		return errors.New("frame_out_of_range")
	}
	tmp, err := os.MkdirTemp(dir, "cut-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	// Pictures are named after their time in ticks. FFmpeg starts decoding a
	// little early and "select" keeps the wanted range.
	start := math.Max(0, float64(in.Ticks[first])*in.TimeBase-0.5)
	args := append([]string{"-v", "error", "-nostdin", "-threads", "1", "-copyts", "-ss", fmt.Sprintf("%.6f", start)}, safeInput...)
	_, err = run(ctx, "ffmpeg", append(args, "-i", "file:"+path, "-map", "0:v:0",
		"-vf", fmt.Sprintf(`select=between(pts\,%d\,%d),scale=%d:%d:force_original_aspect_ratio=decrease:force_divisible_by=2`,
			in.Ticks[first], in.Ticks[last], frameSide, frameSide),
		"-fps_mode", "passthrough", "-enc_time_base", fmt.Sprintf("1:%.0f", 1/in.TimeBase), "-frames:v", strconv.Itoa(last-first+1),
		"-q:v", "4", "-map_metadata", "-1", "-f", "image2", "-frame_pts", "1", "file:"+filepath.Join(tmp, "%d.jpg"))...)
	if err != nil {
		return err
	}
	for n := first; n <= last; n++ {
		if err := os.Rename(filepath.Join(tmp, fmt.Sprintf("%d.jpg", in.Ticks[n])), filepath.Join(dir, fmt.Sprintf("%d.jpg", n))); err != nil {
			return fmt.Errorf("%w: frame %d is missing", ErrTimes, n)
		}
	}
	return nil
}
