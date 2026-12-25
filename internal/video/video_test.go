// SPDX-License-Identifier: AGPL-3.0-or-later

package video

import (
	"context"
	"errors"
	"fmt"
	"image/jpeg"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/azzzooiho/airtime/internal/measure"
)

func ffmpeg(t *testing.T, args ...string) {
	t.Helper()
	out, err := exec.Command("ffmpeg", append([]string{"-v", "error", "-nostdin", "-y"}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("ffmpeg %v: %v\n%s", args, err, out)
	}
}

// clip makes a video whose picture is white exactly while "in the air", from
// 0.5 s for 0.6 s. slow stretches its time afterwards.
func clip(t *testing.T, fps int, slow float64, extra ...string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "clip.mp4")
	args := []string{"-f", "lavfi", "-i", fmt.Sprintf("color=black:s=320x180:r=%d:d=1.6,format=gray,geq=lum='if(between(T,0.4999,1.0999),235,16)',setpts=%g*PTS", fps, slow),
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-preset", "ultrafast", "-bf", "2", "-fps_mode", "passthrough", "-video_track_timescale", "90000"}
	ffmpeg(t, append(append(args, extra...), p)...)
	return p
}

// white tells whether frame n was cut out of the "in the air" part.
func white(t *testing.T, dir string, n int) bool {
	t.Helper()
	f, err := os.Open(filepath.Join(dir, fmt.Sprintf("%d.jpg", n)))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := jpeg.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	r, _, _, _ := img.At(img.Bounds().Dx()/2, img.Bounds().Dy()/2).RGBA()
	return r > 0x8000
}

// The whole chain: clean the clip, read its times, look at the pictures, mark
// the jump and get the known height back.
func TestKnownJump(t *testing.T) {
	for _, c := range []struct {
		name string
		fps  int
		slow float64
	}{{"30", 30, 1}, {"60", 60, 1}, {"120", 120, 1}, {"240", 240, 1}, {"240 saved as 30", 240, 8}} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			ctx, dir := context.Background(), t.TempDir()
			clean := filepath.Join(dir, "clean.mp4")
			if err := Clean(ctx, clip(t, c.fps, c.slow), clean); err != nil {
				t.Fatal(err)
			}
			in, err := Probe(ctx, clean)
			if err != nil {
				t.Fatal(err)
			}
			if want := float64(c.fps) / c.slow; math.Abs(in.FPS-want) > 0.5 || in.Uneven {
				t.Fatalf("fps %.2f uneven %v, want %.0f", in.FPS, in.Uneven, want)
			}
			first, last := int(0.45*float64(c.fps)), int(1.15*float64(c.fps))
			if err := Frames(ctx, clean, in, first, last, dir); err != nil {
				t.Fatal(err)
			}
			up, down := -1, -1
			for n := first; n <= last; n++ {
				if w := white(t, dir, n); w && up < 0 {
					up = n
				} else if !w && up >= 0 && down < 0 {
					down = n
				}
			}
			r, err := measure.Jump(in.Times(), up, down, measure.Speed{Factor: 1 / c.slow})
			if err != nil {
				t.Fatal(err)
			}
			if math.Abs(r.Height-44.1) > 0.2 {
				t.Errorf("height %.2f cm from frames %d to %d, want 44.1", r.Height, up, down)
			}
		})
	}
}

func TestUnevenClip(t *testing.T) {
	// 240 frames a second, with the middle part slowed four times.
	p := filepath.Join(t.TempDir(), "mixed.mp4")
	ffmpeg(t, "-f", "lavfi", "-i", "testsrc=s=320x180:r=240:d=1,setpts='if(lt(N,80),N,if(lt(N,160),80+4*(N-80),400+N-160))/240/TB'",
		"-c:v", "libx264", "-preset", "ultrafast", "-fps_mode", "passthrough", "-video_track_timescale", "90000", p)
	in, err := Probe(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	if !in.Uneven {
		t.Error("a clip with a slowed part must be noticed")
	}
	if !strings.HasSuffix(in.ModeKey(), "uneven") {
		t.Errorf("mode %q hides the uneven frames", in.ModeKey())
	}
}

func TestCleanRemovesPrivateDataAndKeepsTimes(t *testing.T) {
	ctx := context.Background()
	src := clip(t, 60, 1, "-metadata", "location=+48.8584+002.2945/", "-metadata", "com.android.capture.fps=240", "-metadata", "title=secret",
		"-movflags", "use_metadata_tags")
	raw, _ := os.ReadFile(src)
	if !strings.Contains(string(raw), "48.8584") {
		t.Fatal("the test clip should start with a location")
	}
	before, err := Probe(ctx, src)
	if err != nil {
		t.Fatal(err)
	}
	if before.CaptureFPS != 240 {
		t.Errorf("capture fps = %v, want 240", before.CaptureFPS)
	}
	dst := filepath.Join(t.TempDir(), "clean.mp4")
	if err := Clean(ctx, src, dst); err != nil {
		t.Fatal(err)
	}
	raw, _ = os.ReadFile(dst)
	for _, s := range []string{"48.8584", "secret", "capture.fps"} {
		if strings.Contains(string(raw), s) {
			t.Errorf("%q survived cleaning", s)
		}
	}
	after, err := Probe(ctx, dst)
	if err != nil {
		t.Fatal(err)
	}
	gaps := func(in Info) (out []float64) {
		ts := in.Times()
		for i := 1; i < len(ts); i++ {
			out = append(out, math.Round((ts[i]-ts[i-1])*1e5))
		}
		return out
	}
	if !slices.Equal(gaps(before), gaps(after)) {
		t.Error("cleaning changed the frame times")
	}
}

func TestBadUploads(t *testing.T) {
	ctx, dir := context.Background(), t.TempDir()
	write := func(name, s string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	secret := write("secret.txt", "private")
	for name, p := range map[string]string{
		"text":     write("a.mp4", "hello"),
		"empty":    write("b.mp4", ""),
		"playlist": write("c.mp4", "#EXTM3U\n#EXTINF:1,\nfile://"+secret+"\n"),
		"concat":   write("d.mp4", "ffconcat version 1.0\nfile '"+secret+"'\n"),
		"cut off":  write("e.mp4", "\x00\x00\x00\x18ftypmp42\x00\x00\x00\x00"),
	} {
		if _, err := Probe(ctx, p); !errors.Is(err, ErrNotVideo) {
			t.Errorf("%s: got %v, want ErrNotVideo", name, err)
		}
	}
	if LooksLikeVideo([]byte("#EXTM3U\n#EXTINF")) || !LooksLikeVideo([]byte("\x00\x00\x00\x18ftypmp42")) {
		t.Error("first bytes judged wrongly")
	}
	in := Info{Ticks: make([]int64, 1000), TimeBase: 1}
	for _, r := range [][2]int{{-1, 5}, {5, 4}, {0, MaxWindow}, {990, 1000}} {
		if Frames(ctx, "x", in, r[0], r[1], dir) == nil {
			t.Errorf("range %v accepted", r)
		}
	}
}
