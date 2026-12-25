// SPDX-License-Identifier: AGPL-3.0-or-later

package server

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/azzzooiho/airtime/internal/brand"
	"github.com/azzzooiho/airtime/internal/measure"
)

// Jump types never share a chart or a record.
var jumpTypes = []string{"hips", "arms", "approach"}

type jumpInput struct {
	VideoID   int64  `json:"videoId"`
	Type      string `json:"type"`
	Takeoff   int    `json:"takeoff"`
	Landing   int    `json:"landing"`
	BentKnees bool   `json:"bentKnees"`
	JumpedAt  int64  `json:"jumpedAt"`
}

type resultJSON struct {
	Flight float64 `json:"flightSeconds"`
	Height float64 `json:"heightCm"`
	Low    float64 `json:"lowCm"`
	High   float64 `json:"highCm"`
}

func asJSON(r measure.Result) resultJSON { return resultJSON{r.Flight, r.Height, r.Low, r.High} }

// when accepts a time in the past; 0 means now.
func (s *Server) when(unix int64) (int64, error) {
	now := s.Now()
	if unix == 0 {
		return now.Unix(), nil
	}
	if unix < 946684800 || unix > now.Add(24*time.Hour).Unix() {
		return 0, refuse(http.StatusUnprocessableEntity, "bad_date")
	}
	return unix, nil
}

func (s *Server) measureJump(ctx context.Context, in jumpInput) (measure.Result, error) {
	if !slices.Contains(jumpTypes, in.Type) {
		return measure.Result{}, refuse(http.StatusUnprocessableEntity, "bad_jump_type")
	}
	v, err := s.videoByID(ctx, in.VideoID)
	if err != nil {
		return measure.Result{}, err
	}
	if v.Status != "ready" {
		return measure.Result{}, refuse(http.StatusConflict, "video_not_ready")
	}
	return measure.Jump(v.info.Times(), in.Takeoff, in.Landing, v.speed)
}

func (s *Server) previewJump(w http.ResponseWriter, r *http.Request) error {
	var in jumpInput
	if err := read(w, r, &in); err != nil {
		return err
	}
	res, err := s.measureJump(r.Context(), in)
	if err != nil {
		return err
	}
	return reply(w, asJSON(res))
}

func (s *Server) postJump(w http.ResponseWriter, r *http.Request) error {
	var in jumpInput
	if err := read(w, r, &in); err != nil {
		return err
	}
	at, err := s.when(in.JumpedAt)
	if err != nil {
		return err
	}
	res, err := s.measureJump(r.Context(), in)
	if err != nil {
		return err
	}
	out, err := s.DB.ExecContext(r.Context(), `INSERT INTO jumps(type, video_id, takeoff_frame, landing_frame, flight_seconds, height_cm, low_cm, high_cm, bent_knees, jumped_at) VALUES(?,?,?,?,?,?,?,?,?,?)`,
		in.Type, in.VideoID, in.Takeoff, in.Landing, res.Flight, res.Height, res.Low, res.High, in.BentKnees, at)
	if err != nil {
		return err
	}
	id, err := out.LastInsertId()
	if err != nil {
		return err
	}
	return reply(w, map[string]any{"id": id, "result": asJSON(res)})
}

type jumpRow struct {
	ID        int64  `json:"id"`
	Type      string `json:"type"`
	VideoID   *int64 `json:"videoId"`
	Takeoff   int    `json:"takeoff"`
	Landing   int    `json:"landing"`
	BentKnees bool   `json:"bentKnees"`
	JumpedAt  int64  `json:"jumpedAt"`
	resultJSON
}

func (s *Server) jumps(ctx context.Context) ([]jumpRow, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, type, video_id, takeoff_frame, landing_frame, bent_knees, jumped_at, flight_seconds, height_cm, low_cm, high_cm FROM jumps ORDER BY jumped_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []jumpRow{}
	for rows.Next() {
		var j jumpRow
		if err := rows.Scan(&j.ID, &j.Type, &j.VideoID, &j.Takeoff, &j.Landing, &j.BentKnees, &j.JumpedAt, &j.Flight, &j.Height, &j.Low, &j.High); err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

type typeHistory struct {
	Type   string    `json:"type"`
	Jumps  []jumpRow `json:"jumps"`
	BestID int64     `json:"bestId"` // 0 when there is none
	// Change from the best jump of the first day to that of the latest day.
	Change *changeJSON `json:"change"`
}

type changeJSON struct {
	CM     float64 `json:"cm"`
	Needed float64 `json:"neededCm"`
	Real   bool    `json:"real"`
}

// listJumps returns one separate history for each jump type. Jumps that landed
// with bent knees are shown but never count as a record or as progress.
func (s *Server) listJumps(w http.ResponseWriter, r *http.Request) error {
	all, err := s.jumps(r.Context())
	if err != nil {
		return err
	}
	out := []typeHistory{}
	for _, t := range jumpTypes {
		h := typeHistory{Type: t, Jumps: []jumpRow{}}
		var best jumpRow
		type day struct {
			key  string
			best jumpRow
		}
		var days []day
		for _, j := range all {
			if j.Type != t {
				continue
			}
			h.Jumps = append(h.Jumps, j)
			if j.BentKnees {
				continue
			}
			if j.Height > best.Height {
				best = j
			}
			key := time.Unix(j.JumpedAt, 0).Format(time.DateOnly)
			if len(days) == 0 || days[len(days)-1].key != key {
				days = append(days, day{key, j})
			} else if j.Height > days[len(days)-1].best.Height {
				days[len(days)-1].best = j
			}
		}
		h.BestID = best.ID
		if len(days) > 1 {
			res := func(j jumpRow) measure.Result { return measure.Result{Height: j.Height, Low: j.Low, High: j.High} }
			c := measure.Compare(res(days[0].best), res(days[len(days)-1].best))
			h.Change = &changeJSON{c.CM, c.Needed, c.Real}
		}
		out = append(out, h)
	}
	return reply(w, out)
}

func (s *Server) deleteJump(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := s.deleteRow(r.Context(), "jumps", id); err != nil {
		return err
	}
	return done(w)
}

type reachRow struct {
	ID       int64   `json:"id"`
	Type     string  `json:"type"`
	Standing float64 `json:"standingCm"`
	Touch    float64 `json:"touchCm"`
	TestedAt int64   `json:"testedAt"`
	resultJSON
}

func (s *Server) postReach(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Type       string
		StandingCm float64
		TouchCm    float64
		TestedAt   int64
	}
	if err := read(w, r, &in); err != nil {
		return err
	}
	if !slices.Contains(jumpTypes, in.Type) {
		return refuse(http.StatusUnprocessableEntity, "bad_jump_type")
	}
	at, err := s.when(in.TestedAt)
	if err != nil {
		return err
	}
	res, err := measure.Reach(in.StandingCm, in.TouchCm)
	if err != nil {
		return refuse(http.StatusUnprocessableEntity, "reach_implausible")
	}
	if _, err := s.DB.ExecContext(r.Context(), `INSERT INTO reach_tests(type, standing_cm, touch_cm, tested_at) VALUES(?,?,?,?)`, in.Type, in.StandingCm, in.TouchCm, at); err != nil {
		return err
	}
	return reply(w, asJSON(res))
}

func (s *Server) reach(ctx context.Context) ([]reachRow, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, type, standing_cm, touch_cm, tested_at FROM reach_tests ORDER BY tested_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []reachRow{}
	for rows.Next() {
		var t reachRow
		if err := rows.Scan(&t.ID, &t.Type, &t.Standing, &t.Touch, &t.TestedAt); err != nil {
			return nil, err
		}
		res, err := measure.Reach(t.Standing, t.Touch)
		if err != nil {
			return nil, err
		}
		t.resultJSON = asJSON(res)
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Server) listReach(w http.ResponseWriter, r *http.Request) error {
	rows, err := s.reach(r.Context())
	if err != nil {
		return err
	}
	return reply(w, rows)
}

func (s *Server) deleteReach(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := s.deleteRow(r.Context(), "reach_tests", id); err != nil {
		return err
	}
	return done(w)
}

// export returns a ZIP with everything measured, as JSON and as CSV tables.
// Videos are not included; they can be downloaded one by one.
func (s *Server) export(w http.ResponseWriter, r *http.Request) error {
	jumps, err := s.jumps(r.Context())
	if err != nil {
		return err
	}
	reach, err := s.reach(r.Context())
	if err != nil {
		return err
	}
	iso := func(u int64) string { return time.Unix(u, 0).UTC().Format(time.RFC3339) }
	num := func(f float64) string { return fmt.Sprintf("%.2f", f) }
	jt := [][]string{{"id", "type", "time", "flight_seconds", "height_cm", "lowest_cm", "highest_cm", "bent_knees"}}
	for _, j := range jumps {
		jt = append(jt, []string{fmt.Sprint(j.ID), j.Type, iso(j.JumpedAt), fmt.Sprintf("%.4f", j.Flight), num(j.Height), num(j.Low), num(j.High), fmt.Sprint(j.BentKnees)})
	}
	rt := [][]string{{"id", "type", "time", "standing_cm", "touch_cm", "height_cm", "lowest_cm", "highest_cm"}}
	for _, t := range reach {
		rt = append(rt, []string{fmt.Sprint(t.ID), t.Type, iso(t.TestedAt), num(t.Standing), num(t.Touch), num(t.Height), num(t.Low), num(t.High)})
	}
	js, err := json.MarshalIndent(map[string]any{"app": brand.Name, "exportedAt": iso(s.Now().Unix()), "jumps": jumps, "reachTests": reach}, "", "  ")
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	f, err := z.Create(brand.Slug + ".json")
	if err != nil {
		return err
	}
	if _, err := f.Write(js); err != nil {
		return err
	}
	for name, table := range map[string][][]string{"jumps.csv": jt, "reach-tests.csv": rt} {
		f, err := z.Create(name)
		if err != nil {
			return err
		}
		if err := csv.NewWriter(f).WriteAll(table); err != nil {
			return err
		}
	}
	if err := z.Close(); err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+brand.Slug+`-export.zip"`)
	_, err = w.Write(buf.Bytes())
	return err
}
