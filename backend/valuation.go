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
	// other categories use 11300180 Persediaan Lain-Lain
	"FG Retur":    "11300115",
	"Jasa Maklon": "11300110",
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
// One line per product and account, labelled "REF - Product" like the live instance.
type valuation []jline

func (v *valuation) add(acc int64, label string, debit, credit float64) {
	debit, credit = round2(debit), round2(credit)
	if debit != 0 || credit != 0 {
		*v = append(*v, jline{acc, label, debit, credit})
	}
}

func productName(x execer, product int64) string {
	var n string
	x.QueryRow("SELECT name FROM product_template WHERE id=?", product).Scan(&n)
	return n
}

func (v valuation) book(tx *sql.Tx, ref string, partner int64) error {
	_, err := v.bookID(tx, ref, partner)
	return err
}

// bookID books the entry and returns its id (0 when there was nothing to book).
func (v valuation) bookID(tx *sql.Tx, ref string, partner int64) (int64, error) {
	jls := []jline(v)
	var total float64
	for _, l := range jls {
		total += l.debit
	}
	if len(jls) == 0 {
		return 0, nil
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
		return 0, err
	}
	return mid, writeLines(tx, mid, journalStock, date, partner, jls, "posted")
}

type valuedMove struct {
	product int64
	qty     float64
}

// valuePicking values a validated transfer (quants already moved):
//
//	vendor -> stock:    Dr Inventory / Cr Interim Stock at the PO price (new valuation layer)
//	stock -> customer:  Dr COGS / Cr Inventory at the FIFO/AVCO/standard cost
//	stock -> vendor:    Dr Interim Stock / Cr Inventory (return)
//	stock <-> inventory adjustment: Dr/Cr Penyesuaian Persediaan
//
// Internal moves are not valued; entries are booked only for automated categories.
// moveID, when given, is the stock move the entry belongs to (moves outside a transfer).
func valuePicking(tx *sql.Tx, ref string, partner, src, dst int64, moves []valuedMove, moveID ...int64) error {
	_, su := locInfo(tx, src)
	_, du := locInfo(tx, dst)
	if su == du || (su == "internal" && du == "internal") {
		return nil
	}
	var origin string
	tx.QueryRow("SELECT IFNULL(origin,'') FROM stock_picking WHERE name=?", ref).Scan(&origin)
	for _, m := range moves {
		c := productCosting(tx, m.product)
		if !c.valued {
			continue
		}
		var val float64
		if du == "internal" { // goods come in
			price := unitCost(tx, m.product)
			if su == "supplier" && c.method != "standard" {
				if p, ok := purchasePrice(tx, origin, m.product); ok {
					price = p
				}
			}
			val = stockIn(tx, m.product, m.qty, price, ref)
		} else {
			val = stockOut(tx, m.product, m.qty, ref)
		}
		if m.qty > 0 {
			tx.Exec("UPDATE stock_move SET price_unit=? WHERE picking_id=(SELECT id FROM stock_picking WHERE name=?) AND product_id=?", val/m.qty, ref, m.product)
		}
		// periodic company valuation: receipts, deliveries and adjustments only leave valuation layers
		if !c.realTime || companyValuation(tx) == "periodic" {
			continue
		}
		// perpetual: one entry per product, Interim Stock as counterpart (as on the live instance)
		label := ref
		if !strings.HasPrefix(ref, "Product Quantity") {
			label = ref + " - " + productName(tx, m.product)
		}
		interim := accID(tx, accInterim)
		other := dst
		if du == "internal" {
			other = src
		}
		if acc := locationAccount(tx, other); acc > 0 {
			interim = acc
		}
		v := valuation{}
		if du == "internal" {
			v.add(interim, label, 0, val)
			v.add(c.account, label, val, 0)
		} else {
			v.add(c.account, label, 0, val)
			v.add(interim, label, val, 0)
		}
		mid, err := v.bookID(tx, label, partner)
		if err != nil {
			return err
		}
		// link the stock move to its entry, so the periodic closing does not count it again
		if len(moveID) > 0 {
			tx.Exec("UPDATE stock_move SET account_move_id=? WHERE id=?", mid, moveID[0])
		} else {
			tx.Exec("UPDATE stock_move SET account_move_id=? WHERE picking_id=(SELECT id FROM stock_picking WHERE name=?) AND product_id=?", mid, ref, m.product)
		}
	}
	return nil
}

// valueProduction books two STJ entries per MO, as on the live instance:
//
//	components:       Cr component stock account / Dr Interim Stock
//	finished product: Dr finished stock account  / Cr Interim Stock (at the components' cost)
//
// It returns the ids of the components entry and of the finished product entry.
func valueProduction(tx *sql.Tx, ref string, components []valuedMove, product int64, qty float64) (int64, int64, error) {
	interim := accID(tx, accInterim)
	comp := valuation{}
	var cost float64
	for _, m := range components {
		c := productCosting(tx, m.product)
		if !c.valued {
			continue
		}
		val := stockOut(tx, m.product, m.qty, ref)
		cost += val
		if c.realTime {
			label := ref + " - " + productName(tx, m.product)
			comp.add(c.account, label, 0, val)
			comp.add(interim, label, val, 0)
		}
	}
	compID, err := comp.bookID(tx, ref, 0)
	if err != nil {
		return 0, 0, err
	}
	fc := productCosting(tx, product)
	if !fc.valued || qty <= 0 {
		return compID, 0, nil
	}
	price := unitCost(tx, product)
	if cost > 0 {
		price = cost / qty
	}
	val := stockIn(tx, product, qty, price, ref)
	fin := valuation{}
	if fc.realTime {
		label := ref + " - " + productName(tx, product)
		fin.add(interim, label, 0, val)
		fin.add(fc.account, label, val, 0)
	}
	finID, err := fin.bookID(tx, ref, 0)
	return compID, finID, err
}

// companyValuation returns the company's inventory valuation mode: periodic or real_time.
func companyValuation(x execer) string {
	var v string
	x.QueryRow("SELECT IFNULL(inventory_valuation,'periodic') FROM res_company ORDER BY id LIMIT 1").Scan(&v)
	if v == "" {
		v = "periodic"
	}
	return v
}

// cogsLines adds the anglo-saxon cost of goods sold to a customer invoice (as on the live
// instance): Dr the category expense account (Harga Pokok Penjualan) / Cr the stock account
// (periodic) or Interim Stock (perpetual), at the cost of the delivered goods.
func cogsLines(tx *sql.Tx, move int64, refund bool) ([]jline, error) {
	var origin string
	tx.QueryRow("SELECT IFNULL(invoice_origin,'') FROM account_move WHERE id=?", move).Scan(&origin)
	rows, err := tx.Query("SELECT IFNULL(product_id,0),IFNULL(name,''),IFNULL(quantity,0) FROM account_invoice_line WHERE move_id=?", move)
	if err != nil {
		return nil, err
	}
	type il struct {
		product int64
		name    string
		qty     float64
	}
	var ls []il
	for rows.Next() {
		var l il
		rows.Scan(&l.product, &l.name, &l.qty)
		ls = append(ls, l)
	}
	rows.Close()
	periodic := companyValuation(tx) == "periodic"
	var out []jline
	for _, l := range ls {
		if l.product == 0 || l.qty == 0 {
			continue
		}
		c := productCosting(tx, l.product)
		if !c.valued {
			continue
		}
		unit := unitCost(tx, l.product)
		var delivered sql.NullFloat64
		tx.QueryRow(`SELECT SUM(m.quantity*m.price_unit)/NULLIF(SUM(m.quantity),0) FROM stock_move m JOIN stock_picking p ON p.id=m.picking_id
			WHERE p.origin=? AND m.product_id=? AND m.state='done' AND p.picking_type_code='outgoing' AND m.price_unit IS NOT NULL`, origin, l.product).Scan(&delivered)
		if delivered.Valid && delivered.Float64 > 0 {
			unit = delivered.Float64
		}
		val := round2(l.qty * unit)
		if val == 0 {
			continue
		}
		var expense sql.NullInt64
		tx.QueryRow("SELECT c.property_account_expense_categ_id FROM product_template p JOIN product_category c ON c.id=p.categ_id WHERE p.id=?", l.product).Scan(&expense)
		exp := expense.Int64
		if exp == 0 {
			exp = accID(tx, accCOGS)
		}
		stock := c.account
		if !periodic {
			stock = accID(tx, accInterim)
		}
		if refund {
			out = append(out, jline{stock, l.name, val, 0}, jline{exp, l.name, 0, val})
		} else {
			out = append(out, jline{stock, l.name, 0, val}, jline{exp, l.name, val, 0})
		}
	}
	return out, nil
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
	if deny(w, envOf(r).check(md, 0, "write")) {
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
		smID, err := insertRow(tx, findModel("stock.move"), map[string]any{
			"product_id": product, "name": "Product Quantity Updated", "lot_name": lot, "product_uom_qty": math.Abs(diff),
			"quantity": math.Abs(diff), "product_uom": productUom(tx, product), "location_id": src, "location_dest_id": dst,
			"state": "done", "price_unit": unitCost(tx, product),
		})
		if err != nil {
			return err
		}
		tx.Exec("UPDATE stock_quant SET quantity=? WHERE id=?", counted.Float64, id)
		if err := valuePicking(tx, "Product Quantity Updated - "+pname, 0, src, dst, []valuedMove{{product, math.Abs(diff)}}, smID); err != nil {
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
		val := stockIn(tx, m.product, m.qty, unitCost(tx, m.product), "Opening Inventory Balance")
		label := "Opening Inventory Balance - " + productName(tx, m.product)
		v.add(c.account, label, val, 0)
		v.add(accID(tx, accOpening), label, 0, val)
	}
	if v.book(tx, "Opening Inventory Balance", 0) == nil {
		tx.Commit()
	}
}
