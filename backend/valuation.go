package main

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"
)

// Manual journal entries, inventory valuation (standard / AVCO, automated or manual)
// and physical inventory adjustments.

const (
	accInterim    = "29000000" // Interim Stock: received not billed
	accCOGS       = "51000010" // Harga Pokok Penjualan
	accAdjustment = "51000130" // Penyesuaian Persediaan
	accWIP        = "11300102" // Persediaan Barang dalam Proses
	accOpening    = "39000000" // Historical Balance
	journalStock  = 8          // STJ Inventory Valuation
	locInventory  = 4          // Virtual Locations/Inventory adjustment
)

// Default inventory account per product category (Persediaan ...), used for seeding.
var categStockAccount = map[string]string{
	"Raw Materials":       "11300103",
	"Packaging Materials": "11300104",
	"Finished Goods":      "11300101",
	"All / WIP":           accWIP,
	"FG Retur":            "11300115",
	"Jasa Maklon":         "11300110",
}

// fieldVisible evaluates a field's When() condition against the stored record.
func fieldVisible(md *Model, id int64, f Field) bool {
	if f.If == "" {
		return true
	}
	neg := strings.Contains(f.If, "!=")
	sep := "="
	if neg {
		sep = "!="
	}
	k, v, _ := strings.Cut(f.If, sep)
	if !hasField(md, k) {
		return true
	}
	var cur sql.NullString
	db.QueryRow("SELECT "+k+" FROM "+table(md.Name)+" WHERE id=?", id).Scan(&cur)
	return (cur.String == v) != neg
}

// postEntry validates a manual journal entry written in the Journal Items tab.
func postEntry(tx *sql.Tx, id int64, name string, journal int64) error {
	var d, c float64
	var n int
	tx.QueryRow("SELECT COUNT(*),IFNULL(SUM(debit),0),IFNULL(SUM(credit),0) FROM account_move_line WHERE move_id=?", id).Scan(&n, &d, &c)
	if n == 0 {
		return errors.New("you need to add a line before posting")
	}
	var bad int
	tx.QueryRow("SELECT COUNT(*) FROM account_move_line WHERE move_id=? AND (account_id IS NULL OR (IFNULL(debit,0)=0 AND IFNULL(credit,0)=0))", id).Scan(&bad)
	if bad > 0 {
		return errors.New("every line needs an account and a debit or credit amount")
	}
	if math.Abs(d-c) > 0.01 {
		return fmt.Errorf("the entry is not balanced: debit %.2f, credit %.2f (difference %.2f)", d, c, d-c)
	}
	var date string
	tx.QueryRow("SELECT IFNULL(date,'') FROM account_move WHERE id=?", id).Scan(&date)
	if date == "" {
		date = time.Now().Format("2006-01-02")
	}
	if name == "/" || name == "" {
		prefix, pad := journalSeq(tx, journal, false)
		name = nextName(tx, "account_move", prefix, pad, "")
	}
	tx.Exec("UPDATE account_move_line SET parent_state='posted',date=?,journal_id=? WHERE move_id=?", date, journal, id)
	_, err := tx.Exec("UPDATE account_move SET name=?,state='posted',date=?,amount_total=? WHERE id=?", name, date, round2(d), id)
	return err
}

// ---- product costing ----

type costing struct {
	valued   bool   // storable goods
	method   string // standard | average | fifo (fifo is handled like average)
	realTime bool   // automated valuation: book STJ entries
	account  int64  // stock valuation account
}

func productCosting(x execer, product int64) costing {
	var typ, method, valuation, categ string
	var storable, acc sql.NullInt64
	x.QueryRow(`SELECT IFNULL(p.type,''),p.is_storable,IFNULL(c.property_cost_method,'standard'),IFNULL(c.property_valuation,'manual_periodic'),
		c.property_stock_valuation_account_id,IFNULL(c.name,'') FROM product_template p LEFT JOIN product_category c ON c.id=p.categ_id WHERE p.id=?`, product).
		Scan(&typ, &storable, &method, &valuation, &acc, &categ)
	c := costing{valued: typ == "consu" && storable.Int64 == 1, method: method, realTime: valuation == "real_time", account: acc.Int64}
	if c.account == 0 {
		code, ok := categStockAccount[categ]
		if !ok {
			code = "11300180" // Persediaan Lain-Lain
		}
		c.account = accID(x, code)
	}
	return c
}

func isValued(x execer, product int64) bool { return productCosting(x, product).valued }

func unitCost(x execer, product int64) float64 {
	var c float64
	x.QueryRow("SELECT IFNULL(standard_price,0) FROM product_template WHERE id=?", product).Scan(&c)
	return c
}

func companyQty(x execer, product int64) float64 {
	var q sql.NullFloat64
	x.QueryRow(`SELECT SUM(q.quantity) FROM stock_quant q JOIN stock_location l ON l.id=q.location_id
		WHERE l.usage='internal' AND q.product_id=?`, product).Scan(&q)
	return q.Float64
}

// updateAverage recomputes the AVCO cost after qtyIn units came in at unit price `price`.
// It must be called after the quants were increased.
func updateAverage(x execer, product int64, qtyIn, price float64) {
	c := productCosting(x, product)
	if c.method == "standard" || qtyIn <= 0 {
		return
	}
	after := companyQty(x, product)
	before := after - qtyIn
	if before < 0 {
		before = 0
	}
	avg := price
	if before+qtyIn > 0 {
		avg = (before*unitCost(x, product) + qtyIn*price) / (before + qtyIn)
	}
	x.Exec("UPDATE product_template SET standard_price=? WHERE id=?", math.Round(avg*10000)/10000, product)
}

// purchasePrice is the untaxed unit price of the product on the purchase order the receipt comes from.
func purchasePrice(x execer, origin string, product int64) (float64, bool) {
	var sub, qty float64
	err := x.QueryRow(`SELECT IFNULL(SUM(l.price_subtotal),0),IFNULL(SUM(l.product_qty),0) FROM purchase_order_line l
		JOIN purchase_order o ON o.id=l.order_id WHERE o.name=? AND l.product_id=?`, origin, product).Scan(&sub, &qty)
	if err != nil || qty == 0 {
		return 0, false
	}
	return sub / qty, true
}

// valuation accumulates debit/credit per account and books one STJ entry.
type valuation map[int64][2]float64

func (v valuation) add(acc int64, debit, credit float64) {
	cur := v[acc]
	v[acc] = [2]float64{cur[0] + debit, cur[1] + credit}
}

func (v valuation) book(tx *sql.Tx, ref string, partner int64) error {
	var jls []jline
	var total float64
	for acc, dc := range v {
		net := round2(dc[0] - dc[1])
		if net > 0 {
			jls = append(jls, jline{acc, ref, net, 0})
			total += net
		} else if net < 0 {
			jls = append(jls, jline{acc, ref, 0, -net})
		}
	}
	if len(jls) == 0 {
		return nil
	}
	date := time.Now().Format("2006-01-02")
	prefix, pad := journalSeq(tx, journalStock, false)
	move := map[string]any{
		"move_type": "entry", "name": nextName(tx, "account_move", prefix, pad, ""), "journal_id": journalStock,
		"date": date, "ref": ref, "state": "posted", "amount_total": round2(total),
	}
	if partner > 0 {
		move["partner_id"] = partner
	}
	mid, err := insertRow(tx, findModel("account.move"), move)
	if err != nil {
		return err
	}
	return writeLines(tx, mid, journalStock, date, partner, jls, "posted")
}

type valuedMove struct {
	product int64
	qty     float64
}

// valuePicking values a validated transfer (quants already moved):
//
//	vendor -> stock:    Dr Inventory / Cr Interim Stock at the PO price (AVCO cost updated)
//	stock -> customer:  Dr COGS / Cr Inventory at the current cost
//	stock -> vendor:    Dr Interim Stock / Cr Inventory (return)
//	stock <-> inventory adjustment: Dr/Cr Penyesuaian Persediaan
//
// Internal moves are not valued; entries are booked only for automated categories.
func valuePicking(tx *sql.Tx, ref string, partner, src, dst int64, moves []valuedMove) error {
	_, su := locInfo(tx, src)
	_, du := locInfo(tx, dst)
	if su == du || (su == "internal" && du == "internal") {
		return nil
	}
	var origin string
	tx.QueryRow("SELECT IFNULL(origin,'') FROM stock_picking WHERE name=?", ref).Scan(&origin)
	counter := map[string]string{"supplier": accInterim, "customer": accCOGS, "inventory": accAdjustment, "production": accWIP}
	v := valuation{}
	for _, m := range moves {
		c := productCosting(tx, m.product)
		if !c.valued {
			continue
		}
		price := unitCost(tx, m.product)
		if du == "internal" && su == "supplier" {
			if p, ok := purchasePrice(tx, origin, m.product); ok && c.method != "standard" {
				price = p
			}
			updateAverage(tx, m.product, m.qty, price)
		}
		tx.Exec("UPDATE stock_move SET price_unit=? WHERE picking_id=(SELECT id FROM stock_picking WHERE name=?) AND product_id=?", price, ref, m.product)
		if !c.realTime {
			continue
		}
		val := round2(m.qty * price)
		switch {
		case du == "internal": // goods come in
			v.add(c.account, val, 0)
			v.add(accID(tx, counter[su]), 0, val)
		case su == "internal": // goods go out
			v.add(accID(tx, counter[du]), val, 0)
			v.add(c.account, 0, val)
		}
	}
	return v.book(tx, ref, partner)
}

// valueProduction: components are credited at their cost into WIP and the finished product is
// debited at the total component cost; for AVCO products this cost updates the average.
func valueProduction(tx *sql.Tx, ref string, components []valuedMove, product int64, qty float64) error {
	v := valuation{}
	wip := accID(tx, accWIP)
	var cost float64
	for _, m := range components {
		c := productCosting(tx, m.product)
		if !c.valued {
			continue
		}
		val := round2(m.qty * unitCost(tx, m.product))
		cost += val
		if c.realTime {
			v.add(wip, val, 0)
			v.add(c.account, 0, val)
		}
	}
	fc := productCosting(tx, product)
	if fc.valued && cost > 0 && qty > 0 {
		updateAverage(tx, product, qty, cost/qty)
		if fc.realTime {
			v.add(fc.account, cost, 0)
			v.add(wip, 0, cost)
		}
	}
	return v.book(tx, ref, 0)
}

// ---- physical inventory ----

func init() {
	actions["stock.quant"] = map[string]actionFn{"apply": quantApply, "clear": quantClear}
	collectionActions["stock.quant"] = map[string]func(*sql.Tx) error{"apply_all": quantApplyAll}
}

var collectionActions = map[string]map[string]func(*sql.Tx) error{}

func runCollectionAction(w http.ResponseWriter, r *http.Request) {
	md := modelOr404(w, r)
	if md == nil {
		return
	}
	fn := collectionActions[md.Name][r.PathValue("name")]
	if fn == nil {
		jsonOut(w, 404, map[string]string{"error": "unknown action"})
		return
	}
	tx, err := db.Begin()
	if err != nil {
		jsonOut(w, 500, map[string]string{"error": err.Error()})
		return
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		jsonOut(w, 400, map[string]string{"error": err.Error()})
		return
	}
	tx.Commit()
	jsonOut(w, 200, map[string]bool{"ok": true})
}

func quantClear(tx *sql.Tx, id int64, _ string) error {
	_, err := tx.Exec("UPDATE stock_quant SET inventory_quantity=NULL,inventory_date=NULL WHERE id=?", id)
	return err
}

// quantApply books the counted quantity: a done move from/to Inventory adjustment,
// the quant update and (for automated categories) the valuation entry.
func quantApply(tx *sql.Tx, id int64, _ string) error {
	var product, loc int64
	var lot string
	var qty float64
	var counted sql.NullFloat64
	if err := tx.QueryRow("SELECT product_id,location_id,IFNULL(lot_name,''),IFNULL(quantity,0),inventory_quantity FROM stock_quant WHERE id=?", id).
		Scan(&product, &loc, &lot, &qty, &counted); err != nil {
		return errors.New("quant not found")
	}
	if !counted.Valid {
		return errors.New("set a Counted Quantity first")
	}
	var pname, track string
	tx.QueryRow("SELECT name,IFNULL(tracking,'none') FROM product_template WHERE id=?", product).Scan(&pname, &track)
	if track != "none" && lot == "" {
		return fmt.Errorf("you need to supply a Lot/Serial number for product: %s", pname)
	}
	diff := counted.Float64 - qty
	if math.Abs(diff) > 0.00001 {
		src, dst := int64(locInventory), loc
		if diff < 0 {
			src, dst = loc, locInventory
		}
		if lot != "" {
			var n int
			tx.QueryRow("SELECT COUNT(*) FROM stock_lot WHERE name=? AND product_id=?", lot, product).Scan(&n)
			if n == 0 {
				tx.Exec("INSERT INTO stock_lot(name,product_id,x_status_qc,create_date) VALUES(?,?,'karantina',?)", lot, product, now())
			}
		}
		if _, err := insertRow(tx, findModel("stock.move"), map[string]any{
			"product_id": product, "name": "Product Quantity Updated", "lot_name": lot, "product_uom_qty": math.Abs(diff),
			"quantity": math.Abs(diff), "product_uom": productUom(tx, product), "location_id": src, "location_dest_id": dst,
			"state": "done", "price_unit": unitCost(tx, product),
		}); err != nil {
			return err
		}
		tx.Exec("UPDATE stock_quant SET quantity=? WHERE id=?", counted.Float64, id)
		if err := valuePicking(tx, "Product Quantity Updated - "+pname, 0, src, dst, []valuedMove{{product, math.Abs(diff)}}); err != nil {
			return err
		}
	}
	return quantClear(tx, id, "")
}

func quantApplyAll(tx *sql.Tx) error {
	rows, err := tx.Query("SELECT id FROM stock_quant WHERE inventory_quantity IS NOT NULL")
	if err != nil {
		return err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		rows.Scan(&id)
		ids = append(ids, id)
	}
	rows.Close()
	if len(ids) == 0 {
		return errors.New("there is no counted quantity to apply")
	}
	for _, id := range ids {
		if err := quantApply(tx, id, ""); err != nil {
			return err
		}
	}
	return nil
}

// seedOpeningValuation books the opening balance of the demo stock against Historical Balance.
func seedOpeningValuation() {
	tx, err := db.Begin()
	if err != nil {
		return
	}
	defer tx.Rollback()
	rows, err := tx.Query(`SELECT q.product_id,SUM(q.quantity) FROM stock_quant q JOIN stock_location l ON l.id=q.location_id
		WHERE l.usage='internal' GROUP BY q.product_id`)
	if err != nil {
		return
	}
	var ms []valuedMove
	for rows.Next() {
		var m valuedMove
		rows.Scan(&m.product, &m.qty)
		ms = append(ms, m)
	}
	rows.Close()
	v := valuation{}
	for _, m := range ms {
		c := productCosting(tx, m.product)
		if !c.valued || !c.realTime {
			continue
		}
		val := round2(m.qty * unitCost(tx, m.product))
		v.add(c.account, val, 0)
		v.add(accID(tx, accOpening), 0, val)
	}
	if v.book(tx, "Opening Inventory Balance", 0) == nil {
		tx.Commit()
	}
}
