package main

// Manufacturing > Overview (Odoo 19 stock.picking.type kanban for manufacturing operations):
// one card per manufacturing operation type with its orders to process, waiting for components,
// late, in progress and to close, plus the "by start date" bar graph. Counts follow the caller's
// access rights and record rules.

import (
	"database/sql"
	"fmt"
	"net/http"
	"time"
)

type mrpBucket struct {
	Label string  `json:"label"`
	Late  bool    `json:"late,omitempty"`
	IDs   []int64 `json:"ids"`
}

type mrpCard struct {
	ID         int64       `json:"id"`
	Name       string      `json:"name"`
	Warehouse  string      `json:"warehouse"`
	Todo       []int64     `json:"todo"`
	Waiting    []int64     `json:"waiting"`
	Late       []int64     `json:"late"`
	InProgress []int64     `json:"in_progress"`
	ToClose    []int64     `json:"to_close"`
	Draft      []int64     `json:"draft"`
	Graph      []mrpBucket `json:"graph"`
}

func init() {
	viewModel["mrp-overview"] = "mrp.production"
}

func mrpOverviewRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/mrp-overview", auth(guard("mrp.production", "read", mrpOverview)))
}

func mrpOverview(w http.ResponseWriter, r *http.Request) {
	e := envOf(r)
	cards := []*mrpCard{}
	trule, ta, ok := e.scoped("stock.picking.type")
	if !ok {
		jsonOut(w, 200, cards)
		return
	}
	rows, err := db.Query(`SELECT t.id, t.name, IFNULL(wh.name,'') FROM stock_picking_type t LEFT JOIN stock_warehouse wh ON wh.id=t.warehouse_id
		WHERE t.code='mrp_operation' AND t.id IN (SELECT id FROM stock_picking_type WHERE `+trule+`) ORDER BY t.id`, ta...)
	if err != nil {
		jsonOut(w, 500, map[string]string{"error": err.Error()})
		return
	}
	byType := map[int64]*mrpCard{}
	for rows.Next() {
		c := &mrpCard{Todo: []int64{}, Waiting: []int64{}, Late: []int64{}, InProgress: []int64{}, ToClose: []int64{}, Draft: []int64{}}
		rows.Scan(&c.ID, &c.Name, &c.Warehouse)
		cards = append(cards, c)
		byType[c.ID] = c
	}
	rows.Close()

	now := time.Now()
	nowS := now.Format("2006-01-02 15:04:05")
	day := func(n int) string { return now.AddDate(0, 0, n).Format("2006-01-02") }
	labels := []struct {
		label string
		late  bool
		in    func(d string) bool
	}{
		{"Before", true, func(d string) bool { return d < day(-1) }},
		{"Yesterday", true, func(d string) bool { return d == day(-1) }},
		{"Today", false, func(d string) bool { return d == day(0) }},
		{"Tomorrow", false, func(d string) bool { return d == day(1) }},
		{"After", false, func(d string) bool { return d > day(1) }},
	}
	for _, c := range cards {
		for _, l := range labels {
			c.Graph = append(c.Graph, mrpBucket{Label: l.label, Late: l.late, IDs: []int64{}})
		}
	}

	rule, ra, _ := e.scoped("mrp.production")
	mos, err := db.Query(`SELECT id, picking_type_id, state, IFNULL(date_start,''), location_src_id FROM mrp_production
		WHERE state NOT IN ('done','cancel') AND `+rule, ra...)
	if err != nil {
		jsonOut(w, 500, map[string]string{"error": err.Error()})
		return
	}
	type mo struct {
		id, typ int64
		state   string
		start   string
		src     sql.NullInt64
	}
	var list []mo
	for mos.Next() {
		var m mo
		var typ sql.NullInt64
		mos.Scan(&m.id, &typ, &m.state, &m.start, &m.src)
		m.typ = typ.Int64
		list = append(list, m)
	}
	mos.Close()
	for _, m := range list {
		c := byType[m.typ]
		if c == nil {
			continue
		}
		switch m.state {
		case "draft":
			c.Draft = append(c.Draft, m.id)
			continue
		case "progress":
			c.InProgress = append(c.InProgress, m.id)
		case "to_close":
			c.ToClose = append(c.ToClose, m.id)
		}
		c.Todo = append(c.Todo, m.id)
		if m.state == "confirmed" && m.start != "" && m.start < nowS {
			c.Late = append(c.Late, m.id) // Odoo: planned start passed and not started yet
		}
		if componentStatus(map[string]any{"id": m.id, "state": m.state, "location_src_id": m.src.Int64}) == "Not Available" {
			c.Waiting = append(c.Waiting, m.id)
		}
		if len(m.start) >= 10 {
			for i, l := range labels {
				if l.in(m.start[:10]) {
					c.Graph[i].IDs = append(c.Graph[i].IDs, m.id)
				}
			}
		}
	}
	// a past bucket is late only when it holds orders not started yet (in progress is on time)
	for _, c := range cards {
		late := map[int64]bool{}
		for _, id := range c.Late {
			late[id] = true
		}
		for i := range c.Graph {
			b := &c.Graph[i]
			has := false
			for _, id := range b.IDs {
				has = has || late[id]
			}
			b.Late = b.Late && has
		}
	}
	jsonOut(w, 200, cards)
}

// seedManufacturing: orders at several stages so the overview, the Gantt-free planning lists and
// the reports have something to show. They go through the real confirm/start actions.
func seedManufacturing() {
	tx, err := db.Begin()
	if err != nil {
		panic(err)
	}
	y := fmt.Sprint(time.Now().Year())
	at := func(days int, h int) string {
		return time.Now().AddDate(0, 0, days).Format("2006-01-02") + fmt.Sprintf(" %02d:00:00", h)
	}
	type order struct {
		id, product, bom, typ, src, dest int64
		name                             string
		qty                              float64
		start                            string
		stage                            string
	}
	orders := []order{
		{2, 2, 1, 31, 16, 17, "PROD1/RUAHAN/" + y + "/00002", 200, at(-2, 8), "confirmed"},
		{3, 3, 2, 33, 17, 18, "PROD1/PRIMER/" + y + "/00001", 1000, at(0, 13), "confirmed"},
		{4, 2, 1, 31, 16, 17, "PROD1/RUAHAN/" + y + "/00003", 100, at(-1, 8), "progress"},
		{5, 1, 3, 32, 18, 19, "PROD1/SEKUNDER/" + y + "/00001", 100, at(1, 9), "confirmed"},
		{6, 2, 1, 31, 16, 17, "PROD1/RUAHAN/" + y + "/00004", 100, at(5, 8), "draft"},
	}
	for _, o := range orders {
		if _, err := tx.Exec(`INSERT INTO mrp_production(id,priority,name,date_start,product_id,product_qty,product_uom_id,bom_id,picking_type_id,location_src_id,location_dest_id,user_id,state,create_date)
			SELECT ?,'0',?,?,?,?,uom_id,?,?,?,?,6,'draft',? FROM product_template WHERE id=?`,
			o.id, o.name, o.start, o.product, o.qty, o.bom, o.typ, o.src, o.dest, nowStr(), o.product); err != nil {
			panic(fmt.Sprintf("seed MO: %v", err))
		}
		if o.stage == "draft" {
			continue
		}
		if err := moConfirm(tx, o.id, "draft"); err != nil {
			panic(fmt.Sprintf("seed MO confirm %s: %v", o.name, err))
		}
		if o.stage == "progress" {
			moStart(tx, o.id, "confirmed")
		}
	}
	// MO 4 is being worked on: weighing done this morning, mixing running for 35 minutes
	var first int64
	tx.QueryRow("SELECT MIN(id) FROM mrp_workorder WHERE production_id=4").Scan(&first)
	tx.Exec("UPDATE mrp_workorder SET state='done', qty_remaining=0, duration=28, employee_id=10, date_finished=? WHERE id=?", time.Now().Add(-40*time.Minute).Format(tsLayout), first)
	tx.Exec("UPDATE mrp_workorder SET state='progress', employee_id=10, duration=0, date_start=? WHERE production_id=4 AND id>?", time.Now().Add(-35*time.Minute).Format(tsLayout), first)
	if err := tx.Commit(); err != nil {
		panic(err)
	}
}
