package main

import (
	"database/sql"
	"errors"
	"fmt"
)

// Scrap orders (stock.scrap), e.g. finished goods taken from an MO for product testing.
// The scrap location's valuation account receives the cost (Virtual Locations/Scrap/ MO ->
// 51000120 Biaya Pengujian Produk), and the entry is booked whatever the company valuation
// mode, as on the live instance.

const locScrapMO = 28

func init() {
	Models = append(Models, Model{
		Name: "stock.scrap", Label: "Scrap Orders", NameField: "name",
		StateField: "state", Steps: []string{"draft", "done"}, LockStates: []string{"done"},
		Buttons: []Button{btn("validate", "Validate", true, "draft")},
		Fields: []Field{
			ch("name", "Reference").L().R(),
			m2o("product_id", "Product", "product.template").Req().L(),
			fl("scrap_qty", "Quantity").Req().L(),
			m2o("product_uom_id", "Unit", "uom.uom").L(),
			ch("lot_name", "Lot/Serial").L(),
			m2o("location_id", "Source Location", "stock.location").Req().L().Rt(),
			m2o("scrap_location_id", "Scrap Location", "stock.location").Req().L().Rt(),
			m2o("production_id", "Manufacturing Order", "mrp.production").Rt(),
			ch("origin", "Source Document").Rt(),
			dt("date_done", "Date").L().R(),
			sel("state", "Status", "draft", "Draft", "done", "Done").L().R(),
		},
	})
	actions["stock.scrap"] = map[string]actionFn{"validate": scrapValidate}
	actions["mrp.production"]["scrap"] = moScrap
}

func locationAccount(x execer, loc int64) int64 {
	var acc sql.NullInt64
	x.QueryRow("SELECT valuation_account_id FROM stock_location WHERE id=?", loc).Scan(&acc)
	return acc.Int64
}

func scrapDefaults(in map[string]any) {
	in["name"] = nextName(db, "stock_scrap", "SP/", 5, "")
	if empty(in["scrap_location_id"]) {
		in["scrap_location_id"] = locScrapMO
	}
	if empty(in["product_uom_id"]) && !empty(in["product_id"]) {
		in["product_uom_id"] = productUom(db, in["product_id"])
	}
}

// moScrap opens a draft scrap of the MO's finished product, taken from its finished location.
func moScrap(tx *sql.Tx, id int64, state string) error {
	var product, dst int64
	var name, lot string
	tx.QueryRow("SELECT product_id,IFNULL(location_dest_id,0),name,IFNULL(lot_producing,'') FROM mrp_production WHERE id=?", id).Scan(&product, &dst, &name, &lot)
	sid, err := insertRow(tx, findModel("stock.scrap"), map[string]any{
		"name": nextName(tx, "stock_scrap", "SP/", 5, ""), "product_id": product, "scrap_qty": 1, "product_uom_id": productUom(tx, product),
		"lot_name": lot, "location_id": dst, "scrap_location_id": locScrapMO, "production_id": id, "origin": name, "state": "draft",
	})
	if err != nil {
		return err
	}
	return openRecord{"stock.scrap", sid}
}

func scrapValidate(tx *sql.Tx, id int64, state string) error {
	if state != "draft" {
		return notAllowed(state)
	}
	var name, lot, ref string
	var product, src, dst int64
	var qty float64
	var mo sql.NullInt64
	tx.QueryRow(`SELECT s.name,IFNULL(s.lot_name,''),s.product_id,s.location_id,s.scrap_location_id,s.scrap_qty,s.production_id,IFNULL(m.name,'')
		FROM stock_scrap s LEFT JOIN mrp_production m ON m.id=s.production_id WHERE s.id=?`, id).
		Scan(&name, &lot, &product, &src, &dst, &qty, &mo, &ref)
	if qty <= 0 {
		return errors.New("the quantity to scrap must be positive")
	}
	pname := productName(tx, product)
	var track string
	tx.QueryRow("SELECT IFNULL(tracking,'none') FROM product_template WHERE id=?", product).Scan(&track)
	if track != "none" && lot == "" {
		return fmt.Errorf("you need to supply a Lot/Serial number for product: %s", pname)
	}
	if err := checkStock(tx, product, src, lot, pname, qty); err != nil {
		return err
	}
	if ref == "" {
		ref = name
	}
	addQuant(tx, product, src, lot, -qty)
	val := 0.0
	c := productCosting(tx, product)
	if c.valued {
		val = stockOut(tx, product, qty, ref)
	}
	smID, err := insertRow(tx, findModel("stock.move"), map[string]any{
		"product_id": product, "name": ref, "lot_name": lot, "product_uom_qty": qty, "quantity": qty,
		"product_uom": productUom(tx, product), "location_id": src, "location_dest_id": dst, "state": "done", "price_unit": val / qty,
	})
	if err != nil {
		return err
	}
	if c.valued && c.realTime {
		acc := locationAccount(tx, dst)
		if acc == 0 {
			acc = accID(tx, accAdjustment)
		}
		label := ref + " - " + pname
		v := valuation{}
		v.add(c.account, label, 0, val)
		v.add(acc, label, val, 0)
		mid, err := v.bookID(tx, ref, 0)
		if err != nil {
			return err
		}
		tx.Exec("UPDATE stock_move SET account_move_id=? WHERE id=?", mid, smID)
	}
	_, err = tx.Exec("UPDATE stock_scrap SET state='done',date_done=?,origin=IFNULL(NULLIF(origin,''),?) WHERE id=?", now(), ref, id)
	return err
}
