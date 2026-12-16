package main

// Shop Floor (Odoo 19 mrp_workorder "Shop Floor" app): work orders grouped by work center for the
// operators on the line, with Start / Pause / Done and real time tracking.
//   - start: the work order must be Ready (or paused In Progress); the MO goes In Progress
//   - pause: the running time is added to duration (minutes, like Odoo)
//   - done:  adds the running time, finishes the work order, makes the next operation of the MO
//     Ready; when the last one is done the MO becomes To Close
// date_start holds the start of the current working session (empty = not running).

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"
)

func init() {
	actions["mrp.workorder"] = map[string]actionFn{"start": woStart, "pause": woPause, "done": woDone}
	viewModel["shop-floor"] = "mrp.workorder"
}

const tsLayout = "2006-01-02 15:04:05"

// runningMinutes: minutes since the current session started (0 when not running).
func runningMinutes(start string) float64 {
	t, err := time.ParseInLocation(tsLayout, start, time.Local)
	if err != nil {
		return 0
	}
	return time.Since(t).Minutes()
}

func woStart(tx *sql.Tx, id int64, state string) error {
	var running sql.NullString
	var mo int64
	tx.QueryRow("SELECT date_start, production_id FROM mrp_workorder WHERE id=?", id).Scan(&running, &mo)
	switch {
	case state == "pending":
		return errors.New("the previous operation of this manufacturing order is not finished yet")
	case state != "ready" && state != "progress":
		return notAllowed(state)
	case running.String != "":
		return errors.New("this work order is already running")
	}
	if _, err := tx.Exec("UPDATE mrp_workorder SET state='progress', date_start=? WHERE id=?", now(), id); err != nil {
		return err
	}
	_, err := tx.Exec("UPDATE mrp_production SET state='progress' WHERE id=? AND state='confirmed'", mo)
	return err
}

// stopClock adds the current session to duration and clears date_start.
func stopClock(tx *sql.Tx, id int64) {
	var running sql.NullString
	tx.QueryRow("SELECT date_start FROM mrp_workorder WHERE id=?", id).Scan(&running)
	if running.String != "" {
		tx.Exec("UPDATE mrp_workorder SET duration=IFNULL(duration,0)+?, date_start=NULL WHERE id=?", runningMinutes(running.String), id)
	}
}

func woPause(tx *sql.Tx, id int64, state string) error {
	var running sql.NullString
	tx.QueryRow("SELECT date_start FROM mrp_workorder WHERE id=?", id).Scan(&running)
	if state != "progress" || running.String == "" {
		return errors.New("this work order is not running")
	}
	stopClock(tx, id)
	return nil
}

func woDone(tx *sql.Tx, id int64, state string) error {
	if state != "ready" && state != "progress" {
		if state == "pending" {
			return errors.New("the previous operation of this manufacturing order is not finished yet")
		}
		return notAllowed(state)
	}
	stopClock(tx, id)
	var mo int64
	tx.QueryRow("SELECT production_id FROM mrp_workorder WHERE id=?", id).Scan(&mo)
	if _, err := tx.Exec("UPDATE mrp_workorder SET state='done', qty_remaining=0, date_finished=? WHERE id=?", now(), id); err != nil {
		return err
	}
	var next sql.NullInt64
	tx.QueryRow("SELECT MIN(id) FROM mrp_workorder WHERE production_id=? AND state='pending'", mo).Scan(&next)
	if next.Valid {
		_, err := tx.Exec("UPDATE mrp_workorder SET state='ready' WHERE id=?", next.Int64)
		return err
	}
	var open int
	tx.QueryRow("SELECT COUNT(*) FROM mrp_workorder WHERE production_id=? AND state NOT IN ('done','cancel')", mo).Scan(&open)
	if open == 0 {
		_, err := tx.Exec("UPDATE mrp_production SET state='to_close' WHERE id=? AND state IN ('confirmed','progress')", mo)
		return err
	}
	return nil
}

// ---- /api/shop-floor ----

type sfOrder struct {
	ID           int64   `json:"id"`
	Name         string  `json:"name"`
	State        string  `json:"state"`
	WorkcenterID int64   `json:"workcenter_id"`
	Workcenter   string  `json:"workcenter"`
	ProductionID int64   `json:"production_id"`
	Production   string  `json:"production"`
	MoState      string  `json:"mo_state"`
	Product      string  `json:"product"`
	Qty          float64 `json:"qty"`
	Uom          string  `json:"uom"`
	PlannedAt    string  `json:"planned_at"`
	Step         int     `json:"step"`
	Steps        int     `json:"steps"`
	Expected     float64 `json:"duration_expected"`
	Duration     float64 `json:"duration"`
	RunningFrom  string  `json:"running_from,omitempty"`
	Employee     string  `json:"employee,omitempty"`
	EmployeeID   int64   `json:"employee_id,omitempty"`
	Components   string  `json:"components"`
	Lot          string  `json:"lot,omitempty"`
	Tracked      bool    `json:"tracked,omitempty"`
}

type sfCenter struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Count int    `json:"count"`
}

type sfEmployee struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Job        string `json:"job"`
	Department string `json:"department"`
	Mine       bool   `json:"mine,omitempty"`
}

func shopFloorRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/shop-floor", auth(guard("mrp.workorder", "read", shopFloor)))
	mux.HandleFunc("POST /api/shop-floor/{id}/{op}", auth(guard("mrp.workorder", "write", shopFloorOp)))
}

func shopFloor(w http.ResponseWriter, r *http.Request) {
	e := envOf(r)
	out := struct {
		Centers   []sfCenter   `json:"centers"`
		Orders    []sfOrder    `json:"orders"`
		Employees []sfEmployee `json:"employees"`
		ServerNow string       `json:"server_now"`
	}{[]sfCenter{}, []sfOrder{}, []sfEmployee{}, now()}
	wrule, wa, ok := e.scoped("mrp.workorder")
	if !ok {
		jsonOut(w, 200, out)
		return
	}
	rows, err := db.Query(`SELECT w.id, IFNULL(w.name,''), w.state, IFNULL(w.workcenter_id,0), IFNULL(c.name,''), w.production_id, m.name, m.state,
			p.name, m.product_qty, IFNULL(u.name,''), IFNULL(m.date_start,''), IFNULL(w.duration_expected,0), IFNULL(w.duration,0),
			IFNULL(w.date_start,''), IFNULL(w.employee_id,0), IFNULL(e.name,''), IFNULL(m.lot_producing,''),
			(SELECT COUNT(*) FROM mrp_workorder x WHERE x.production_id=w.production_id AND x.id<=w.id),
			(SELECT COUNT(*) FROM mrp_workorder x WHERE x.production_id=w.production_id AND x.state!='cancel'),
			IFNULL(m.location_src_id,0), IFNULL(p.tracking,'none')!='none'
		FROM mrp_workorder w JOIN mrp_production m ON m.id=w.production_id JOIN product_template p ON p.id=m.product_id
		LEFT JOIN mrp_workcenter c ON c.id=w.workcenter_id LEFT JOIN uom_uom u ON u.id=m.product_uom_id LEFT JOIN hr_employee e ON e.id=w.employee_id
		WHERE w.state IN ('pending','waiting','ready','progress') AND m.state NOT IN ('done','cancel','draft')
		  AND w.id IN (SELECT id FROM mrp_workorder WHERE `+wrule+`)
		ORDER BY m.date_start, w.id`, wa...)
	if err != nil {
		jsonOut(w, 500, map[string]string{"error": err.Error()})
		return
	}
	counts := map[int64]*sfCenter{}
	var order []int64
	var src []int64
	for rows.Next() {
		var o sfOrder
		var loc int64
		rows.Scan(&o.ID, &o.Name, &o.State, &o.WorkcenterID, &o.Workcenter, &o.ProductionID, &o.Production, &o.MoState,
			&o.Product, &o.Qty, &o.Uom, &o.PlannedAt, &o.Expected, &o.Duration, &o.RunningFrom, &o.EmployeeID, &o.Employee, &o.Lot,
			&o.Step, &o.Steps, &loc, &o.Tracked)
		out.Orders = append(out.Orders, o)
		src = append(src, loc)
		if counts[o.WorkcenterID] == nil {
			counts[o.WorkcenterID] = &sfCenter{ID: o.WorkcenterID, Name: o.Workcenter}
			order = append(order, o.WorkcenterID)
		}
		counts[o.WorkcenterID].Count++
	}
	rows.Close()
	for i := range out.Orders {
		o := &out.Orders[i]
		o.Components = componentStatus(map[string]any{"id": o.ProductionID, "state": o.MoState, "location_src_id": src[i]})
	}
	for _, id := range order {
		out.Centers = append(out.Centers, *counts[id])
	}
	if erule, ea, ok := e.scoped("hr.employee"); ok {
		er, err := db.Query(`SELECT e.id, e.name, IFNULL(e.job_title,''), IFNULL(d.name,''), IFNULL(e.user_id,0)=? FROM hr_employee e
			LEFT JOIN hr_department d ON d.id=e.department_id WHERE IFNULL(e.active,1)=1 AND e.id IN (SELECT id FROM hr_employee WHERE `+erule+`) ORDER BY e.name`,
			append([]any{e.UID}, ea...)...)
		if err == nil {
			for er.Next() {
				var x sfEmployee
				er.Scan(&x.ID, &x.Name, &x.Job, &x.Department, &x.Mine)
				out.Employees = append(out.Employees, x)
			}
			er.Close()
		}
	}
	jsonOut(w, 200, out)
}

// shopFloorOp runs start / pause / done for the operator given in the body ({"employee_id": n}).
func shopFloorOp(w http.ResponseWriter, r *http.Request) {
	md := findModel("mrp.workorder")
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	fn := actions[md.Name][r.PathValue("op")]
	if fn == nil {
		jsonOut(w, 404, map[string]string{"error": "unknown action"})
		return
	}
	if deny(w, envOf(r).check(md, id, "write")) {
		return
	}
	var body struct {
		EmployeeID int64 `json:"employee_id"`
	}
	json.NewDecoder(r.Body).Decode(&body)
	tx, err := db.Begin()
	if err != nil {
		jsonOut(w, 500, map[string]string{"error": err.Error()})
		return
	}
	defer tx.Rollback()
	var state string
	if err := tx.QueryRow("SELECT state FROM mrp_workorder WHERE id=?", id).Scan(&state); err != nil {
		jsonOut(w, 404, map[string]string{"error": "not found"})
		return
	}
	if err := fn(tx, id, state); err != nil {
		jsonOut(w, 400, map[string]string{"error": err.Error()})
		return
	}
	if body.EmployeeID > 0 && r.PathValue("op") == "start" {
		tx.Exec("UPDATE mrp_workorder SET employee_id=? WHERE id=?", body.EmployeeID, id)
	}
	if err := tx.Commit(); err != nil {
		jsonOut(w, 500, map[string]string{"error": err.Error()})
		return
	}
	jsonOut(w, 200, map[string]any{"ok": true})
}
