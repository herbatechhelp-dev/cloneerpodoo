package main

import (
	"database/sql"
	"errors"
	"fmt"
)

// Manufacturing + Quality workflow.

func init() {
	actions["mrp.production"] = map[string]actionFn{
		"confirm": moConfirm,
		"start":   moStart,
		"produce": moProduce,
		"cancel":  moCancel,
	}
	actions["quality.check"] = map[string]actionFn{
		"pass":    checkSet("pass"),
		"fail":    checkSet("fail"),
		"measure": checkMeasure,
	}
}

func bomFor(x execer, product any) (int64, bool) {
	var id int64
	err := x.QueryRow("SELECT id FROM mrp_bom WHERE product_tmpl_id=? ORDER BY id LIMIT 1", product).Scan(&id)
	return id, err == nil
}

// moConfirm explodes the BoM into component moves and work orders (scaled to the MO quantity).
func moConfirm(tx *sql.Tx, id int64, state string) error {
	if state != "draft" {
		return notAllowed(state)
	}
	var product, src int64
	var bom sql.NullInt64
	var qty float64
	tx.QueryRow("SELECT product_id,bom_id,product_qty,IFNULL(location_src_id,0) FROM mrp_production WHERE id=?", id).Scan(&product, &bom, &qty, &src)
	if qty <= 0 {
		return errors.New("the quantity to produce must be positive")
	}
	if !bom.Valid {
		b, ok := bomFor(tx, product)
		if !ok {
			return errors.New("no Bill of Materials found for this product")
		}
		bom = sql.NullInt64{Int64: b, Valid: true}
		tx.Exec("UPDATE mrp_production SET bom_id=? WHERE id=?", b, id)
	}
	var bomQty float64
	tx.QueryRow("SELECT product_qty FROM mrp_bom WHERE id=?", bom.Int64).Scan(&bomQty)
	if bomQty <= 0 {
		bomQty = 1
	}
	factor := qty / bomQty
	var existing int
	tx.QueryRow("SELECT COUNT(*) FROM stock_move WHERE raw_production_id=?", id).Scan(&existing)
	if existing == 0 { // keep components the user already entered by hand
		rows, err := tx.Query(`SELECT l.product_id,p.name,l.product_qty,IFNULL(l.product_uom_id,p.uom_id) FROM mrp_bom_line l
			JOIN product_template p ON p.id=l.product_id WHERE l.bom_id=?`, bom.Int64)
		if err != nil {
			return err
		}
		type comp struct {
			product int64
			name    string
			qty     float64
			uom     sql.NullInt64
		}
		var comps []comp
		for rows.Next() {
			var c comp
			rows.Scan(&c.product, &c.name, &c.qty, &c.uom)
			comps = append(comps, c)
		}
		rows.Close()
		for _, c := range comps {
			if _, err := insertRow(tx, findModel("stock.move"), map[string]any{
				"raw_production_id": id, "product_id": c.product, "name": c.name, "product_uom": c.uom.Int64,
				"product_uom_qty": c.qty * factor, "quantity": 0,
				"location_id": src, "location_dest_id": locProd, "state": "assigned",
			}); err != nil {
				return err
			}
		}
	}
	var wos int
	tx.QueryRow("SELECT COUNT(*) FROM mrp_workorder WHERE production_id=?", id).Scan(&wos)
	if wos == 0 {
		rows, err := tx.Query("SELECT name,workcenter_id,IFNULL(time_cycle,0) FROM mrp_routing_workcenter WHERE bom_id=? ORDER BY id", bom.Int64)
		if err != nil {
			return err
		}
		type op struct {
			name string
			wc   int64
			min  float64
		}
		var ops []op
		for rows.Next() {
			var o op
			rows.Scan(&o.name, &o.wc, &o.min)
			ops = append(ops, o)
		}
		rows.Close()
		for i, o := range ops {
			st := "pending"
			if i == 0 {
				st = "ready"
			}
			insertRow(tx, findModel("mrp.workorder"), map[string]any{
				"production_id": id, "name": o.name, "workcenter_id": o.wc, "qty_remaining": qty,
				"duration_expected": o.min * factor, "duration": 0, "state": st,
			})
		}
	}
	tx.Exec("UPDATE stock_move SET state='assigned' WHERE raw_production_id=? AND state='draft'", id)
	_, err := tx.Exec("UPDATE mrp_production SET state='confirmed' WHERE id=?", id)
	return err
}

func moStart(tx *sql.Tx, id int64, state string) error {
	if state != "confirmed" {
		return notAllowed(state)
	}
	tx.Exec("UPDATE mrp_workorder SET state='progress' WHERE production_id=? AND state='ready'", id)
	_, err := tx.Exec("UPDATE mrp_production SET state='progress' WHERE id=?", id)
	return err
}

// moProduce consumes components and puts the finished lot in the finished-products location.
// Rules: tracked components need a QC-released lot and enough stock (unless the product
// allows negative stock); the finished lot starts in KARANTINA and gets the control points
// of the MO's operation type.
func moProduce(tx *sql.Tx, id int64, state string) error {
	if state != "confirmed" && state != "progress" && state != "to_close" {
		return notAllowed(state)
	}
	var name, lot, pname, track string
	var product, typeID, src, dst int64
	var qty float64
	tx.QueryRow(`SELECT m.name,IFNULL(m.lot_producing,''),m.product_id,m.product_qty,p.name,IFNULL(p.tracking,'none'),
		m.picking_type_id,IFNULL(m.location_src_id,0),IFNULL(m.location_dest_id,0)
		FROM mrp_production m JOIN product_template p ON p.id=m.product_id WHERE m.id=?`, id).
		Scan(&name, &lot, &product, &qty, &pname, &track, &typeID, &src, &dst)
	if track != "none" && lot == "" {
		return fmt.Errorf("you need to supply a Lot/Serial number for the finished product: %s", pname)
	}

	rows, err := tx.Query(`SELECT s.id,s.product_id,p.name,IFNULL(p.tracking,'none'),IFNULL(s.lot_name,''),s.product_uom_qty,IFNULL(s.quantity,0)
		FROM stock_move s JOIN product_template p ON p.id=s.product_id WHERE s.raw_production_id=? AND s.state!='cancel'`, id)
	if err != nil {
		return err
	}
	type mv struct {
		id, product       int64
		pname, track, lot string
		demand, qty       float64
	}
	var moves []mv
	for rows.Next() {
		var m mv
		rows.Scan(&m.id, &m.product, &m.pname, &m.track, &m.lot, &m.demand, &m.qty)
		if m.qty == 0 {
			m.qty = m.demand
		}
		moves = append(moves, m)
	}
	rows.Close()
	if len(moves) == 0 {
		return errors.New("no components: confirm the order with a Bill of Materials first")
	}
	for _, m := range moves {
		if m.track != "none" {
			if m.lot == "" {
				return fmt.Errorf("you need to supply a Lot/Serial number for component: %s", m.pname)
			}
			if err := lotGate(tx, m.product, m.lot, m.pname, locProd); err != nil {
				return err
			}
		}
		if err := checkStock(tx, m.product, src, m.lot, m.pname, m.qty); err != nil {
			return err
		}
	}
	for _, m := range moves {
		addQuant(tx, m.product, src, m.lot, -m.qty)
		tx.Exec("UPDATE stock_move SET quantity=?,state='done' WHERE id=?", m.qty, m.id)
	}
	finMove, _ := insertRow(tx, findModel("stock.move"), map[string]any{
		"product_id": product, "name": name, "lot_name": lot, "product_uom_qty": qty, "quantity": qty,
		"product_uom": productUom(tx, product), "location_id": locProd, "location_dest_id": dst, "state": "done",
	})
	addQuant(tx, product, dst, lot, qty)
	vm := make([]valuedMove, len(moves))
	for i, m := range moves {
		vm[i] = valuedMove{m.product, m.qty}
	}
	compEntry, finEntry, err := valueProduction(tx, name, vm, product, qty)
	if err != nil {
		return err
	}
	if compEntry > 0 {
		tx.Exec("UPDATE stock_move SET account_move_id=? WHERE raw_production_id=? AND state='done'", compEntry, id)
	}
	if finEntry > 0 {
		tx.Exec("UPDATE stock_move SET account_move_id=?,price_unit=? WHERE id=?", finEntry, unitCost(tx, product), finMove)
	}
	if lot != "" {
		var n int
		tx.QueryRow("SELECT COUNT(*) FROM stock_lot WHERE name=? AND product_id=?", lot, product).Scan(&n)
		if n == 0 {
			tx.Exec("INSERT INTO stock_lot(name,product_id,x_status_qc,create_date) VALUES(?,?,'karantina',?)", lot, product, now())
		}
	}
	if err := createChecks(tx, typeID, product, lot, 0, id, 0); err != nil {
		return err
	}
	// work orders not finished on the shop floor are closed with their expected duration
	tx.Exec("UPDATE mrp_workorder SET state='done',qty_remaining=0,duration=CASE WHEN IFNULL(duration,0)>0 THEN duration ELSE duration_expected END,date_start=NULL,date_finished=? WHERE production_id=? AND state NOT IN ('done','cancel')", now(), id)
	_, err = tx.Exec("UPDATE mrp_production SET state='done' WHERE id=?", id)
	return err
}

func moCancel(tx *sql.Tx, id int64, state string) error {
	if state == "done" || state == "cancel" {
		return notAllowed(state)
	}
	tx.Exec("UPDATE stock_move SET state='cancel' WHERE raw_production_id=?", id)
	tx.Exec("UPDATE mrp_workorder SET state='cancel' WHERE production_id=?", id)
	_, err := tx.Exec("UPDATE mrp_production SET state='cancel' WHERE id=?", id)
	return err
}

// createChecks instantiates a quality check for every control point of the
// operation type that matches the product (an empty product on the point = all).
func createChecks(tx *sql.Tx, typeID, product int64, lot string, picking, production, partner int64) error {
	rows, err := tx.Query(`SELECT id,IFNULL(title,''),test_type,IFNULL(measure_on,'operation'),IFNULL(team_id,1),IFNULL(note,'')
		FROM quality_point WHERE picking_type_id=? AND (product_id IS NULL OR product_id=?)`, typeID, product)
	if err != nil {
		return err
	}
	type pt struct {
		id                   int64
		title, typ, on, note string
		team                 int64
	}
	var pts []pt
	for rows.Next() {
		var p pt
		rows.Scan(&p.id, &p.title, &p.typ, &p.on, &p.team, &p.note)
		pts = append(pts, p)
	}
	rows.Close()
	for _, p := range pts {
		row := map[string]any{
			"name": nextName(tx, "quality_check", "QC", 5, ""), "point_id": p.id, "title": p.title, "product_id": product,
			"lot_name": lot, "test_type": p.typ, "measure_on": p.on, "team_id": p.team, "note": p.note, "quality_state": "none",
		}
		if picking > 0 {
			row["picking_id"] = picking
		}
		if production > 0 {
			row["production_id"] = production
		}
		if partner > 0 {
			row["partner_id"] = partner
		}
		if _, err := insertRow(tx, findModel("quality.check"), row); err != nil {
			return err
		}
	}
	return nil
}

// syncLot derives the lot Status QC from its checks:
// any failed -> reject, any open -> karantina, all passed -> release.
func syncLot(tx *sql.Tx, product int64, lot string) {
	if lot == "" {
		return
	}
	var total int
	var failed, open sql.NullInt64
	tx.QueryRow(`SELECT COUNT(*), SUM(quality_state='fail'), SUM(quality_state='none')
		FROM quality_check WHERE product_id=? AND lot_name=?`, product, lot).Scan(&total, &failed, &open)
	if total == 0 {
		return
	}
	st := "release"
	switch {
	case failed.Int64 > 0:
		st = "reject"
	case open.Int64 > 0:
		st = "karantina"
	}
	tx.Exec("UPDATE stock_lot SET x_status_qc=? WHERE name=? AND product_id=?", st, lot, product)
}

func finishCheck(tx *sql.Tx, id int64, result string) error {
	tx.Exec("UPDATE quality_check SET quality_state=?,control_date=?,user_id=? WHERE id=?", result, now(), adminUser, id)
	var product, team int64
	var picking sql.NullInt64
	var lot, title string
	tx.QueryRow("SELECT product_id,IFNULL(lot_name,''),IFNULL(title,''),IFNULL(team_id,1),picking_id FROM quality_check WHERE id=?", id).
		Scan(&product, &lot, &title, &team, &picking)
	if result == "fail" {
		row := map[string]any{
			"name": nextName(tx, "quality_alert", "QA", 5, ""), "title": "Failed: " + title, "product_tmpl_id": product,
			"lot_name": lot, "check_id": id, "team_id": team, "user_id": adminUser, "stage": "new", "date_assign": now(), "priority": "0",
		}
		if picking.Valid {
			row["picking_id"] = picking.Int64
		}
		if _, err := insertRow(tx, findModel("quality.alert"), row); err != nil {
			return err
		}
	}
	syncLot(tx, product, lot)
	return nil
}

func checkSet(result string) actionFn {
	return func(tx *sql.Tx, id int64, state string) error {
		if state != "none" {
			return notAllowed(state)
		}
		return finishCheck(tx, id, result)
	}
}

// checkMeasure passes the check when the measure is inside the point's tolerance.
func checkMeasure(tx *sql.Tx, id int64, state string) error {
	if state != "none" {
		return notAllowed(state)
	}
	var typ string
	var measure, lo, hi sql.NullFloat64
	tx.QueryRow(`SELECT c.test_type,c.measure,p.tolerance_min,p.tolerance_max FROM quality_check c
		JOIN quality_point p ON p.id=c.point_id WHERE c.id=?`, id).Scan(&typ, &measure, &lo, &hi)
	if typ != "measure" {
		return errors.New("this check is not a Measure check")
	}
	if !measure.Valid {
		return errors.New("enter the Measure value first")
	}
	result := "pass"
	if (lo.Valid && measure.Float64 < lo.Float64) || (hi.Valid && measure.Float64 > hi.Float64) {
		result = "fail"
	}
	return finishCheck(tx, id, result)
}
