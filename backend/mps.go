package main

// Inventory / Manufacturing > Planning > Master Production Schedule (Odoo 19 mrp_mps): one line per
// product and warehouse, a grid of periods (month / week / day) and, per period:
//
//   starting inventory   first period: on hand (internal locations, reject excluded); then the
//                        previous period's forecasted inventory
//   forecasted demand    typed by the planner (mrp.product.forecast)
//   actual demand        components of confirmed MOs (by MO start) and deliveries not done (by
//                        scheduled date); anything late counts in the first period
//   indirect demand      what the planned, not yet launched replenishment of parent MPS products
//                        needs of this component, through their BoM
//   suggested repl.      target − (starting − demand), 0 when not needed, at least the minimum and
//                        at most the maximum to replenish; a quantity typed by the planner wins
//   actual repl.         open RFQs / POs (by planned date) and open MOs (by start)
//   forecasted inventory starting − demand + suggested replenishment
//
// demand = max(forecasted, actual) + indirect: the forecast is consumed by actual orders.
// "Replenish" launches, for the periods within the lead time, suggested − actual replenishment
// as an RFQ (bought products) or a confirmed MO (products with a BoM). Lines with the
// "Automated" trigger are replenished by Inventory's Run Scheduler.

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// querier: *sql.DB or *sql.Tx.
type querier interface {
	execer
	Query(string, ...any) (*sql.Rows, error)
}

var mpsModels = []Model{
	{Name: "mrp.production.schedule", Label: "Master Production Schedule", NameField: "product_id", Fields: []Field{
		m2o("product_id", "Product", "product.template").Req().L(),
		m2o("warehouse_id", "Warehouse", "stock.warehouse").Req().L(),
		sel("route", "Route", "buy", "Buy", "manufacture", "Manufacture").L(),
		m2o("supplier_id", "Vendor", "res.partner").L(),
		fl("forecast_target_qty", "Safety Stock Target").L(),
		fl("min_to_replenish_qty", "Minimum to Replenish").L(),
		fl("max_to_replenish_qty", "Maximum to Replenish").L().Def("1000"),
		sel("replenish_trigger", "Replenish Trigger", "manual", "Manual", "automated", "Automated", "never", "Never").Req().L().Def("manual"),
		it("sequence", "Sequence").Def("10"),
		o2m("forecast_ids", "Forecasts", "mrp.product.forecast", "production_schedule_id").P("Forecasts").Cols("date", "forecast_qty", "replenish_qty", "replenish_qty_updated")}},
	{Name: "mrp.product.forecast", Label: "Product Forecasts", NameField: "date", Fields: []Field{
		m2o("production_schedule_id", "Production Schedule", "mrp.production.schedule").Req().L(),
		da("date", "Date").Req().L(),
		fl("forecast_qty", "Demand Forecast").L(),
		fl("replenish_qty", "To Replenish").L(),
		bo("replenish_qty_updated", "Replenish Quantity Updated").L()}},
}

func init() {
	Models = append(Models, mpsModels...)
	accessSeed = append(accessSeed,
		"mrp.production.schedule 83:rwcu 67:rwcu 82:r--- 66:r---",
		"mrp.product.forecast 83:rwcu 67:rwcu 82:r--- 66:r---")
	viewModel["mps"] = "mrp.production.schedule"
	constraints["mrp.production.schedule"] = mpsConstraint
}

func mpsConstraint(_ *Env, id int64, rec, in map[string]any) error {
	if num(rec["max_to_replenish_qty"]) < num(rec["min_to_replenish_qty"]) {
		return errors.New("the maximum to replenish must be greater than or equal to the minimum to replenish")
	}
	if num(rec["forecast_target_qty"]) < 0 {
		return errors.New("the safety stock target cannot be negative")
	}
	if !truthy(rec["route"]) && truthy(rec["product_id"]) {
		in["route"] = "buy"
		if _, ok := bomFor(db, rec["product_id"]); ok {
			in["route"] = "manufacture"
		}
	}
	var dup int
	db.QueryRow("SELECT COUNT(*) FROM mrp_production_schedule WHERE product_id=? AND warehouse_id=? AND id<>?", rec["product_id"], rec["warehouse_id"], id).Scan(&dup)
	if dup > 0 {
		return errors.New("this product is already in the Master Production Schedule for this warehouse")
	}
	return nil
}

// ---- periods ----

type mpsPeriod struct {
	Key   string `json:"key"` // yyyy-mm-dd of the first day
	Label string `json:"label"`
	Sub   string `json:"sub,omitempty"`
	start time.Time
	end   time.Time
}

func mpsPeriods(kind string, n int) []mpsPeriod {
	t := time.Now()
	d := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.Local)
	switch kind {
	case "week":
		d = d.AddDate(0, 0, -((int(d.Weekday()) + 6) % 7)) // Monday
	case "day":
	default:
		d = time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, time.Local)
	}
	out := make([]mpsPeriod, 0, n)
	for i := 0; i < n; i++ {
		var e time.Time
		p := mpsPeriod{Key: d.Format(dayLayout), start: d}
		switch kind {
		case "week":
			e = d.AddDate(0, 0, 7)
			_, w := d.ISOWeek()
			p.Label = fmt.Sprintf("Week %d", w)
			p.Sub = d.Format("02/01") + " - " + e.AddDate(0, 0, -1).Format("02/01")
		case "day":
			e = d.AddDate(0, 0, 1)
			p.Label, p.Sub = d.Format("02 Jan"), d.Format("Mon")
		default:
			e = d.AddDate(0, 1, 0)
			p.Label = d.Format("Jan 2006")
		}
		p.end = e
		out = append(out, p)
		d = e
	}
	return out
}

// index of the period holding ts (late = first period), −1 after the horizon.
func mpsIndex(ps []mpsPeriod, ts string) int {
	if len(ts) < 10 {
		return 0
	}
	d, err := time.ParseInLocation(dayLayout, ts[:10], time.Local)
	if err != nil {
		return 0
	}
	for i, p := range ps {
		if d.Before(p.end) {
			return i
		}
	}
	return -1
}

// ---- grid ----

type mpsCell struct {
	Key        string  `json:"key"`
	Starting   float64 `json:"starting"`
	Forecast   float64 `json:"forecast"`
	Actual     float64 `json:"actual_demand"`
	Indirect   float64 `json:"indirect"`
	Replenish  float64 `json:"replenish"`
	Manual     bool    `json:"replenish_manual"`
	Incoming   float64 `json:"incoming"`
	Safety     float64 `json:"safety"`
	State      string  `json:"state"` // to_launch | to_relaunch | to_correct | launched | ""
	InLeadTime bool    `json:"in_lead_time"`
}

type mpsRow struct {
	ID         int64      `json:"id"`
	ProductID  int64      `json:"product_id"`
	Product    string     `json:"product"`
	Code       string     `json:"default_code"`
	Uom        string     `json:"uom"`
	Warehouse  string     `json:"warehouse"`
	WhID       int64      `json:"warehouse_id"`
	Route      string     `json:"route"`
	SupplierID int64      `json:"supplier_id"`
	Supplier   string     `json:"supplier"`
	Price      float64    `json:"-"`
	Target     float64    `json:"forecast_target_qty"`
	Min        float64    `json:"min_to_replenish_qty"`
	Max        float64    `json:"max_to_replenish_qty"`
	Trigger    string     `json:"replenish_trigger"`
	LeadDays   int64      `json:"lead_days"`
	OnHand     float64    `json:"on_hand"`
	Parents    []string   `json:"parents"`
	ToLaunch   bool       `json:"to_replenish"`
	Cells      []*mpsCell `json:"cells"`
	parents    []mpsParent
}

type mpsParent struct {
	row   *mpsRow
	ratio float64
}

func (s *mpsRow) replenishQty(after float64) float64 {
	q := s.Target - after
	switch {
	case q <= 1e-9:
		return 0
	case q < s.Min:
		q = s.Min
	case s.Max > 0 && q > s.Max:
		q = s.Max
	}
	return math.Round(q*1000) / 1000
}

func mpsLoad(x querier, ps []mpsPeriod, where string, args ...any) []*mpsRow {
	rows, err := x.Query(`SELECT s.id, s.product_id, p.name, IFNULL(p.default_code,''), IFNULL(u.name,''), IFNULL(w.name,''), IFNULL(s.warehouse_id,0),
			IFNULL(s.route,'buy'), IFNULL(s.supplier_id,0), IFNULL(s.forecast_target_qty,0), IFNULL(s.min_to_replenish_qty,0), IFNULL(s.max_to_replenish_qty,0),
			IFNULL(s.replenish_trigger,'manual')
		FROM mrp_production_schedule s JOIN product_template p ON p.id=s.product_id LEFT JOIN uom_uom u ON u.id=p.uom_id
		LEFT JOIN stock_warehouse w ON w.id=s.warehouse_id WHERE `+where+` ORDER BY IFNULL(s.sequence,10), s.id`, args...)
	if err != nil {
		return nil
	}
	var out []*mpsRow
	for rows.Next() {
		s := &mpsRow{Parents: []string{}}
		rows.Scan(&s.ID, &s.ProductID, &s.Product, &s.Code, &s.Uom, &s.Warehouse, &s.WhID, &s.Route, &s.SupplierID, &s.Target, &s.Min, &s.Max, &s.Trigger)
		out = append(out, s)
	}
	rows.Close()
	all := out
	if where != "1=1" { // indirect demand needs every parent line
		all = mpsLoadPlain(x)
		for i, a := range all {
			for _, s := range out {
				if a.ID == s.ID {
					all[i] = s
				}
			}
		}
	}
	mpsCompute(x, ps, all)
	return out
}

func mpsLoadPlain(x querier) []*mpsRow {
	var ids []int64
	if rows, err := x.Query("SELECT id FROM mrp_production_schedule ORDER BY IFNULL(sequence,10), id"); err == nil {
		for rows.Next() {
			var id int64
			rows.Scan(&id)
			ids = append(ids, id)
		}
		rows.Close()
	}
	var out []*mpsRow
	for _, id := range ids {
		r := mpsLoadOne(x, id)
		if r != nil {
			out = append(out, r)
		}
	}
	return out
}

func mpsLoadOne(x querier, id int64) *mpsRow {
	s := &mpsRow{Parents: []string{}}
	if x.QueryRow(`SELECT s.id, s.product_id, p.name, IFNULL(p.default_code,''), IFNULL(u.name,''), IFNULL(w.name,''), IFNULL(s.warehouse_id,0),
			IFNULL(s.route,'buy'), IFNULL(s.supplier_id,0), IFNULL(s.forecast_target_qty,0), IFNULL(s.min_to_replenish_qty,0), IFNULL(s.max_to_replenish_qty,0),
			IFNULL(s.replenish_trigger,'manual')
		FROM mrp_production_schedule s JOIN product_template p ON p.id=s.product_id LEFT JOIN uom_uom u ON u.id=p.uom_id
		LEFT JOIN stock_warehouse w ON w.id=s.warehouse_id WHERE s.id=?`, id).Scan(&s.ID, &s.ProductID, &s.Product, &s.Code, &s.Uom, &s.Warehouse, &s.WhID,
		&s.Route, &s.SupplierID, &s.Target, &s.Min, &s.Max, &s.Trigger) != nil {
		return nil
	}
	return s
}

// mpsCompute fills the cells of every line, parents before their components.
func mpsCompute(x querier, ps []mpsPeriod, all []*mpsRow) {
	byProduct := map[int64][]*mpsRow{}
	for _, s := range all {
		byProduct[s.ProductID] = append(byProduct[s.ProductID], s)
	}
	for _, s := range all {
		bom, ok := bomFor(x, s.ProductID)
		if !ok {
			continue
		}
		var bq float64
		x.QueryRow("SELECT IFNULL(product_qty,1) FROM mrp_bom WHERE id=?", bom).Scan(&bq)
		if bq <= 0 {
			bq = 1
		}
		lines, err := x.Query("SELECT product_id, IFNULL(product_qty,0) FROM mrp_bom_line WHERE bom_id=?", bom)
		if err != nil {
			continue
		}
		type bl struct {
			p int64
			q float64
		}
		var bls []bl
		for lines.Next() {
			var l bl
			lines.Scan(&l.p, &l.q)
			bls = append(bls, l)
		}
		lines.Close()
		for _, l := range bls {
			for _, c := range byProduct[l.p] {
				c.parents = append(c.parents, mpsParent{s, l.q / bq})
				c.Parents = append(c.Parents, s.Product)
			}
		}
	}
	done := map[int64]bool{}
	for pass := 0; pass <= len(all) && len(done) < len(all); pass++ {
		for _, s := range all {
			if done[s.ID] {
				continue
			}
			ready := true
			for _, p := range s.parents {
				if !done[p.row.ID] && p.row.ID != s.ID {
					ready = false
				}
			}
			if ready || pass == len(all) { // a BoM cycle: compute anyway
				mpsComputeRow(x, ps, s)
				done[s.ID] = true
			}
		}
	}
}

func mpsComputeRow(x querier, ps []mpsPeriod, s *mpsRow) {
	n := len(ps)
	s.Cells = make([]*mpsCell, n)
	for i := range ps {
		s.Cells[i] = &mpsCell{Key: ps[i].Key}
	}
	add := func(field func(c *mpsCell) *float64, q string, args ...any) {
		rows, err := x.Query(q, args...)
		if err != nil {
			return
		}
		for rows.Next() {
			var ts string
			var v float64
			rows.Scan(&ts, &v)
			if i := mpsIndex(ps, ts); i >= 0 {
				*field(s.Cells[i]) += v
			}
		}
		rows.Close()
	}
	actual := func(c *mpsCell) *float64 { return &c.Actual }
	incoming := func(c *mpsCell) *float64 { return &c.Incoming }
	add(actual, `SELECT IFNULL(m.date_start,''), MAX(s.product_uom_qty-IFNULL(s.quantity,0),0) FROM stock_move s JOIN mrp_production m ON m.id=s.raw_production_id
		WHERE s.product_id=? AND s.state NOT IN ('done','cancel') AND m.state IN ('confirmed','progress','to_close')`, s.ProductID)
	add(actual, `SELECT IFNULL(p.scheduled_date,''), s.product_uom_qty FROM stock_move s JOIN stock_location d ON d.id=s.location_dest_id
		LEFT JOIN stock_picking p ON p.id=s.picking_id WHERE s.product_id=? AND s.state NOT IN ('done','cancel') AND d.usage='customer'`, s.ProductID)
	add(incoming, `SELECT IFNULL(o.date_planned,''), MAX(l.product_qty-IFNULL(l.qty_received,0),0) FROM purchase_order_line l JOIN purchase_order o ON o.id=l.order_id
		WHERE l.product_id=? AND o.state IN ('draft','sent','to approve','purchase')`, s.ProductID)
	add(incoming, `SELECT IFNULL(date_start,''), product_qty FROM mrp_production WHERE product_id=? AND state IN ('draft','confirmed','progress','to_close')`, s.ProductID)

	// planner's forecasts and manual replenishments, summed per period
	t0 := ps[0].start
	monthStart := time.Date(t0.Year(), t0.Month(), 1, 0, 0, 0, 0, time.Local).Format(dayLayout)
	manual := make([]bool, n)
	manualQty := make([]float64, n)
	if rows, err := x.Query("SELECT date, IFNULL(forecast_qty,0), IFNULL(replenish_qty,0), IFNULL(replenish_qty_updated,0) FROM mrp_product_forecast WHERE production_schedule_id=?", s.ID); err == nil {
		for rows.Next() {
			var d string
			var f, r float64
			var upd bool
			rows.Scan(&d, &f, &r, &upd)
			if d < monthStart { // forecasts of past months are history; this month's count in the first period
				continue
			}
			if i := mpsIndex(ps, d); i >= 0 {
				s.Cells[i].Forecast += f
				if upd {
					manual[i] = true
					manualQty[i] += r
				}
			}
		}
		rows.Close()
	}

	// lead time: vendor delay for purchases, BoM manufacturing lead time otherwise
	if s.Route == "buy" {
		var sid int64
		sid, s.Supplier, _, s.Price, s.LeadDays = supplierFor(x, s.ProductID, s.SupplierID)
		if s.SupplierID == 0 {
			s.SupplierID = sid
		}
	} else if bom, ok := bomFor(x, s.ProductID); ok {
		var d sql.NullInt64
		x.QueryRow("SELECT produce_delay FROM mrp_bom WHERE id=?", bom).Scan(&d)
		s.LeadDays = d.Int64
	}
	horizon := time.Now().AddDate(0, 0, int(s.LeadDays))

	s.OnHand = productForecast(x, s.ProductID).OnHand
	start := s.OnHand
	for i, c := range s.Cells {
		for _, p := range s.parents {
			pc := p.row.Cells
			if len(pc) == n {
				c.Indirect += p.ratio * math.Max(pc[i].Replenish-pc[i].Incoming, 0)
			}
		}
		c.Indirect = math.Round(c.Indirect*1000) / 1000
		c.Starting = start
		demand := math.Max(c.Forecast, c.Actual) + c.Indirect
		switch {
		case manual[i]:
			c.Replenish, c.Manual = manualQty[i], true
		case s.Trigger == "never":
			c.Replenish = 0
		default:
			c.Replenish = s.replenishQty(start - demand)
		}
		c.Safety = math.Round((start-demand+c.Replenish)*1000) / 1000
		c.InLeadTime = i == 0 || !ps[i].start.After(horizon)
		const eps = 1e-6
		switch {
		case c.Replenish <= eps && c.Incoming <= eps:
		case c.Incoming > c.Replenish+eps:
			c.State = "to_correct"
		case c.Incoming >= c.Replenish-eps:
			c.State = "launched"
		case c.Incoming > eps:
			c.State = "to_relaunch"
		default:
			c.State = "to_launch"
		}
		if c.InLeadTime && (c.State == "to_launch" || c.State == "to_relaunch") {
			s.ToLaunch = true
		}
		start = c.Safety
	}
}

// mpsReplenish launches the periods within the lead time that still need it.
func mpsReplenish(tx *sql.Tx, s *mpsRow, ps []mpsPeriod) ([]map[string]any, error) {
	var out []map[string]any
	loc := int64(0)
	tx.QueryRow("SELECT id FROM stock_location WHERE warehouse_id=? AND usage='internal' ORDER BY id LIMIT 1", s.WhID).Scan(&loc)
	for i, c := range s.Cells {
		if !c.InLeadTime || (c.State != "to_launch" && c.State != "to_relaunch") {
			continue
		}
		qty := math.Round((c.Replenish-c.Incoming)*1000) / 1000
		if qty <= 0 {
			continue
		}
		res, err := procure(tx, procureReq{ProductID: s.ProductID, Product: s.Product, Route: s.Route, SupplierID: s.SupplierID, LocationID: loc,
			Qty: qty, Price: s.Price, LeadDays: s.LeadDays, Origin: "MPS", Date: ps[i].start,
			MergeFrom: ps[i].start.Format(dayLayout), MergeTo: ps[i].end.Format(dayLayout)})
		if err != nil {
			return out, err
		}
		res["product"] = s.Product
		out = append(out, res)
	}
	return out, nil
}

// mpsReplenishAll replenishes the given lines (all lines when ids is empty), recomputing the grid
// after each one so components see the MOs just created.
func mpsReplenishAll(tx *sql.Tx, ps []mpsPeriod, ids []int64, onlyAuto bool) ([]map[string]any, error) {
	created := []map[string]any{}
	want := map[int64]bool{}
	for _, id := range ids {
		want[id] = true
	}
	order := mpsLoad(tx, ps, "1=1")
	for _, o := range order {
		if (len(ids) > 0 && !want[o.ID]) || (onlyAuto && o.Trigger != "automated") || o.Trigger == "never" {
			continue
		}
		var cur *mpsRow
		for _, r := range mpsLoad(tx, ps, "1=1") {
			if r.ID == o.ID {
				cur = r
			}
		}
		if cur == nil || !cur.ToLaunch {
			continue
		}
		res, err := mpsReplenish(tx, cur, ps)
		if err != nil {
			return created, err
		}
		created = append(created, res...)
	}
	return created, nil
}

func mpsAutoReplenish(tx *sql.Tx) ([]map[string]any, error) {
	return mpsReplenishAll(tx, mpsPeriods("month", 12), nil, true)
}

// ---- HTTP ----

func mpsRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/mps", auth(guard("mrp.production.schedule", "read", mpsGet)))
	mux.HandleFunc("POST /api/mps/{id}/cell", auth(guard("mrp.production.schedule", "write", mpsCellSet)))
	mux.HandleFunc("POST /api/mps/replenish", auth(guard("mrp.production.schedule", "write", mpsReplenishHTTP)))
}

func mpsParams(r *http.Request) (string, []mpsPeriod) {
	kind := r.URL.Query().Get("period")
	if kind != "week" && kind != "day" {
		kind = "month"
	}
	n, _ := strconv.Atoi(r.URL.Query().Get("n"))
	if n <= 0 || n > 36 {
		n = map[string]int{"month": 12, "week": 12, "day": 14}[kind]
	}
	return kind, mpsPeriods(kind, n)
}

func mpsGet(w http.ResponseWriter, r *http.Request) {
	kind, ps := mpsParams(r)
	rows := mpsLoad(db, ps, "1=1")
	if rows == nil {
		rows = []*mpsRow{}
	}
	e := envOf(r)
	jsonOut(w, 200, map[string]any{"period": kind, "periods": ps, "rows": rows, "today": time.Now().Format(dayLayout),
		"can_write": e.check(findModel("mrp.production.schedule"), 0, "write") == nil})
}

// mpsCellSet sets a period's forecast or replenishment: {key, period, field: forecast|replenish|reset, value}.
// The period's existing forecast records are folded into one dated on the period's first day.
func mpsCellSet(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if deny(w, envOf(r).check(findModel("mrp.production.schedule"), id, "write")) {
		return
	}
	var body struct {
		Key    string  `json:"key"`
		Period string  `json:"period"`
		Field  string  `json:"field"`
		Value  float64 `json:"value"`
	}
	json.NewDecoder(r.Body).Decode(&body)
	if body.Value < 0 {
		jsonOut(w, 400, map[string]string{"error": "quantities cannot be negative"})
		return
	}
	var p *mpsPeriod
	for _, x := range mpsPeriods(body.Period, 36) {
		if x.Key == body.Key {
			x := x
			p = &x
		}
	}
	if p == nil {
		jsonOut(w, 400, map[string]string{"error": "unknown period " + body.Key})
		return
	}
	tx, err := db.Begin()
	if err != nil {
		jsonOut(w, 500, map[string]string{"error": err.Error()})
		return
	}
	defer tx.Rollback()
	from, to := p.start.Format(dayLayout), p.end.Format(dayLayout)
	if first := mpsPeriods(body.Period, 1)[0]; first.Key == body.Key { // the first period also holds this month's earlier forecasts
		from = time.Date(first.start.Year(), first.start.Month(), 1, 0, 0, 0, 0, time.Local).Format(dayLayout)
	}
	var f, rq float64
	var upd int
	tx.QueryRow(`SELECT IFNULL(SUM(forecast_qty),0), IFNULL(SUM(CASE WHEN replenish_qty_updated=1 THEN replenish_qty ELSE 0 END),0), IFNULL(MAX(replenish_qty_updated),0)
		FROM mrp_product_forecast WHERE production_schedule_id=? AND date>=? AND date<?`, id, from, to).Scan(&f, &rq, &upd)
	switch body.Field {
	case "forecast":
		f = body.Value
	case "replenish":
		rq, upd = body.Value, 1
	case "reset":
		rq, upd = 0, 0
	default:
		jsonOut(w, 400, map[string]string{"error": "unknown field " + body.Field})
		return
	}
	tx.Exec("DELETE FROM mrp_product_forecast WHERE production_schedule_id=? AND date>=? AND date<?", id, from, to)
	if f != 0 || upd == 1 {
		tx.Exec("INSERT INTO mrp_product_forecast(production_schedule_id,date,forecast_qty,replenish_qty,replenish_qty_updated) VALUES(?,?,?,?,?)", id, from, f, rq, upd)
	}
	if err := tx.Commit(); err != nil {
		jsonOut(w, 500, map[string]string{"error": err.Error()})
		return
	}
	jsonOut(w, 200, map[string]any{"ok": true})
}

func mpsReplenishHTTP(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs    []int64 `json:"ids"`
		Period string  `json:"period"`
		N      int     `json:"n"`
	}
	json.NewDecoder(r.Body).Decode(&body)
	md := findModel("mrp.production.schedule")
	for _, id := range body.IDs {
		if deny(w, envOf(r).check(md, id, "write")) {
			return
		}
	}
	n := body.N
	if n <= 0 || n > 36 {
		n = 12
	}
	kind := body.Period
	if kind != "week" && kind != "day" {
		kind = "month"
	}
	tx, err := db.Begin()
	if err != nil {
		jsonOut(w, 500, map[string]string{"error": err.Error()})
		return
	}
	defer tx.Rollback()
	txActor.Store(tx, envOf(r).Name)
	created, err := mpsReplenishAll(tx, mpsPeriods(kind, n), body.IDs, false)
	if err != nil {
		jsonOut(w, 400, map[string]string{"error": err.Error()})
		return
	}
	if err := tx.Commit(); err != nil {
		jsonOut(w, 500, map[string]string{"error": err.Error()})
		return
	}
	jsonOut(w, 200, map[string]any{"created": created})
}

// ---- demo data ----

func seedMPS(tx *sql.Tx) {
	q := func(s string, a ...any) {
		if _, err := tx.Exec(s, a...); err != nil {
			panic(fmt.Sprintf("seed mps: %v\n%s", err, s))
		}
	}
	// finished good > primary pack > bulk > raw / packaging materials (BoMs 3, 2, 1)
	q(`INSERT INTO mrp_production_schedule(id,product_id,warehouse_id,route,supplier_id,forecast_target_qty,min_to_replenish_qty,max_to_replenish_qty,replenish_trigger,sequence) VALUES
		(1,1,4,'manufacture',NULL,300,100,3000,'manual',1),
		(2,3,5,'manufacture',NULL,2000,1000,30000,'manual',2),
		(3,2,5,'manufacture',NULL,50,100,1000,'manual',3),
		(4,4,2,'buy',5,800,50,2000,'manual',4),
		(5,5,2,'buy',4,300,100,1000,'manual',5),
		(6,6,3,'buy',6,20000,10000,100000,'manual',6),
		(7,7,3,'buy',6,6000,1000,20000,'automated',7)`)
	// monthly demand forecast of the finished good (boxes)
	m := time.Now()
	first := time.Date(m.Year(), m.Month(), 1, 0, 0, 0, 0, time.Local)
	var vals []string
	for i, f := range []float64{1500, 2000, 2000, 2500, 2500, 3000} {
		vals = append(vals, fmt.Sprintf("(1,'%s',%g,0,0)", first.AddDate(0, i, 0).Format(dayLayout), f))
	}
	q("INSERT INTO mrp_product_forecast(production_schedule_id,date,forecast_qty,replenish_qty,replenish_qty_updated) VALUES " + strings.Join(vals, ","))
}
