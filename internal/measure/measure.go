// SPDX-License-Identifier: AGPL-3.0-or-later

// Package measure turns marked video frames into a jump height with an honest
// error. Nothing here guesses: when the true speed of a clip is unknown or the
// answer is implausible, it returns an error instead of a number.
package measure

import (
	"errors"
	"math"
)

// Gravity in m/s².
const Gravity = 9.81

// Errors that the app explains to the user. Each has its own help text.
var (
	ErrOrder       = errors.New("landing_before_takeoff")
	ErrFrames      = errors.New("frame_out_of_range")
	ErrSpeed       = errors.New("speed_unknown")
	ErrImplausible = errors.New("height_implausible")
	ErrStopwatch   = errors.New("stopwatch_too_short")
	ErrOddSpeed    = errors.New("speed_unclear")
)

// maxFlight is longer than any human jump (about 1.5 m high). A longer time
// almost always means that the clip was slowed down.
const maxFlight = 1.1

// HeightCM is the height in centimetres for a time in the air in seconds.
func HeightCM(t float64) float64 { return Gravity * t * t / 8 * 100 }

// Speed converts time in a file into real time.
type Speed struct {
	Factor float64 // real seconds per second in the file; 0 means unknown
	Error  float64 // relative error of Factor, such as 0.005
}

// Result is a measured jump. The true height should lie between Low and High.
type Result struct {
	Flight, Height, Low, High float64
}

// Jump measures a jump from the time of every frame in the file. takeoff is the
// first frame with both feet off the ground and landing the first frame with a
// foot back on it. The real events happened between those frames and the frames
// just before them, which gives the error, also when frames are uneven.
func Jump(times []float64, takeoff, landing int, s Speed) (Result, error) {
	switch {
	case takeoff < 1 || landing >= len(times):
		return Result{}, ErrFrames
	case landing <= takeoff:
		return Result{}, ErrOrder
	case !(s.Factor > 0):
		return Result{}, ErrSpeed
	}
	t := (times[landing] - times[takeoff]) * s.Factor
	if !(t > 0) {
		return Result{}, ErrOrder
	}
	if t > maxFlight {
		return Result{}, ErrImplausible
	}
	shorter := (times[landing] - times[landing-1]) * s.Factor
	longer := (times[takeoff] - times[takeoff-1]) * s.Factor
	low := math.Max(0, t-shorter) * (1 - s.Error)
	high := (t + longer) * (1 + s.Error)
	return Result{Flight: t, Height: HeightCM(t), Low: HeightCM(low), High: HeightCM(high)}, nil
}

// minStopwatch is the shortest stopwatch check that is exact enough.
const minStopwatch = 3.0

// knownSpeeds are the ratios phones use when they slow a clip down.
var knownSpeeds = []float64{1, 1.0 / 2, 1.0 / 4, 1.0 / 5, 1.0 / 8, 1.0 / 10, 1.0 / 16, 1.0 / 32}

// SpeedFromStopwatch compares two moments in the file with the stopwatch times
// visible in them. A ratio that no phone uses is refused: a misread stopwatch or
// a clip with only one slowed part would otherwise give wrong heights for ever.
func SpeedFromStopwatch(file1, file2, watch1, watch2 float64) (Speed, error) {
	file, watch := file2-file1, watch2-watch1
	if !(file > 0) || !(watch >= minStopwatch) {
		return Speed{}, ErrStopwatch
	}
	got := watch / file
	for _, k := range knownSpeeds {
		if math.Abs(got-k)/k <= 0.02 {
			// The clock speed itself is exact; what is left is the small
			// difference between the phone's clock and the file's.
			return Speed{Factor: k, Error: 0.002}, nil
		}
	}
	return Speed{}, ErrOddSpeed
}

// DayToDay is the change between two days that adolescents show without having
// improved. Source: docs/training-sources.md, "Measuring jumps".
const DayToDay = 0.07

// Change says whether two results differ by more than chance.
type Change struct {
	CM     float64
	Needed float64 // a change must be larger than this to count
	Real   bool
}

// Compare compares an earlier result with a later one of the same type.
func Compare(before, after Result) Change {
	spread := func(r Result) float64 { return math.Max(r.High-r.Height, r.Height-r.Low) }
	need := math.Max(math.Hypot(spread(before), spread(after)), DayToDay*before.Height)
	d := after.Height - before.Height
	return Change{CM: d, Needed: need, Real: math.Abs(d) > need}
}

// reachError is how far a mark on a wall or tape is usually off, in cm.
// UNVERIFIED: a cautious assumption, not taken from a study.
const reachError = 1.0

// Reach measures a jump as highest touch minus standing reach, in cm.
func Reach(standing, touch float64) (Result, error) {
	h := touch - standing
	if standing < 100 || standing > 320 || h <= 0 || h > 150 {
		return Result{}, ErrImplausible
	}
	e := math.Hypot(reachError, reachError)
	return Result{Height: h, Low: math.Max(0, h-e), High: h + e}, nil
}
