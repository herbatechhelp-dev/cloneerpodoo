package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Fixed ids (see seed): locations 1 WH/Stock, 2 Partners/Vendors, 3 Partners/Customers,
// 4 Inventory adjustment, 5 Production; user 1 Administrator; team 1 Main Quality Team.
const (
	locStock     = 1
	locVendors   = 2
	locCustomers = 3
	locProd      = 5
	adminUser    = 1

	defaultSaleWarehouse   = 4 // WHFG Gudang Finish Good
	defaultReceiptTypeWHRM = 4 // WHRM Receipts
)

func hasField(md *Model, name string) bool {
	f := findField(md, name)
	return f != nil && f.stored()
}

func num(v any) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case int64:
		return float64(n)
	case string:
		f, _ := strconv.ParseFloat(n, 64)
		return f
	}
	return 0
}

func now() string { return time.Now().Format("2006-01-02 15:04:05") }

func empty(v any) bool { return v == nil || v == "" }

// stripReadonly drops client-supplied values for readonly fields (server owns them).
func stripReadonly(md *Model, in map[string]any) {
	for _, f := range md.Fields {
		if f.Readonly {
			delete(in, f.Name)
		}
	}
}

func stateOf(md *Model, id int64) string {
	if md.StateField == "" {
		return ""
	}
	var s sql.NullString
	db.QueryRow("SELECT "+md.StateField+" FROM "+table(md.Name)+" WHERE id=?", id).Scan(&s)
	return s.String
}

func locked(md *Model, id int64) bool {
	return slices.Contains(md.LockStates, stateOf(md, id))
}

type execer interface {
	Exec(string, ...any) (sql.Result, error)
	QueryRow(string, ...any) *sql.Row
}

// nextName mimics ir.sequence: prefix + zero padded counter + suffix.
// %Y and %M in prefix/suffix are replaced by the current year/month.
func nextName(x execer, tbl, prefix string, pad int, suffix string) string {
	t := time.Now()
	r := strings.NewReplacer("%Y", t.Format("2006"), "%M", t.Format("01"))
	prefix, suffix = r.Replace(prefix), r.Replace(suffix)
	var c int
	x.QueryRow("SELECT COUNT(*) FROM "+tbl+" WHERE name LIKE ?", prefix+"%").Scan(&c)
	return fmt.Sprintf("%s%0*d%s", prefix, pad, c+1, suffix)
}

type pickingType struct {
	id           int64
	code, prefix string
	src, dst, wh sql.NullInt64
}

func loadType(x execer, id any) (pickingType, bool) {
	var t pickingType
	err := x.QueryRow("SELECT id,code,IFNULL(sequence_prefix,''),default_location_src_id,default_location_dest_id,warehouse_id FROM stock_picking_type WHERE id=?", id).
		Scan(&t.id, &t.code, &t.prefix, &t.src, &t.dst, &t.wh)
	return t, err == nil
}

func productUom(x execer, product any) any {
	var u sql.NullInt64
	x.QueryRow("SELECT uom_id FROM product_template WHERE id=?", product).Scan(&u)
	if u.Valid {
		return u.Int64
	}
	return nil
}

// defaults fills sequence numbers, initial states and defaults on create.
func defaults(md *Model, in map[string]any) error {
	if md.StateField != "" && len(md.Steps) > 0 {
		in[md.StateField] = md.Steps[0]
	}
	set := func(k string, v any) {
		if empty(in[k]) {
			in[k] = v
		}
	}
	switch md.Name {
	case "sale.order":
		in["name"] = nextName(db, "sale_order", "SO-", 5, "/HERBATECH/%M/%Y")
		in["invoice_status"] = "no"
		set("date_order", now())
		set("user_id", adminUser)
		set("team_id", 1)
		set("pricelist_id", 1)
		set("warehouse_id", defaultSaleWarehouse)
		set("picking_policy", "direct")
	case "purchase.order":
		in["name"] = nextName(db, "purchase_order", "PO-", 3, "/HERBATECH/%M/%Y")
		in["invoice_status"] = "no"
		set("priority", "0")
		set("date_order", now())
		set("picking_type_id", defaultReceiptTypeWHRM)
		set("user_id", adminUser)
	case "stock.picking":
		t, ok := loadType(db, in["picking_type_id"])
		if !ok {
			return errors.New("Operation Type is required")
		}
		in["name"] = nextName(db, "stock_picking", t.prefix, 5, "")
		in["picking_type_code"] = t.code
		set("location_id", t.src.Int64)
		set("location_dest_id", t.dst.Int64)
		set("scheduled_date", now())
		set("priority", "0")
		set("move_type", "direct")
	case "mrp.production":
		if empty(in["bom_id"]) {
			if b, ok := bomFor(db, in["product_id"]); ok {
				in["bom_id"] = b
			}
		}
		if empty(in["picking_type_id"]) && !empty(in["bom_id"]) {
			var pt sql.NullInt64
			db.QueryRow("SELECT picking_type_id FROM mrp_bom WHERE id=?", in["bom_id"]).Scan(&pt)
			if pt.Valid {
				in["picking_type_id"] = pt.Int64
			}
		}
		t, ok := loadType(db, in["picking_type_id"])
		if !ok || t.code != "mrp_operation" {
			return errors.New("set a Manufacturing Operation Type")
		}
		in["name"] = nextName(db, "mrp_production", t.prefix, 5, "")
		set("location_src_id", t.src.Int64)
		set("location_dest_id", t.dst.Int64)
		set("date_start", now())
		set("priority", "0")
		set("user_id", adminUser)
		set("product_uom_id", productUom(db, in["product_id"]))
	case "quality.point":
		in["name"] = nextName(db, "quality_point", "QCP", 5, "")
		set("team_id", 1)
		set("measure_on", "operation")
	case "quality.alert":
		in["name"] = nextName(db, "quality_alert", "QA", 5, "")
		set("team_id", 1)
		set("user_id", adminUser)
		set("date_assign", now())
	case "stock.lot":
		set("x_status_qc", "karantina")
	case "product.template":
		set("type", "consu")
		set("sale_ok", 1)
		set("purchase_ok", 1)
		set("tracking", "none")
	case "stock.scrap":
		scrapDefaults(in)
	case "res.partner":
		set("company_type", "person")
	case "account.move", "account.payment":
		accountingDefaults(md, in)
	}
	return nil
}

// compute fills non-stored fields.
func compute(md *Model, rows []map[string]any) {
	for _, row := range rows {
		row["display_name"] = row[md.NameField]
		switch md.Name {
		case "crm.lead":
			computeLead(row)
		case "mail.activity":
			computeActivity(row)
		case "project.project":
			computeProject(row)
		case "project.task":
			computeLead(row) // activity_state from activity_date_deadline
		case "hr.employee":
			computeEmployee(row)
		case "hr.department":
			computeDepartment(row)
		case "hr.leave.allocation":
			computeAllocation(row)
		case "stock.warehouse.orderpoint":
			computeOrderpoint(row)
		case "crm.lost.reason":
			var n int
			db.QueryRow("SELECT COUNT(*) FROM crm_lead WHERE lost_reason_id=?", row["id"]).Scan(&n)
			row["leads_count"] = fmt.Sprint(n)
		case "res.users":
			computeUser(row)
		case "res.groups":
			computeGroup(row)
		case "product.template":
			var q sql.NullFloat64
			db.QueryRow(`SELECT SUM(q.quantity) FROM stock_quant q JOIN stock_location l ON l.id=q.location_id
				WHERE l.usage='internal' AND q.product_id=?`, row["id"]).Scan(&q)
			row["qty_available"] = q.Float64
			row["virtual_available"] = q.Float64
		case "stock.lot":
			var q sql.NullFloat64
			db.QueryRow(`SELECT SUM(q.quantity) FROM stock_quant q JOIN stock_location l ON l.id=q.location_id
				WHERE l.usage='internal' AND q.product_id=? AND q.lot_name=?`, row["product_id"], row["name"]).Scan(&q)
			row["product_qty"] = q.Float64
		case "stock.quant":
			var st, exp, uom sql.NullString
			var cost sql.NullFloat64
			db.QueryRow("SELECT x_status_qc,expiration_date FROM stock_lot WHERE name=? AND product_id=?", row["lot_name"], row["product_id"]).Scan(&st, &exp)
			db.QueryRow("SELECT p.standard_price,u.name FROM product_template p LEFT JOIN uom_uom u ON u.id=p.uom_id WHERE p.id=?", row["product_id"]).Scan(&cost, &uom)
			row["x_status_qc"], row["expiration_date"], row["uom_name"] = st.String, exp.String, uom.String
			row["reserved_quantity"] = 0.0
			row["value"] = num(row["quantity"]) * cost.Float64
			if row["inventory_quantity"] != nil {
				row["inventory_quantity_set"] = 1
				row["inventory_diff_quantity"] = num(row["inventory_quantity"]) - num(row["quantity"])
			} else {
				row["inventory_quantity_set"], row["inventory_diff_quantity"] = 0, 0.0
			}
		case "mrp.production":
			row["components_availability"] = componentStatus(row)

		case "account.move", "account.account":
			computeAccounting(md, row)
		}
	}
}

func componentStatus(mo map[string]any) string {
	st, _ := mo["state"].(string)
	if st != "confirmed" && st != "progress" && st != "to_close" {
		return ""
	}
	rows, err := db.Query("SELECT product_id,IFNULL(lot_name,''),product_uom_qty FROM stock_move WHERE raw_production_id=? AND state NOT IN ('done','cancel')", mo["id"])
	if err != nil {
		return ""
	}
	type need struct {
		p   int64
		lot string
		q   float64
	}
	var needs []need
	for rows.Next() {
		var n need
		rows.Scan(&n.p, &n.lot, &n.q)
		needs = append(needs, n)
	}
	rows.Close()
	for _, n := range needs {
		var have sql.NullFloat64
		if n.lot != "" {
			db.QueryRow("SELECT SUM(quantity) FROM stock_quant WHERE location_id=? AND product_id=? AND lot_name=?", mo["location_src_id"], n.p, n.lot).Scan(&have)
		} else {
			db.QueryRow("SELECT SUM(quantity) FROM stock_quant WHERE location_id=? AND product_id=?", mo["location_src_id"], n.p).Scan(&have)
		}
		if have.Float64 < n.q {
			return "Not Available"
		}
	}
	return "Available"
}

// attachChildren loads one2many rows into rec[field].
func attachChildren(md *Model, rec map[string]any) {
	for _, f := range md.Fields {
		if f.Type != "one2many" {
			continue
		}
		child := findModel(f.Relation)
		rows, err := db.Query("SELECT * FROM "+table(child.Name)+" WHERE "+f.Inverse+"=? ORDER BY id", rec["id"])
		if err != nil {
			continue
		}
		data := scanRows(rows)
		rows.Close()
		decorate(child, data)
		compute(child, data)
		rec[f.Name] = data
	}
}

// lineAmounts returns (untaxed, tax) for qty*price with an optional tax.
func lineAmounts(qty, price float64, taxID any) (float64, float64) {
	sub := qty * price
	if empty(taxID) {
		return sub, 0
	}
	var rate float64
	var incl sql.NullInt64
	db.QueryRow("SELECT amount,price_include FROM account_tax WHERE id=?", taxID).Scan(&rate, &incl)
	if incl.Int64 == 1 {
		untaxed := sub / (1 + rate/100)
		return untaxed, sub - untaxed
	}
	return sub, sub * rate / 100
}

// saveChildren replaces one2many rows when the payload carries the field,
// computing line amounts and the parent totals.
func saveChildren(md *Model, id int64, in map[string]any) {
	for _, f := range md.Fields {
		if f.Type != "one2many" || f.Readonly || !fieldVisible(md, id, f) {
			continue
		}
		raw, ok := in[f.Name].([]any)
		if !ok {
			continue
		}
		child := findModel(f.Relation)
		db.Exec("DELETE FROM "+table(child.Name)+" WHERE "+f.Inverse+"=?", id)
		var untaxed, tax float64
		for _, item := range raw {
			line, _ := item.(map[string]any)
			if line == nil {
				continue
			}
			line[f.Inverse] = id
			for _, uf := range []string{"product_uom_id", "product_uom"} {
				if hasField(child, uf) && empty(line[uf]) && !empty(line["product_id"]) {
					line[uf] = productUom(db, line["product_id"])
				}
			}
			if len(child.Subtotal) == 2 {
				u, t := lineAmounts(num(line[child.Subtotal[0]]), num(line[child.Subtotal[1]]), line["tax_id"])
				line["price_subtotal"], line["price_tax"] = u, t
				untaxed += u
				tax += t
			}
			if child.Name == "account.move.line" {
				var date string
				var journal, partner sql.NullInt64
				db.QueryRow("SELECT IFNULL(date,''),journal_id,partner_id FROM account_move WHERE id=?", id).Scan(&date, &journal, &partner)
				line["date"], line["journal_id"], line["parent_state"] = date, journal.Int64, "draft"
				if empty(line["partner_id"]) && partner.Valid {
					line["partner_id"] = partner.Int64
				}
			}
			if child.Name == "stock.move" {
				var src, dst int64
				var st string
				if f.Inverse == "picking_id" {
					db.QueryRow("SELECT location_id,location_dest_id,state FROM stock_picking WHERE id=?", id).Scan(&src, &dst, &st)
				} else {
					db.QueryRow("SELECT location_src_id,state FROM mrp_production WHERE id=?", id).Scan(&src, &st)
					dst = locProd
					if st != "draft" {
						st = "assigned"
					}
				}
				line["location_id"], line["location_dest_id"], line["state"] = src, dst, st
			}
			insertRow(db, child, line)
		}
		if hasField(md, "amount_total") && len(child.Subtotal) == 2 {
			db.Exec("UPDATE "+table(md.Name)+" SET amount_untaxed=?,amount_tax=?,amount_total=? WHERE id=?", untaxed, tax, untaxed+tax, id)
		}
	}
	if md.Name == "account.move" {
		fillLineAccounts(id)
	}
}

func insertRow(x execer, md *Model, row map[string]any) (int64, error) {
	names, vals := values(md, row)
	ph := strings.TrimRight(strings.Repeat("?,", len(names)), ",")
	res, err := x.Exec("INSERT INTO "+table(md.Name)+"("+strings.Join(names, ",")+") VALUES("+ph+")", vals...)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// ---- workflow actions ----

type actionFn func(tx *sql.Tx, id int64, state string) error

var actions = map[string]map[string]actionFn{
	"sale.order": {
		"send":    setState("sale_order", "sent", "draft", "sent", "sale"),
		"confirm": confirmSale,
		"cancel":  cancelOrder("sale_order"),
		"draft":   setState("sale_order", "draft", "cancel"),
	},
	"purchase.order": {
		"send":    setState("purchase_order", "sent", "draft", "sent"),
		"confirm": confirmPurchase,
		"cancel":  cancelOrder("purchase_order"),
		"draft":   setState("purchase_order", "draft", "cancel"),
	},
	"stock.picking": {
		"confirm":  pickingConfirm,
		"validate": pickingValidate,
		"cancel":   pickingCancel,
	},
}

func runAction(w http.ResponseWriter, r *http.Request) {
	md := modelOr404(w, r)
	if md == nil {
		return
	}
	name := r.PathValue("name")
	fn := actions[md.Name][name]
	if wf := wizardActions[md.Name][name]; wf != nil { // button opening a wizard: values come in the body
		vals := map[string]any{}
		json.NewDecoder(r.Body).Decode(&vals)
		vals["_author"] = envOf(r).Name
		fn = func(tx *sql.Tx, id int64, state string) error { return wf(tx, id, state, vals) }
	}
	if target, ok := strings.CutPrefix(name, "to_"); ok && md.Clickable {
		fn = func(tx *sql.Tx, id int64, _ string) error {
			if !slices.Contains(md.Steps, target) {
				return errors.New("unknown stage")
			}
			_, err := tx.Exec("UPDATE "+table(md.Name)+" SET "+md.StateField+"=? WHERE id=?", target, id)
			if md.Name == "quality.alert" && target == "solved" {
				tx.Exec("UPDATE quality_alert SET date_close=? WHERE id=?", now(), id)
			}
			return err
		}
	}
	if fn == nil {
		jsonOut(w, 404, map[string]string{"error": "unknown action"})
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if deny(w, envOf(r).check(md, id, "write")) {
		return
	}
	if !envOf(r).buttonAllowed(md, name) {
		jsonOut(w, 403, map[string]string{"error": "You are not allowed to perform this action"})
		return
	}
	tx, err := db.Begin()
	if err != nil {
		jsonOut(w, 500, map[string]string{"error": err.Error()})
		return
	}
	defer tx.Rollback()
	var state sql.NullString
	stateCol := md.StateField
	if stateCol == "" {
		stateCol = "''"
	}
	if err := tx.QueryRow("SELECT "+stateCol+" FROM "+table(md.Name)+" WHERE id=?", id).Scan(&state); err != nil {
		jsonOut(w, 404, map[string]string{"error": "not found"})
		return
	}
	var open openRecord
	txActor.Store(tx, envOf(r).Name) // actions post chatter messages as the acting user
	defer txActor.Delete(tx)
	err = fn(tx, id, state.String)
	if err != nil && !errors.As(err, &open) {
		jsonOut(w, 400, map[string]string{"error": err.Error()})
		return
	}
	tx.Commit()
	if open.model != "" {
		logCreated(findModel(open.model), open.id, envOf(r).Name)
		jsonOut(w, 200, map[string]any{"ok": true, "open": map[string]any{"model": open.model, "id": open.id}})
		return
	}
	if next := stateOf(md, id); next != state.String {
		logMessageAs(db, envOf(r).Name, md.Name, id, "tracking", "", stateLabel(md, state.String), stateLabel(md, next))
	}
	jsonOut(w, 200, map[string]bool{"ok": true})
}

func notAllowed(state string) error { return fmt.Errorf("action not allowed in state %q", state) }

func setState(tbl, next string, from ...string) actionFn {
	return func(tx *sql.Tx, id int64, state string) error {
		if !slices.Contains(from, state) {
			return notAllowed(state)
		}
		_, err := tx.Exec("UPDATE "+tbl+" SET state=? WHERE id=?", next, id)
		return err
	}
}

// createPicking makes a Ready transfer of the given operation type from order lines (goods only).
func createPicking(tx *sql.Tx, typeID int64, origin string, partner int64, linesSQL string, orderID int64) error {
	t, ok := loadType(tx, typeID)
	if !ok {
		return errors.New("operation type not found")
	}
	rows, err := tx.Query(linesSQL, orderID)
	if err != nil {
		return err
	}
	type ln struct {
		product int64
		name    string
		qty     float64
		uom     sql.NullInt64
	}
	var lines []ln
	for rows.Next() {
		var l ln
		rows.Scan(&l.product, &l.name, &l.qty, &l.uom)
		lines = append(lines, l)
	}
	rows.Close()
	if len(lines) == 0 {
		return nil // services only: nothing to move
	}
	pid, err := insertRow(tx, findModel("stock.picking"), map[string]any{
		"name": nextName(tx, "stock_picking", t.prefix, 5, ""), "picking_type_id": t.id, "picking_type_code": t.code,
		"partner_id": partner, "location_id": t.src.Int64, "location_dest_id": t.dst.Int64,
		"scheduled_date": now(), "origin": origin, "state": "assigned", "priority": "0", "move_type": "direct",
	})
	if err != nil {
		return err
	}
	for _, l := range lines {
		if _, err := insertRow(tx, findModel("stock.move"), map[string]any{
			"picking_id": pid, "product_id": l.product, "name": l.name, "product_uom_qty": l.qty, "quantity": 0,
			"product_uom": l.uom.Int64, "location_id": t.src.Int64, "location_dest_id": t.dst.Int64, "state": "assigned",
		}); err != nil {
			return err
		}
	}
	return nil
}

func confirmSale(tx *sql.Tx, id int64, state string) error {
	if state != "draft" && state != "sent" {
		return notAllowed(state)
	}
	var name string
	var partner, wh int64
	tx.QueryRow("SELECT name,partner_id,IFNULL(warehouse_id,?) FROM sale_order WHERE id=?", defaultSaleWarehouse, id).Scan(&name, &partner, &wh)
	var typeID int64
	if err := tx.QueryRow("SELECT id FROM stock_picking_type WHERE code='outgoing' AND warehouse_id=? ORDER BY id LIMIT 1", wh).Scan(&typeID); err != nil {
		return errors.New("the warehouse has no Delivery Orders operation type")
	}
	tx.Exec("UPDATE sale_order SET state='sale',invoice_status='to invoice' WHERE id=?", id)
	return createPicking(tx, typeID, name, partner, `SELECT l.product_id,l.name,l.product_uom_qty,l.product_uom_id FROM sale_order_line l
		JOIN product_template p ON p.id=l.product_id WHERE p.type='consu' AND l.order_id=?`, id)
}

func confirmPurchase(tx *sql.Tx, id int64, state string) error {
	if state != "draft" && state != "sent" {
		return notAllowed(state)
	}
	var name string
	var partner, typeID int64
	tx.QueryRow("SELECT name,partner_id,IFNULL(picking_type_id,?) FROM purchase_order WHERE id=?", defaultReceiptTypeWHRM, id).Scan(&name, &partner, &typeID)
	tx.Exec("UPDATE purchase_order SET state='purchase',date_approve=?,receipt_status='pending',invoice_status='to invoice' WHERE id=?", now(), id)
	return createPicking(tx, typeID, name, partner, `SELECT l.product_id,l.name,l.product_qty,l.product_uom_id FROM purchase_order_line l
		JOIN product_template p ON p.id=l.product_id WHERE p.type='consu' AND l.order_id=?`, id)
}

// cancelOrder cancels the order and its not-yet-done transfers.
func cancelOrder(tbl string) actionFn {
	return func(tx *sql.Tx, id int64, state string) error {
		if state == "cancel" {
			return notAllowed(state)
		}
		var name string
		tx.QueryRow("SELECT name FROM "+tbl+" WHERE id=?", id).Scan(&name)
		var done int
		tx.QueryRow("SELECT COUNT(*) FROM stock_picking WHERE origin=? AND state='done'", name).Scan(&done)
		if done > 0 {
			return errors.New("cannot cancel: some transfers are already done")
		}
		tx.Exec("UPDATE stock_move SET state='cancel' WHERE picking_id IN (SELECT id FROM stock_picking WHERE origin=?)", name)
		tx.Exec("UPDATE stock_picking SET state='cancel' WHERE origin=?", name)
		_, err := tx.Exec("UPDATE "+tbl+" SET state='cancel' WHERE id=?", id)
		return err
	}
}

func pickingConfirm(tx *sql.Tx, id int64, state string) error {
	if state != "draft" {
		return notAllowed(state)
	}
	tx.Exec("UPDATE stock_move SET state='assigned' WHERE picking_id=?", id)
	_, err := tx.Exec("UPDATE stock_picking SET state='assigned' WHERE id=?", id)
	return err
}

func pickingCancel(tx *sql.Tx, id int64, state string) error {
	if state == "done" || state == "cancel" {
		return notAllowed(state)
	}
	tx.Exec("UPDATE stock_move SET state='cancel' WHERE picking_id=?", id)
	_, err := tx.Exec("UPDATE stock_picking SET state='cancel' WHERE id=?", id)
	return err
}

func locInfo(x execer, loc int64) (name, usage string) {
	x.QueryRow("SELECT name,usage FROM stock_location WHERE id=?", loc).Scan(&name, &usage)
	return
}

func addQuant(tx *sql.Tx, product, loc int64, lot string, qty float64) {
	if _, usage := locInfo(tx, loc); usage != "internal" {
		return
	}
	res, _ := tx.Exec("UPDATE stock_quant SET quantity=quantity+? WHERE product_id=? AND location_id=? AND IFNULL(lot_name,'')=?", qty, product, loc, lot)
	if n, _ := res.RowsAffected(); n == 0 {
		tx.Exec("INSERT INTO stock_quant(product_id,location_id,lot_name,quantity) VALUES(?,?,?,?)", product, loc, lot, qty)
	}
}

func onHand(tx *sql.Tx, product, loc int64, lot string) float64 {
	var q sql.NullFloat64
	if lot != "" {
		tx.QueryRow("SELECT SUM(quantity) FROM stock_quant WHERE location_id=? AND product_id=? AND lot_name=?", loc, product, lot).Scan(&q)
	} else {
		tx.QueryRow("SELECT SUM(quantity) FROM stock_quant WHERE location_id=? AND product_id=?", loc, product).Scan(&q)
	}
	return q.Float64
}

// checkStock enforces the Herbatech "Allow Negative Stock" product flag.
func checkStock(tx *sql.Tx, product, src int64, lot, pname string, qty float64) error {
	if _, usage := locInfo(tx, src); usage != "internal" {
		return nil
	}
	var allow sql.NullInt64
	tx.QueryRow("SELECT x_allow_negative_stock FROM product_template WHERE id=?", product).Scan(&allow)
	if allow.Int64 == 1 {
		return nil
	}
	if have := onHand(tx, product, src, lot); have < qty {
		srcName, _ := locInfo(tx, src)
		return fmt.Errorf("insufficient stock for %s in %s: need %.2f, available %.2f", pname, srcName, qty, have)
	}
	return nil
}

// lotGate applies the QC status rules of the Karantina flow:
// a lot may leave quarantine only once released; moves into Karantina,
// Reject or back to the vendor are always allowed.
func lotGate(tx *sql.Tx, product int64, lot, pname string, dst int64) error {
	var qc sql.NullString
	if err := tx.QueryRow("SELECT x_status_qc FROM stock_lot WHERE name=? AND product_id=?", lot, product).Scan(&qc); err != nil {
		return fmt.Errorf("lot %s does not exist for %s", lot, pname)
	}
	dstName, usage := locInfo(tx, dst)
	if strings.Contains(dstName, "Karantina") || strings.Contains(dstName, "Reject") || usage == "supplier" {
		return nil
	}
	if qc.String != "release" {
		return fmt.Errorf("lot %s (%s) is not released by QC (Status QC: %s)", lot, pname, qcLabel(qc.String))
	}
	return nil
}

func qcLabel(v string) string {
	for i := 0; i+1 < len(qcStatus); i += 2 {
		if qcStatus[i] == v {
			return qcStatus[i+1]
		}
	}
	return v
}

func pickingValidate(tx *sql.Tx, id int64, state string) error {
	if state != "assigned" {
		return notAllowed(state)
	}
	var code, origin string
	var src, dst, typeID int64
	var partner sql.NullInt64
	tx.QueryRow("SELECT IFNULL(picking_type_code,''),IFNULL(origin,''),location_id,location_dest_id,picking_type_id,partner_id FROM stock_picking WHERE id=?", id).
		Scan(&code, &origin, &src, &dst, &typeID, &partner)

	rows, err := tx.Query(`SELECT m.id,m.product_id,p.name,IFNULL(p.tracking,'none'),IFNULL(m.lot_name,''),m.product_uom_qty,IFNULL(m.quantity,0)
		FROM stock_move m JOIN product_template p ON p.id=m.product_id WHERE m.picking_id=? AND m.state!='cancel'`, id)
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
		return errors.New("you cannot validate a transfer if no quantities are reserved nor done")
	}
	for _, m := range moves {
		if m.track != "none" && m.lot == "" {
			return fmt.Errorf("you need to supply a Lot/Serial number for product: %s", m.pname)
		}
		if m.lot != "" {
			if code == "incoming" {
				var n int
				tx.QueryRow("SELECT COUNT(*) FROM stock_lot WHERE name=? AND product_id=?", m.lot, m.product).Scan(&n)
				if n == 0 {
					tx.Exec("INSERT INTO stock_lot(name,product_id,x_status_qc,create_date) VALUES(?,?,'karantina',?)", m.lot, m.product, now())
				}
			} else if err := lotGate(tx, m.product, m.lot, m.pname, dst); err != nil {
				return err
			}
		}
		if err := checkStock(tx, m.product, src, m.lot, m.pname, m.qty); err != nil {
			return err
		}
	}
	for _, m := range moves {
		addQuant(tx, m.product, src, m.lot, -m.qty)
		addQuant(tx, m.product, dst, m.lot, m.qty)
		tx.Exec("UPDATE stock_move SET quantity=?,state='done' WHERE id=?", m.qty, m.id)
		if err := createChecks(tx, typeID, m.product, m.lot, id, 0, partner.Int64); err != nil {
			return err
		}
		if origin == "" {
			continue
		}
		switch code {
		case "incoming":
			tx.Exec(`UPDATE purchase_order_line SET qty_received=IFNULL(qty_received,0)+?
				WHERE product_id=? AND order_id=(SELECT id FROM purchase_order WHERE name=?)`, m.qty, m.product, origin)
		case "outgoing":
			tx.Exec(`UPDATE sale_order_line SET qty_delivered=IFNULL(qty_delivered,0)+?
				WHERE product_id=? AND order_id=(SELECT id FROM sale_order WHERE name=?)`, m.qty, m.product, origin)
		}
	}
	if code == "incoming" && origin != "" {
		var open int
		tx.QueryRow(`SELECT COUNT(*) FROM purchase_order_line WHERE order_id=(SELECT id FROM purchase_order WHERE name=?)
			AND IFNULL(qty_received,0) < product_qty`, origin).Scan(&open)
		st := "full"
		if open > 0 {
			st = "partial"
		}
		tx.Exec("UPDATE purchase_order SET receipt_status=? WHERE name=?", st, origin)
	}
	var pname string
	tx.QueryRow("SELECT name FROM stock_picking WHERE id=?", id).Scan(&pname)
	vm := make([]valuedMove, len(moves))
	for i, m := range moves {
		vm[i] = valuedMove{m.product, m.qty}
	}
	if err := valuePicking(tx, pname, partner.Int64, src, dst, vm); err != nil {
		return err
	}
	_, err = tx.Exec("UPDATE stock_picking SET state='done',date_done=? WHERE id=?", now(), id)
	return err
}
