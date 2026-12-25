// SPDX-License-Identifier: AGPL-3.0-or-later

package measure

import (
	"errors"
	"math"
	"testing"
)

func near(t *testing.T, what string, got, want, tol float64) {
	t.Helper()
	if math.IsNaN(got) || math.Abs(got-want) > tol {
		t.Errorf("%s = %.3f, want %.3f ± %.3f", what, got, want, tol)
	}
}

func steady(fps float64, n int) []float64 {
	ts := make([]float64, n)
	for i := range ts {
		ts[i] = float64(i) / fps
	}
	return ts
}

func TestHeightFormula(t *testing.T) {
	near(t, "0.60 s", HeightCM(0.6), 44.1, 0.1)
	near(t, "0 s", HeightCM(0), 0, 0)
}

// The errors in the brief: 5 cm at 30 fps, 2.5 at 60 and 0.6 at 240.
func TestErrorByFrameRate(t *testing.T) {
	for _, c := range []struct{ fps, err float64 }{{30, 5}, {60, 2.5}, {120, 1.25}, {240, 0.62}} {
		r, err := Jump(steady(c.fps, 400), 10, 10+int(math.Round(0.6*c.fps)), Speed{Factor: 1})
		if err != nil {
			t.Fatal(err)
		}
		near(t, "height", r.Height, 44.1, 0.1)
		near(t, "error above", r.High-r.Height, c.err, 0.25)
		near(t, "error below", r.Height-r.Low, c.err, 0.25)
	}
}

// Wherever the real jump falls between two frames, the range must contain it.
func TestRangeAlwaysHoldsTheTruth(t *testing.T) {
	for _, fps := range []float64{30, 60, 120, 240} {
		ts := steady(fps, 500)
		for k := range 200 {
			start := 0.2 + float64(k)*0.00137
			flight := 0.3 + float64(k)*0.0021
			first := func(at float64) int {
				for i, x := range ts {
					if x >= at {
						return i
					}
				}
				return -1
			}
			r, err := Jump(ts, first(start), first(start+flight), Speed{Factor: 1})
			if err != nil {
				t.Fatal(err)
			}
			if h := HeightCM(flight); h < r.Low-1e-9 || h > r.High+1e-9 {
				t.Fatalf("%v fps: true %.2f outside %.2f to %.2f", fps, h, r.Low, r.High)
			}
		}
	}
}

func TestSlowedClipGivesTheSameHeight(t *testing.T) {
	// 240 fps saved as a 30 fps file: eight times slower.
	r, err := Jump(steady(30, 400), 10, 10+144, Speed{Factor: 1.0 / 8})
	if err != nil {
		t.Fatal(err)
	}
	near(t, "height", r.Height, 44.1, 0.1)
	near(t, "error", r.High-r.Height, 0.62, 0.05)
}

func TestUnevenFrames(t *testing.T) {
	ts := []float64{0, 0.01, 0.02, 0.05, 0.30, 0.60, 0.64, 0.65}
	r, err := Jump(ts, 2, 6, Speed{Factor: 1})
	if err != nil {
		t.Fatal(err)
	}
	near(t, "flight", r.Flight, 0.62, 1e-9)
	near(t, "low", r.Low, HeightCM(0.58), 1e-6) // 0.04 s before the landing frame
	near(t, "high", r.High, HeightCM(0.63), 1e-6)
}

func TestRefusesInsteadOfGuessing(t *testing.T) {
	ts := steady(30, 400)
	nan := steady(30, 400)
	nan[20] = math.NaN()
	for name, c := range map[string]struct {
		ts   []float64
		a, b int
		s    Speed
		want error
	}{
		"unknown speed":     {ts, 10, 28, Speed{}, ErrSpeed},
		"slowed, unnoticed": {ts, 10, 154, Speed{Factor: 1}, ErrImplausible},
		"wrong order":       {ts, 28, 10, Speed{Factor: 1}, ErrOrder},
		"same frame":        {ts, 10, 10, Speed{Factor: 1}, ErrOrder},
		"no frame before":   {ts, 0, 10, Speed{Factor: 1}, ErrFrames},
		"past the end":      {ts, 10, 400, Speed{Factor: 1}, ErrFrames},
		"broken time":       {nan, 10, 20, Speed{Factor: 1}, ErrOrder},
	} {
		if _, err := Jump(c.ts, c.a, c.b, c.s); !errors.Is(err, c.want) {
			t.Errorf("%s: got %v, want %v", name, err, c.want)
		}
	}
}

func TestStopwatch(t *testing.T) {
	for _, c := range []struct{ file, watch, want float64 }{{5, 5.02, 1}, {40, 5.01, 0.125}, {20, 4.96, 0.25}} {
		s, err := SpeedFromStopwatch(1, 1+c.file, 2, 2+c.watch)
		if err != nil {
			t.Fatal(err)
		}
		near(t, "factor", s.Factor, c.want, 1e-9)
	}
	if _, err := SpeedFromStopwatch(0, 10, 0, 7); !errors.Is(err, ErrOddSpeed) {
		t.Errorf("partly slowed clip: got %v", err)
	}
	if _, err := SpeedFromStopwatch(0, 1, 0, 1); !errors.Is(err, ErrStopwatch) {
		t.Errorf("short check: got %v", err)
	}
	if _, err := SpeedFromStopwatch(5, 1, 0, 5); !errors.Is(err, ErrStopwatch) {
		t.Errorf("reversed: got %v", err)
	}
}

func TestFakeImprovementIsNotCelebrated(t *testing.T) {
	at := func(h, e float64) Result { return Result{Height: h, Low: h - e, High: h + e} }
	if c := Compare(at(40, 0.6), at(42, 0.6)); c.Real {
		t.Error("2 cm on 40 cm is within normal day-to-day change")
	}
	if c := Compare(at(40, 5), at(45, 5)); c.Real {
		t.Error("5 cm is within the error of 30 fps video")
	}
	if c := Compare(at(40, 0.6), at(44, 0.6)); !c.Real {
		t.Error("4 cm at 240 fps should count")
	}
	if c := Compare(at(44, 0.6), at(40, 0.6)); !c.Real || c.CM >= 0 {
		t.Error("a real loss must be reported too")
	}
}

func TestReach(t *testing.T) {
	r, err := Reach(225, 263)
	if err != nil {
		t.Fatal(err)
	}
	near(t, "height", r.Height, 38, 1e-9)
	near(t, "error", r.High-r.Height, 1.4, 0.05)
	for _, c := range [][2]float64{{225, 220}, {22, 60}, {225, 500}} {
		if _, err := Reach(c[0], c[1]); err == nil {
			t.Errorf("Reach(%v) accepted", c)
		}
	}
}
