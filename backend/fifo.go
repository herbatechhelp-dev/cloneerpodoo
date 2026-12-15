package main

import (
	"database/sql"
	"math"
)

// Stock valuation layers (Odoo stock.valuation.layer): every valued stock in/out leaves a
// layer. FIFO consumes the oldest layers with remaining quantity; AVCO and standard value
// outgoing stock at the product cost.

func init() {
	Models = append(Models, Model{
		Name: "stock.valuation.layer", Label: "Stock Valuation", NameField: "description", Readonly: true,
		Fields: []Field{
			dt("create_date", "Date").L().R(),
			ch("description", "Reference").L().R(),
			m2o("product_id", "Product", "product.template").L().R(),
			fl("quantity", "Quantity").L().R(),
			fl("unit_cost", "Unit Value").L().R(),
			fl("value", "Total Value").L().R(),
			fl("remaining_qty", "Remaining Qty").L().R(),
			fl("remaining_value", "Remaining Value").R(),
		},
	})
}

func addLayer(tx *sql.Tx, product int64, qty, unit, value, remQty, remVal float64, ref string) {
	tx.Exec(`INSERT INTO stock_valuation_layer(create_date,description,product_id,quantity,unit_cost,value,remaining_qty,remaining_value)
		VALUES(?,?,?,?,?,?,?,?)`, now(), ref, product, qty, round4(unit), round2(value), remQty, round2(remVal))
}

func round4(v float64) float64 { return math.Round(v*10000) / 10000 }

// stockIn records qty units entering stock at `price` and returns their value.
// AVCO recomputes the average (quants must already include the new units);
// FIFO keeps the layer open and sets the cost to the remaining average.
func stockIn(tx *sql.Tx, product int64, qty, price float64, ref string) float64 {
	c := productCosting(tx, product)
	if c.method == "standard" {
		price = unitCost(tx, product)
	}
	value := round2(qty * price)
	switch c.method {
	case "fifo":
		addLayer(tx, product, qty, price, value, qty, value, ref)
		refreshFifoCost(tx, product)
	case "average":
		after := companyQty(tx, product)
		before := math.Max(after-qty, 0)
		avg := price
		if before+qty > 0 {
			avg = (before*unitCost(tx, product) + qty*price) / (before + qty)
		}
		tx.Exec("UPDATE product_template SET standard_price=? WHERE id=?", round4(avg), product)
		addLayer(tx, product, qty, price, value, 0, 0, ref)
	default:
		addLayer(tx, product, qty, price, value, 0, 0, ref)
	}
	return value
}

// stockOut records qty units leaving stock and returns their (positive) value.
func stockOut(tx *sql.Tx, product int64, qty float64, ref string) float64 {
	c := productCosting(tx, product)
	if c.method != "fifo" {
		value := round2(qty * unitCost(tx, product))
		addLayer(tx, product, -qty, unitCost(tx, product), -value, 0, 0, ref)
		return value
	}
	rows, err := tx.Query("SELECT id,remaining_qty,remaining_value FROM stock_valuation_layer WHERE product_id=? AND remaining_qty>0.000001 ORDER BY id", product)
	if err != nil {
		return 0
	}
	type layer struct {
		id         int64
		qty, value float64
	}
	var ls []layer
	for rows.Next() {
		var l layer
		rows.Scan(&l.id, &l.qty, &l.value)
		ls = append(ls, l)
	}
	rows.Close()
	need, value := qty, 0.0
	for _, l := range ls {
		if need <= 0.000001 {
			break
		}
		take := math.Min(need, l.qty)
		unit := l.value / l.qty
		part := take * unit
		value += part
		need -= take
		tx.Exec("UPDATE stock_valuation_layer SET remaining_qty=?,remaining_value=? WHERE id=?", l.qty-take, round2(l.value-part), l.id)
	}
	if need > 0.000001 { // more out than layered stock (e.g. negative stock): use the current cost
		value += need * unitCost(tx, product)
	}
	value = round2(value)
	addLayer(tx, product, -qty, value/qty, -value, 0, 0, ref)
	refreshFifoCost(tx, product)
	return value
}

// refreshFifoCost sets the product cost to the average of its remaining FIFO layers.
func refreshFifoCost(tx *sql.Tx, product int64) {
	var q, v float64
	tx.QueryRow("SELECT IFNULL(SUM(remaining_qty),0),IFNULL(SUM(remaining_value),0) FROM stock_valuation_layer WHERE product_id=? AND remaining_qty>0", product).Scan(&q, &v)
	if q > 0.000001 {
		tx.Exec("UPDATE product_template SET standard_price=? WHERE id=?", round4(v/q), product)
	}
}
