package main

// Manufacturing > Operations > Unbuild Orders (Odoo 19 mrp.unbuild): take finished products back
// apart into their components. From a done MO the components (and their lots) come back in the
// proportions actually consumed, and the quantity cannot exceed what the MO produced minus what
// was already unbuilt; without an MO the product's BoM is exploded. The finished product leaves
// the source location for Virtual Locations/Production and the components come back to the
// destination location. The stock valuation is the reverse of the production: the finished
// product goes out at its cost (Cr stock / Dr Interim) and the components come in for that value,
// shared by their cost (Dr stock / Cr Interim).

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
)

func init() {
	Models = append(Models, Model{
		Name: "mrp.unbuild", Label: "Unbuild Orders", NameField: "name",
		StateField: "state", Steps: []string{"draft", "done"}, LockStates: []string{"done"},
		Buttons: []Button{btn("unbuild", "Unbuild", true, "draft")},
		Fields: []Field{
			ch("name", "Reference").L().R(),
			m2o("product_id", "Product", "product.template").L(),
			m2o("bom_id", "Bill of Material", "mrp.bom"),
			fl("product_qty", "Quantity").Req().L().Def("1"),
			m2o("product_uom_id", "Unit", "uom.uom").L().R(),
			m2o("mo_id", "Manufacturing Order", "mrp.production").L(),
			ch("lot_name", "Lot/Serial Number").L(),
			m2o("location_id", "Source Location", "stock.location").L(),
			m2o("location_dest_id", "Destination Location", "stock.location").L(),
			dt("date_done", "Date").L().R(),
			sel("state", "Status", "draft", "Draft", "done", "Done").L().R(),
			o2m("move_ids", "Product Moves", "stock.move", "unbuild_id").R().P("Product Moves").
				Cols("product_id", "lot_name", "quantity:Quantity", "product_uom", "location_id", "location_dest_id"),
		},
	})
	accessSeed = append(accessSeed, "mrp.unbuild 82:rwc- 83:rwcu 67:r---")
	constraints["mrp.unbuild"] = unbuildConstraint
	actions["mrp.unbuild"] = map[string]actionFn{"unbuild": unbuildValidate}
	actions["mrp.production"]["unbuild"] = moUnbuild
}

// unbuiltQty: what done unbuild orders already took back from the MO (excluding one order).
func unbuiltQty(x execer, mo, except int64) float64 {
	var q float64
	x.QueryRow("SELECT IFNULL(SUM(product_qty),0) FROM mrp_unbuild WHERE mo_id=? AND state='done' AND id<>?", mo, except).Scan(&q)
	return q
}

func unbuildConstraint(_ *Env, id int64, rec, in map[string]any) error {
	if id > 0 && rec["state"] == "done" {
		return errors.New("a done unbuild order cannot be changed")
	}
	set := func(k string, v any) { in[k], rec[k] = v, v }
	if truthy(rec["mo_id"]) {
		var state, lot string
		var product, bom, src, dst int64
		var qty float64
		if db.QueryRow(`SELECT state, product_id, IFNULL(bom_id,0), product_qty, IFNULL(lot_producing,''), IFNULL(location_src_id,0), IFNULL(location_dest_id,0)
			FROM mrp_production WHERE id=?`, rec["mo_id"]).Scan(&state, &product, &bom, &qty, &lot, &src, &dst) != nil {
			return errors.New("manufacturing order not found")
		}
		if state != "done" {
			return errors.New("you can only unbuild a manufacturing order that is done")
		}
		if truthy(rec["product_id"]) && asInt(rec["product_id"]) != product {
			return errors.New("the product must be the one produced by the manufacturing order")
		}
		set("product_id", product)
		set("bom_id", bom)
		if s, _ := rec["lot_name"].(string); s == "" {
			set("lot_name", lot)
		}
		if !truthy(rec["location_id"]) {
			set("location_id", dst)
		}
		if !truthy(rec["location_dest_id"]) {
			set("location_dest_id", src)
		}
		left := qty - unbuiltQty(db, asInt(rec["mo_id"]), id)
		if _, given := in["product_qty"]; id == 0 && !given {
			set("product_qty", left)
		}
		if num(rec["product_qty"]) > left+1e-9 {
			return fmt.Errorf("you cannot unbuild more than the quantity produced by the manufacturing order: %g left", left)
		}
	}
	if !truthy(rec["product_id"]) {
		return errors.New("select a product or a done manufacturing order to unbuild")
	}
	if !truthy(rec["bom_id"]) {
		bom, ok := bomFor(db, rec["product_id"])
		if !ok {
			return fmt.Errorf("no Bill of Materials found for %s", productName(db, asInt(rec["product_id"])))
		}
		set("bom_id", bom)
	}
	if !truthy(rec["location_id"]) || !truthy(rec["location_dest_id"]) {
		// the BoM's operation type, reversed: finished goods location -> components location
		var src, dst sql.NullInt64
		db.QueryRow(`SELECT t.default_location_src_id, t.default_location_dest_id FROM mrp_bom b JOIN stock_picking_type t ON t.id=b.picking_type_id WHERE b.id=?`, rec["bom_id"]).Scan(&src, &dst)
		if !truthy(rec["location_id"]) && dst.Valid {
			set("location_id", dst.Int64)
		}
		if !truthy(rec["location_dest_id"]) && src.Valid {
			set("location_dest_id", src.Int64)
		}
	}
	if num(rec["product_qty"]) <= 0 {
		return errors.New("the quantity to unbuild has to be strictly positive")
	}
	set("product_uom_id", productUom(db, rec["product_id"]))
	if id == 0 {
		set("name", nextName(db, "mrp_unbuild", "UB/", 5, ""))
		set("state", "draft")
	}
	return nil
}

// moUnbuild: the "Unbuild" button of a done MO opens a draft unbuild order for what is left.
func moUnbuild(tx *sql.Tx, id int64, state string) error {
	if state != "done" {
		return notAllowed(state)
	}
	var product, bom, src, dst int64
	var qty float64
	var lot string
	tx.QueryRow("SELECT product_id, IFNULL(bom_id,0), product_qty, IFNULL(lot_producing,''), IFNULL(location_src_id,0), IFNULL(location_dest_id,0) FROM mrp_production WHERE id=?", id).
		Scan(&product, &bom, &qty, &lot, &src, &dst)
	left := qty - unbuiltQty(tx, id, 0)
	if left <= 0 {
		return errors.New("everything produced by this manufacturing order has already been unbuilt")
	}
	uid, err := insertRow(tx, findModel("mrp.unbuild"), map[string]any{
		"name": nextName(tx, "mrp_unbuild", "UB/", 5, ""), "product_id": product, "bom_id": bom, "product_qty": left, "product_uom_id": productUom(tx, product),
		"mo_id": id, "lot_name": lot, "location_id": dst, "location_dest_id": src, "state": "draft",
	})
	if err != nil {
		return err
	}
	return openRecord{"mrp.unbuild", uid}
}

type unbuildComp struct {
	product     int64
	name, track string
	lot         string
	qty         float64
}

func unbuildValidate(tx *sql.Tx, id int64, state string) error {
	if state != "draft" {
		return notAllowed(state)
	}
	var name, lot string
	var product, bom, src, dst int64
	var mo sql.NullInt64
	var qty float64
	tx.QueryRow(`SELECT name, product_id, IFNULL(bom_id,0), product_qty, mo_id, IFNULL(lot_name,''), IFNULL(location_id,0), IFNULL(location_dest_id,0) FROM mrp_unbuild WHERE id=?`, id).
		Scan(&name, &product, &bom, &qty, &mo, &lot, &src, &dst)
	pname := productName(tx, product)
	var track string
	tx.QueryRow("SELECT IFNULL(tracking,'none') FROM product_template WHERE id=?", product).Scan(&track)
	if track != "none" && lot == "" {
		return fmt.Errorf("you should provide a lot number for the final product: %s", pname)
	}
	if src == 0 || dst == 0 {
		return errors.New("set the source and destination locations")
	}
	if mo.Valid {
		var moQty float64
		tx.QueryRow("SELECT product_qty FROM mrp_production WHERE id=?", mo.Int64).Scan(&moQty)
		if left := moQty - unbuiltQty(tx, mo.Int64, id); qty > left+1e-9 {
			return fmt.Errorf("you cannot unbuild more than the quantity produced by the manufacturing order: %g left", left)
		}
	}
	if err := checkStock(tx, product, src, lot, pname, qty); err != nil {
		return err
	}

	// components to give back
	var comps []unbuildComp
	var q string
	var args []any
	if mo.Valid {
		var moQty float64
		tx.QueryRow("SELECT product_qty FROM mrp_production WHERE id=?", mo.Int64).Scan(&moQty)
		q = `SELECT s.product_id, p.name, IFNULL(p.tracking,'none'), IFNULL(s.lot_name,''), SUM(IFNULL(s.quantity,0))*?/? FROM stock_move s JOIN product_template p ON p.id=s.product_id
			WHERE s.raw_production_id=? AND s.state='done' GROUP BY s.product_id, IFNULL(s.lot_name,'') ORDER BY MIN(s.id)`
		args = []any{qty, math.Max(moQty, 1e-9), mo.Int64}
	} else {
		var bq float64
		tx.QueryRow("SELECT IFNULL(product_qty,1) FROM mrp_bom WHERE id=?", bom).Scan(&bq)
		q = `SELECT l.product_id, p.name, IFNULL(p.tracking,'none'), '', l.product_qty*?/? FROM mrp_bom_line l JOIN product_template p ON p.id=l.product_id WHERE l.bom_id=? ORDER BY l.id`
		args = []any{qty, math.Max(bq, 1e-9), bom}
	}
	rows, err := tx.Query(q, args...)
	if err != nil {
		return err
	}
	for rows.Next() {
		var c unbuildComp
		rows.Scan(&c.product, &c.name, &c.track, &c.lot, &c.qty)
		c.qty = math.Round(c.qty*1e6) / 1e6
		if c.qty > 0 {
			comps = append(comps, c)
		}
	}
	rows.Close()
	if len(comps) == 0 {
		return errors.New("no components to unbuild")
	}
	for _, c := range comps {
		if c.track != "none" && c.lot == "" {
			return fmt.Errorf("%s is tracked by lots: unbuild from its manufacturing order so the lots consumed can be restored", c.name)
		}
	}

	// moves: finished product out, components back
	addQuant(tx, product, src, lot, -qty)
	consume, err := insertRow(tx, findModel("stock.move"), map[string]any{
		"product_id": product, "name": name, "lot_name": lot, "product_uom_qty": qty, "quantity": qty, "product_uom": productUom(tx, product),
		"location_id": src, "location_dest_id": locProd, "state": "done", "unbuild_id": id,
	})
	if err != nil {
		return err
	}
	var produce []int64
	for _, c := range comps {
		addQuant(tx, c.product, dst, c.lot, c.qty)
		mid, err := insertRow(tx, findModel("stock.move"), map[string]any{
			"product_id": c.product, "name": name, "lot_name": c.lot, "product_uom_qty": c.qty, "quantity": c.qty, "product_uom": productUom(tx, c.product),
			"location_id": locProd, "location_dest_id": dst, "state": "done", "unbuild_id": id,
		})
		if err != nil {
			return err
		}
		produce = append(produce, mid)
	}
	outEntry, inEntry, err := valueUnbuild(tx, name, product, qty, comps)
	if err != nil {
		return err
	}
	if outEntry > 0 {
		tx.Exec("UPDATE stock_move SET account_move_id=? WHERE id=?", outEntry, consume)
	}
	if inEntry > 0 {
		for _, m := range produce {
			tx.Exec("UPDATE stock_move SET account_move_id=? WHERE id=?", inEntry, m)
		}
	}
	_, err = tx.Exec("UPDATE mrp_unbuild SET state='done', date_done=? WHERE id=?", now(), id)
	return err
}

// valueUnbuild books the reverse of valueProduction.
func valueUnbuild(tx *sql.Tx, ref string, product int64, qty float64, comps []unbuildComp) (int64, int64, error) {
	interim := accID(tx, accInterim)
	fc := productCosting(tx, product)
	var val float64
	out := valuation{}
	if fc.valued {
		val = stockOut(tx, product, qty, ref)
		if fc.realTime {
			label := ref + " - " + productName(tx, product)
			out.add(fc.account, label, 0, val)
			out.add(interim, label, val, 0)
		}
	}
	outID, err := out.bookID(tx, ref, 0)
	if err != nil {
		return 0, 0, err
	}
	// share the finished value by the components' cost (by quantity when they have none)
	weights := make([]float64, len(comps))
	var total float64
	for i, c := range comps {
		if productCosting(tx, c.product).valued {
			weights[i] = unitCost(tx, c.product) * c.qty
			total += weights[i]
		}
	}
	if total == 0 {
		for i, c := range comps {
			if productCosting(tx, c.product).valued {
				weights[i] = c.qty
				total += c.qty
			}
		}
	}
	in := valuation{}
	left := val
	last := -1
	for i := range comps {
		if weights[i] > 0 {
			last = i
		}
	}
	for i, c := range comps {
		cc := productCosting(tx, c.product)
		if !cc.valued || weights[i] == 0 {
			continue
		}
		share := unitCost(tx, c.product) * c.qty
		if val > 0 {
			share = round2(val * weights[i] / total)
			if i == last {
				share = round2(left)
			}
			left -= share
		}
		v := stockIn(tx, c.product, c.qty, share/c.qty, ref)
		if cc.realTime {
			label := ref + " - " + c.name
			in.add(interim, label, 0, v)
			in.add(cc.account, label, v, 0)
		}
	}
	inID, err := in.bookID(tx, ref, 0)
	return outID, inID, err
}
