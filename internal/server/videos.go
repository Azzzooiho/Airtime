// SPDX-License-Identifier: AGPL-3.0-or-later

package server

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/azzzooiho/airtime/internal/measure"
	"github.com/azzzooiho/airtime/internal/video"
)

type videoRow struct {
	ID          int64   `json:"id"`
	Name        string  `json:"name"`
	Status      string  `json:"status"`
	Error       string  `json:"error,omitempty"`
	Bytes       int64   `json:"bytes"`
	Width       int     `json:"width"`
	Height      int     `json:"height"`
	Duration    float64 `json:"duration"`
	FPS         float64 `json:"fps"`
	CaptureFPS  float64 `json:"captureFps"`
	SpeedKnown  bool    `json:"speedKnown"`
	SpeedFactor float64 `json:"speedFactor"`
	CreatedAt   int64   `json:"createdAt"`

	info  video.Info
	speed measure.Speed
	mode  sql.NullInt64
}

const videoColumns = `SELECT v.id, v.name, v.status, v.error, v.bytes, v.width, v.height, v.duration, v.time_base, v.ticks, v.created_at,
	v.camera_mode_id, coalesce(m.fps,0), coalesce(m.capture_fps,0), coalesce(m.factor,0), coalesce(m.factor_error,0)
	FROM videos v LEFT JOIN camera_modes m ON m.id = v.camera_mode_id `

func scanVideo(row interface{ Scan(...any) error }) (v videoRow, err error) {
	var ticks string
	if err = row.Scan(&v.ID, &v.Name, &v.Status, &v.Error, &v.Bytes, &v.Width, &v.Height, &v.Duration, &v.info.TimeBase, &ticks, &v.CreatedAt,
		&v.mode, &v.FPS, &v.CaptureFPS, &v.speed.Factor, &v.speed.Error); err != nil {
		return v, err
	}
	v.SpeedKnown, v.SpeedFactor = v.speed.Factor > 0, v.speed.Factor
	return v, json.Unmarshal([]byte(ticks), &v.info.Ticks)
}

func (s *Server) videoByID(ctx context.Context, id int64) (videoRow, error) {
	return scanVideo(s.DB.QueryRowContext(ctx, videoColumns+`WHERE v.id = ?`, id))
}

// readyVideo returns the clip in the address, if it can be measured.
func (s *Server) readyVideo(r *http.Request) (videoRow, error) {
	id, err := pathID(r)
	if err != nil {
		return videoRow{}, err
	}
	v, err := s.videoByID(r.Context(), id)
	if err == nil && v.Status != "ready" {
		err = refuse(http.StatusConflict, "video_not_ready")
	}
	return v, err
}

func (s *Server) videoDir(id int64) string {
	return filepath.Join(s.Dir, "videos", strconv.FormatInt(id, 10))
}

func (s *Server) listVideos(w http.ResponseWriter, r *http.Request) error {
	rows, err := s.DB.QueryContext(r.Context(), videoColumns+`ORDER BY v.id DESC`)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []videoRow{}
	for rows.Next() {
		v, err := scanVideo(rows)
		if err != nil {
			return err
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return reply(w, map[string]any{"videos": out, "diskBytes": s.diskUse(), "maxUpload": s.MaxUpload})
}

func (s *Server) diskUse() (n int64) {
	_ = filepath.WalkDir(filepath.Join(s.Dir, "videos"), func(_ string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			if i, err := d.Info(); err == nil {
				n += i.Size()
			}
		}
		return nil
	})
	return n
}

// postVideo takes the file itself as the request body; the name comes in ?name=.
func (s *Server) postVideo(w http.ResponseWriter, r *http.Request) error {
	select {
	case s.upload <- struct{}{}:
		defer func() { <-s.upload }()
	default:
		return refuse(http.StatusConflict, "upload_busy")
	}
	if r.ContentLength > s.MaxUpload {
		return refuse(http.StatusRequestEntityTooLarge, "video_too_big")
	}
	// Cleaning needs a second copy for a moment, and other programs need room.
	if free, err := freeBytes(s.Dir); err == nil && free < 2*max(r.ContentLength, 0)+(1<<30) {
		return refuse(http.StatusInsufficientStorage, "disk_full")
	}
	tmp, err := os.CreateTemp(filepath.Join(s.Dir, "videos"), "upload-")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	n, err := io.Copy(tmp, http.MaxBytesReader(w, r.Body, s.MaxUpload))
	if err2 := tmp.Close(); err == nil {
		err = err2
	}
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			return err
		}
		return refuse(http.StatusBadRequest, "upload_interrupted")
	}
	head := make([]byte, 16)
	if f, err := os.Open(tmp.Name()); err == nil {
		k, _ := io.ReadFull(f, head)
		head = head[:k]
		_ = f.Close()
	}
	if !video.LooksLikeVideo(head) {
		return video.ErrNotVideo
	}
	name := []rune(filepath.Base(r.URL.Query().Get("name")))
	if len(name) > 100 {
		name = name[:100]
	}
	// "working" hides the clip from the worker until the file is in place.
	res, err := s.DB.ExecContext(r.Context(), `INSERT INTO videos(name, status, bytes, created_at) VALUES(?,'working',?,?)`, string(name), n, s.Now().Unix())
	if err != nil {
		return err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return err
	}
	if err = os.Mkdir(s.videoDir(id), 0o700); err == nil {
		err = os.Rename(tmp.Name(), filepath.Join(s.videoDir(id), "original"))
	}
	if err == nil {
		_, err = s.DB.ExecContext(r.Context(), `UPDATE videos SET status = 'waiting' WHERE id = ?`, id)
	}
	if err != nil {
		_ = os.RemoveAll(s.videoDir(id))
		_, _ = s.DB.ExecContext(context.WithoutCancel(r.Context()), `DELETE FROM videos WHERE id = ?`, id)
		return err
	}
	select {
	case s.wake <- struct{}{}:
	default:
	}
	return reply(w, map[string]int64{"id": id})
}

func (s *Server) getVideo(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	v, err := s.videoByID(r.Context(), id)
	if err != nil {
		return err
	}
	return reply(w, struct {
		videoRow
		Times []float64 `json:"times"`
	}{v, v.info.Times()})
}

func (s *Server) deleteVideo(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	// A clip that is being processed would come back to life.
	res, err := s.DB.ExecContext(r.Context(), `DELETE FROM videos WHERE id = ? AND status <> 'working'`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		if _, err := s.videoByID(r.Context(), id); err != nil {
			return err
		}
		return refuse(http.StatusConflict, "video_not_ready")
	}
	if err := os.RemoveAll(s.videoDir(id)); err != nil {
		return err
	}
	s.note(r.Context(), "video_deleted", "")
	return done(w)
}

func (s *Server) getVideoFile(w http.ResponseWriter, r *http.Request) error {
	v, err := s.readyVideo(r)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "video/mp4")
	http.ServeFile(w, r, filepath.Join(s.videoDir(v.ID), "clip.mp4"))
	return nil
}

// cutFrames prepares pictures of the frames around a moment in the clip.
func (s *Server) cutFrames(w http.ResponseWriter, r *http.Request) error {
	var in struct{ First, Last int }
	if err := read(w, r, &in); err != nil {
		return err
	}
	v, err := s.readyVideo(r)
	if err != nil {
		return err
	}
	if in.First < 0 || in.Last < in.First || in.Last >= len(v.info.Ticks) || in.Last-in.First >= video.MaxWindow {
		return measure.ErrFrames
	}
	// Shares the lock with the worker: one heavy job at a time.
	select {
	case heavy <- struct{}{}:
		defer func() { <-heavy }()
	case <-r.Context().Done():
		return r.Context().Err()
	}
	dir := filepath.Join(s.videoDir(v.ID), "frames")
	// Pictures are only a cache, so keep just the latest range.
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	if err := os.Mkdir(dir, 0o700); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	if err := video.Frames(ctx, filepath.Join(s.videoDir(v.ID), "clip.mp4"), v.info, in.First, in.Last, dir); err != nil {
		return err
	}
	return reply(w, map[string]int{"first": in.First, "last": in.Last})
}

func (s *Server) getFrame(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil || n < 0 {
		return errNotFound
	}
	p := filepath.Join(s.videoDir(id), "frames", strconv.Itoa(n)+".jpg")
	if _, err := os.Stat(p); err != nil {
		return errNotFound
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "private, max-age=3600")
	http.ServeFile(w, r, p)
	return nil
}

// postSpeed is the stopwatch check. Its result counts for every clip of the
// same kind, so jumps measured with an earlier answer are measured again.
func (s *Server) postSpeed(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Frame1, Frame2 int
		Watch1, Watch2 float64
	}
	if err := read(w, r, &in); err != nil {
		return err
	}
	v, err := s.readyVideo(r)
	if err != nil {
		return err
	}
	ts := v.info.Times()
	if in.Frame1 < 0 || in.Frame2 <= in.Frame1 || in.Frame2 >= len(ts) {
		return measure.ErrFrames
	}
	sp, err := measure.SpeedFromStopwatch(ts[in.Frame1], ts[in.Frame2], in.Watch1, in.Watch2)
	if err != nil {
		return err
	}
	tx, err := s.DB.BeginTx(r.Context(), nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(r.Context(), `UPDATE camera_modes SET factor = ?, factor_error = ?, checked_at = ? WHERE id = ?`,
		sp.Factor, sp.Error, s.Now().Unix(), v.mode.Int64); err != nil {
		return err
	}
	if err := remeasure(r.Context(), tx, v.mode.Int64, sp); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.note(r.Context(), "speed_checked", "")
	return reply(w, map[string]float64{"factor": sp.Factor})
}

// remeasure corrects saved jumps after a new speed check. A jump that is no
// longer possible stops the change, so nothing is silently wrong or lost.
func remeasure(ctx context.Context, tx *sql.Tx, mode int64, sp measure.Speed) error {
	rows, err := tx.QueryContext(ctx, `SELECT j.id, j.takeoff_frame, j.landing_frame, v.time_base, v.ticks FROM jumps j JOIN videos v ON v.id = j.video_id WHERE v.camera_mode_id = ?`, mode)
	if err != nil {
		return err
	}
	type fix struct {
		id  int64
		res measure.Result
	}
	var fixes []fix
	for rows.Next() {
		var id int64
		var a, b int
		var in video.Info
		var ticks string
		if err = rows.Scan(&id, &a, &b, &in.TimeBase, &ticks); err == nil {
			err = json.Unmarshal([]byte(ticks), &in.Ticks)
		}
		var res measure.Result
		if err == nil {
			res, err = measure.Jump(in.Times(), a, b, sp)
		}
		if err != nil {
			_ = rows.Close()
			return err
		}
		fixes = append(fixes, fix{id, res})
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	for _, f := range fixes {
		if _, err := tx.ExecContext(ctx, `UPDATE jumps SET flight_seconds = ?, height_cm = ?, low_cm = ?, high_cm = ? WHERE id = ?`,
			f.res.Flight, f.res.Height, f.res.Low, f.res.High, f.id); err != nil {
			return err
		}
	}
	return nil
}

// heavy lets one FFmpeg job run at a time.
var heavy = make(chan struct{}, 1)

// Work processes waiting clips one by one until ctx ends.
func (s *Server) Work(ctx context.Context) {
	// Clips that were half done when the machine stopped start again. One whose
	// upload never finished has no file and is reported as failed.
	if _, err := s.DB.ExecContext(ctx, `UPDATE videos SET status = 'waiting' WHERE status = 'working'`); err != nil {
		s.Log.Error("resume videos", "error", err)
	}
	if old, _ := filepath.Glob(filepath.Join(s.Dir, "videos", "upload-*")); old != nil {
		for _, p := range old {
			_ = os.Remove(p)
		}
	}
	for {
		var id int64
		err := s.DB.QueryRowContext(ctx, `UPDATE videos SET status = 'working' WHERE id = (SELECT id FROM videos WHERE status = 'waiting' ORDER BY id LIMIT 1) RETURNING id`).Scan(&id)
		if err == nil {
			s.process(ctx, id)
			continue
		}
		if !errors.Is(err, sql.ErrNoRows) && ctx.Err() == nil {
			s.Log.Error("next video", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-s.wake:
		case <-time.After(time.Minute):
		}
	}
}

func (s *Server) process(ctx context.Context, id int64) {
	heavy <- struct{}{}
	defer func() { <-heavy }()
	err := s.prepare(ctx, id)
	if err == nil || ctx.Err() != nil {
		return // on shutdown the clip stays "working" and starts again later
	}
	s.Log.Warn("video failed", "id", id, "error", err)
	code := "internal"
	for _, k := range []error{video.ErrNotVideo, video.ErrTooLong, video.ErrTimes} {
		if errors.Is(err, k) {
			code = k.Error()
		}
	}
	if errors.Is(err, context.DeadlineExceeded) {
		code = "video_took_too_long"
	}
	_ = os.RemoveAll(s.videoDir(id)) // nothing private stays behind
	if _, err := s.DB.ExecContext(ctx, `UPDATE videos SET status = 'failed', error = ?, bytes = 0 WHERE id = ?`, code, id); err != nil {
		s.Log.Error("save video", "error", err)
	}
}

func (s *Server) prepare(parent context.Context, id int64) error {
	ctx, cancel := context.WithTimeout(parent, 5*time.Minute)
	defer cancel()
	src, dst := filepath.Join(s.videoDir(id), "original"), filepath.Join(s.videoDir(id), "clip.mp4")
	if _, err := os.Stat(src); err != nil {
		// Either the upload never finished, or the machine stopped between the
		// last two steps below. In that case only the last step is left.
		if _, err := os.Stat(dst); err != nil {
			return fmt.Errorf("%w: the upload is incomplete", video.ErrNotVideo)
		}
		_, err = s.DB.ExecContext(ctx, `UPDATE videos SET status = 'ready' WHERE id = ?`, id)
		return err
	}
	before, err := video.Probe(ctx, src)
	if err != nil {
		return err
	}
	if err := video.Clean(ctx, src, dst); err != nil {
		return err
	}
	in, err := video.Probe(ctx, dst) // what is measured is the clean copy
	if err != nil {
		return err
	}
	if len(in.Ticks) != len(before.Ticks) {
		return fmt.Errorf("%w: %d frames became %d", video.ErrTimes, len(before.Ticks), len(in.Ticks))
	}
	in.CaptureFPS = before.CaptureFPS // removed from the clean copy
	st, err := os.Stat(dst)
	if err != nil {
		return err
	}
	ticks, err := json.Marshal(in.Ticks)
	if err != nil {
		return err
	}
	var mode int64
	if err := s.DB.QueryRowContext(ctx, `INSERT INTO camera_modes(key, fps, capture_fps) VALUES(?,?,?) ON CONFLICT(key) DO UPDATE SET key = key RETURNING id`,
		in.ModeKey(), in.FPS, in.CaptureFPS).Scan(&mode); err != nil {
		return err
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE videos SET bytes = ?, width = ?, height = ?, duration = ?, time_base = ?, ticks = ?, camera_mode_id = ? WHERE id = ?`,
		st.Size(), in.Width, in.Height, in.Duration, in.TimeBase, string(ticks), mode, id); err != nil {
		return err
	}
	// The original still holds the location, so it goes before the clip is ready.
	if err := os.Remove(src); err != nil {
		return err
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE videos SET status = 'ready' WHERE id = ?`, id)
	return err
}
