package main

// Inventory > Replenishment (Odoo 19 stock.warehouse.orderpoint): min/max reordering rules, the
// forecast they are checked against and the "Order Once" / "Automate" / "Snooze" actions.
//
//   forecast  = on hand (internal locations, reject excluded)
//             + in progress: open RFQs / purchase orders not received yet, open manufacturing
//               orders of the product (draft included, like Odoo's quantity in progress)
//             − demand: components still to consume by open MOs, deliveries not done
//   to order  = when forecast < min: max − forecast, rounded up to the multiple and to the
//               vendor's minimum quantity; a quantity typed by the user wins (qty_to_order_manual)
//
// Order Once on a "buy" rule adds a line to the vendor's draft RFQ for the rule's receipt type
// (created when there is none); on a "manufacture" rule it creates and confirms an MO from the
// product's BoM. "Run Scheduler" orders every automated rule that needs it. Products with a
// negative forecast and no rule get a manual rule (min 0 / max 0), as Odoo does when the
// Replenishment menu is opened.

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"time"
)

var replenishModels = []Model{
	{Name: "product.supplierinfo", Label: "Vendor Pricelists", NameField: "partner_id", Fields: []Field{
		m2o("partner_id", "Vendor", "res.partner").Req().L(),
		m2o("product_tmpl_id", "Product", "product.template").Req().L(),
		ch("product_code", "Vendor Product Code").L(),
		fl("min_qty", "Minimal Quantity").L(),
		fl("price", "Price").L(),
		it("delay", "Delivery Lead Time (days)").L().Def("1"),
		it("sequence", "Sequence").Def("10")}},
	{Name: "stock.warehouse.orderpoint", Label: "Replenishment", NameField: "name", Fields: []Field{
		ch("name", "Name").R().L(),
		m2o("product_id", "Product", "product.template").Req().L(),
		m2o("location_id", "Location", "stock.location").Req().L(),
		m2o("warehouse_id", "Warehouse", "stock.warehouse").R().L(),
		sel("route", "Route", "buy", "Buy", "manufacture", "Manufacture").Req().L().Def("buy"),
		m2o("supplier_id", "Vendor", "res.partner").L(),
		fl("product_min_qty", "Min").L(),
		fl("product_max_qty", "Max").L(),
		fl("qty_multiple", "Multiple Quantity").L().Def("1"),
		sel("trigger", "Trigger", "auto", "Auto", "manual", "Manual").Req().L().Def("manual"),
		da("snoozed_until", "Snoozed").L(),
		fl("qty_to_order_manual", "To Order (manual)"),
		fl("qty_on_hand", "On Hand").C().L(), fl("qty_forecast", "Forecast").C().L(), fl("qty_to_order", "To Order").C().L(),
		bo("active", "Active").Def("1")}},
}

func init() {
	Models = append(Models, replenishModels...)
	accessSeed = append(accessSeed,
		"product.supplierinfo 1:r--- 59:rwcu 67:rwcu",
		"stock.warehouse.orderpoint 66:r--- 67:rwcu 59:r---")
	viewModel["replenishment"] = "stock.warehouse.orderpoint"
	constraints["stock.warehouse.orderpoint"] = orderpointConstraint
	actions["stock.warehouse.orderpoint"] = map[string]actionFn{
		"order_once": func(tx *sql.Tx, id int64, _ string) error { _, err := orderpointOrder(tx, id, -1); return err },
		"automate": func(tx *sql.Tx, id int64, _ string) error {
			_, err := tx.Exec("UPDATE stock_warehouse_orderpoint SET trigger='auto', snoozed_until=NULL WHERE id=?", id)
			return err
		},
	}
}

func orderpointConstraint(_ *Env, id int64, rec, in map[string]any) error {
	if num(rec["product_max_qty"]) < num(rec["product_min_qty"]) {
		return errors.New("the maximum quantity must be greater than or equal to the minimum quantity")
	}
	if rec["qty_multiple"] != nil && num(rec["qty_multiple"]) < 0 {
		return errors.New("the multiple quantity cannot be negative")
	}
	if truthy(rec["location_id"]) {
		var wh sql.NullInt64
		db.QueryRow("SELECT warehouse_id FROM stock_location WHERE id=?", rec["location_id"]).Scan(&wh)
		if wh.Valid {
			in["warehouse_id"] = wh.Int64
		}
	}
	if id == 0 {
		in["name"] = nextName(db, "stock_warehouse_orderpoint", "OP/", 5, "")
		var dup int
		db.QueryRow("SELECT COUNT(*) FROM stock_warehouse_orderpoint WHERE product_id=? AND location_id=? AND IFNULL(active,1)=1", rec["product_id"], rec["location_id"]).Scan(&dup)
		if dup > 0 {
			return errors.New("a replenishment rule already exists for this product and location")
		}
	}
	return nil
}

// ---- forecast ----

type forecast struct {
	OnHand, Incoming, Demand float64
}

func (f forecast) value() float64 { return f.OnHand + f.Incoming - f.Demand }

func productForecast(x execer, product int64) forecast {
	var f forecast
	x.QueryRow(`SELECT IFNULL(SUM(q.quantity),0) FROM stock_quant q JOIN stock_location l ON l.id=q.location_id
		WHERE l.usage='internal' AND l.name NOT LIKE '%Reject%' AND q.product_id=?`, product).Scan(&f.OnHand)
	var po, mo, raw, out float64
	x.QueryRow(`SELECT IFNULL(SUM(MAX(l.product_qty-IFNULL(l.qty_received,0),0)),0) FROM purchase_order_line l JOIN purchase_order o ON o.id=l.order_id
		WHERE l.product_id=? AND o.state IN ('draft','sent','to approve','purchase')`, product).Scan(&po)
	x.QueryRow(`SELECT IFNULL(SUM(product_qty),0) FROM mrp_production WHERE product_id=? AND state IN ('draft','confirmed','progress','to_close')`, product).Scan(&mo)
	x.QueryRow(`SELECT IFNULL(SUM(MAX(s.product_uom_qty-IFNULL(s.quantity,0),0)),0) FROM stock_move s JOIN mrp_production m ON m.id=s.raw_production_id
		WHERE s.product_id=? AND s.state NOT IN ('done','cancel') AND m.state IN ('confirmed','progress','to_close')`, product).Scan(&raw)
	x.QueryRow(`SELECT IFNULL(SUM(s.product_uom_qty),0) FROM stock_move s JOIN stock_location d ON d.id=s.location_dest_id
		WHERE s.product_id=? AND s.state NOT IN ('done','cancel') AND d.usage='customer'`, product).Scan(&out)
	f.Incoming, f.Demand = po+mo, raw+out
	return f
}

type opRow struct {
	ID         int64   `json:"id"`
	Name       string  `json:"name"`
	ProductID  int64   `json:"product_id"`
	Product    string  `json:"product"`
	Code       string  `json:"default_code"`
	LocationID int64   `json:"location_id"`
	Location   string  `json:"location"`
	Warehouse  string  `json:"warehouse"`
	Route      string  `json:"route"`
	SupplierID int64   `json:"supplier_id"`
	Supplier   string  `json:"supplier"`
	Min        float64 `json:"product_min_qty"`
	Max        float64 `json:"product_max_qty"`
	Multiple   float64 `json:"qty_multiple"`
	Trigger    string  `json:"trigger"`
	Snoozed    string  `json:"snoozed_until,omitempty"`
	Manual     float64 `json:"qty_to_order_manual"`
	OnHand     float64 `json:"qty_on_hand"`
	Incoming   float64 `json:"qty_incoming"`
	Demand     float64 `json:"qty_demand"`
	Forecast   float64 `json:"qty_forecast"`
	ToOrder    float64 `json:"qty_to_order"`
	Suggested  float64 `json:"qty_suggested"`
	Uom        string  `json:"uom"`
	VendorMin  float64 `json:"vendor_min_qty"`
	Price      float64 `json:"price"`
	LeadDays   int64   `json:"lead_days"`
	HasBom     bool    `json:"has_bom"`
}

// supplierFor: the rule's vendor price list line, else the first one of the product.
func supplierFor(x execer, product, partner int64) (int64, string, float64, float64, int64) {
	var id int64
	var name string
	var minQty, price float64
	var delay int64
	q := `SELECT s.partner_id, p.name, IFNULL(s.min_qty,0), IFNULL(s.price,0), IFNULL(s.delay,0) FROM product_supplierinfo s JOIN res_partner p ON p.id=s.partner_id
		WHERE s.product_tmpl_id=?`
	if partner > 0 {
		if x.QueryRow(q+" AND s.partner_id=? ORDER BY s.sequence, s.id LIMIT 1", product, partner).Scan(&id, &name, &minQty, &price, &delay) == nil {
			return id, name, minQty, price, delay
		}
	}
	x.QueryRow(q+" ORDER BY s.sequence, s.id LIMIT 1", product).Scan(&id, &name, &minQty, &price, &delay)
	return id, name, minQty, price, delay
}

func suggestedQty(r *opRow) float64 {
	if r.Forecast >= r.Min && !(r.Min == 0 && r.Max == 0 && r.Forecast < 0) {
		return 0
	}
	need := math.Max(r.Max, r.Min) - r.Forecast
	if r.Min == 0 && r.Max == 0 {
		need = -r.Forecast // manual rule created for a negative forecast: cover the shortage
	}
	if need <= 0 {
		return 0
	}
	if r.Multiple > 0 {
		need = math.Ceil(need/r.Multiple-1e-9) * r.Multiple
	}
	if r.Route == "buy" && r.VendorMin > need {
		need = r.VendorMin
	}
	return math.Round(need*1000) / 1000
}

func loadOrderpoints(x execer, where string, args ...any) []*opRow {
	rows, err := db.Query(`SELECT o.id, IFNULL(o.name,''), o.product_id, p.name, IFNULL(p.default_code,''), o.location_id, IFNULL(l.name,''), IFNULL(w.name,''),
			IFNULL(o.route,'buy'), IFNULL(o.supplier_id,0), IFNULL(o.product_min_qty,0), IFNULL(o.product_max_qty,0), IFNULL(o.qty_multiple,1),
			IFNULL(o.trigger,'manual'), IFNULL(o.snoozed_until,''), IFNULL(o.qty_to_order_manual,0), IFNULL(u.name,''),
			EXISTS(SELECT 1 FROM mrp_bom b WHERE b.product_tmpl_id=o.product_id)
		FROM stock_warehouse_orderpoint o JOIN product_template p ON p.id=o.product_id LEFT JOIN stock_location l ON l.id=o.location_id
		LEFT JOIN stock_warehouse w ON w.id=o.warehouse_id LEFT JOIN uom_uom u ON u.id=p.uom_id
		WHERE IFNULL(o.active,1)=1 AND `+where+` ORDER BY p.name, o.id`, args...)
	if err != nil {
		return nil
	}
	var out []*opRow
	for rows.Next() {
		r := &opRow{}
		rows.Scan(&r.ID, &r.Name, &r.ProductID, &r.Product, &r.Code, &r.LocationID, &r.Location, &r.Warehouse, &r.Route, &r.SupplierID,
			&r.Min, &r.Max, &r.Multiple, &r.Trigger, &r.Snoozed, &r.Manual, &r.Uom, &r.HasBom)
		out = append(out, r)
	}
	rows.Close()
	for _, r := range out {
		f := productForecast(x, r.ProductID)
		r.OnHand, r.Incoming, r.Demand, r.Forecast = f.OnHand, f.Incoming, f.Demand, f.value()
		if r.Route == "buy" {
			var sid int64
			sid, r.Supplier, r.VendorMin, r.Price, r.LeadDays = supplierFor(x, r.ProductID, r.SupplierID)
			if r.SupplierID == 0 {
				r.SupplierID = sid
			}
		}
		r.Suggested = suggestedQty(r)
		r.ToOrder = r.Suggested
		if r.Manual > 0 {
			r.ToOrder = r.Manual
		}
	}
	return out
}

func computeOrderpoint(row map[string]any) {
	if rs := loadOrderpoints(db, "o.id=?", row["id"]); len(rs) == 1 {
		row["qty_on_hand"], row["qty_forecast"], row["qty_to_order"] = rs[0].OnHand, rs[0].Forecast, rs[0].ToOrder
	}
}

// ensureManualOrderpoints: a manual rule for every storable product with a negative forecast and
// no rule yet (bought products to their receipt location, manufactured ones to finished goods).
func ensureManualOrderpoints() {
	rows, err := db.Query(`SELECT id, IFNULL(purchase_ok,0), EXISTS(SELECT 1 FROM mrp_bom b WHERE b.product_tmpl_id=p.id), IFNULL(categ_id,0) FROM product_template p
		WHERE IFNULL(is_storable,0)=1 AND IFNULL(active,1)=1 AND NOT EXISTS(SELECT 1 FROM stock_warehouse_orderpoint o WHERE o.product_id=p.id AND IFNULL(o.active,1)=1)`)
	if err != nil {
		return
	}
	type cand struct {
		id, categ int64
		buy, bom  bool
	}
	var cs []cand
	for rows.Next() {
		var c cand
		rows.Scan(&c.id, &c.buy, &c.bom, &c.categ)
		cs = append(cs, c)
	}
	rows.Close()
	for _, c := range cs {
		if productForecast(db, c.id).value() >= 0 || (!c.buy && !c.bom) {
			continue
		}
		route, loc := "buy", int64(7) // WHRM/Stock
		if c.bom {
			route, loc = "manufacture", 13 // WHFG/Stock
			if c.categ == 5 {
				loc = 22 // work in progress stays in production
			}
		} else if c.categ == 13 {
			loc = 10 // WHPM/Stock for packaging
		}
		var wh sql.NullInt64
		db.QueryRow("SELECT warehouse_id FROM stock_location WHERE id=?", loc).Scan(&wh)
		db.Exec(`INSERT INTO stock_warehouse_orderpoint(name,product_id,location_id,warehouse_id,route,product_min_qty,product_max_qty,qty_multiple,trigger,active)
			VALUES(?,?,?,?,?,0,0,1,'manual',1)`, nextName(db, "stock_warehouse_orderpoint", "OP/", 5, ""), c.id, loc, wh, route)
	}
}

// receiptTypeFor: the incoming operation type delivering into the rule's warehouse.
func receiptTypeFor(x execer, loc int64) int64 {
	var t int64
	if x.QueryRow(`SELECT t.id FROM stock_picking_type t JOIN stock_location l ON l.warehouse_id=t.warehouse_id WHERE t.code='incoming' AND l.id=? ORDER BY t.id LIMIT 1`, loc).Scan(&t) != nil {
		t = defaultReceiptTypeWHRM
	}
	return t
}

// orderpointOrder orders qty (−1 = the rule's quantity to order) and returns what was created.
func orderpointOrder(tx *sql.Tx, id int64, qty float64) (map[string]any, error) {
	rs := loadOrderpoints(tx, "o.id=?", id)
	if len(rs) == 0 {
		return nil, errors.New("replenishment rule not found")
	}
	r := rs[0]
	if qty < 0 {
		qty = r.ToOrder
	}
	if qty <= 0 {
		return nil, fmt.Errorf("nothing to order for %s", r.Product)
	}
	res, err := procure(tx, procureReq{ProductID: r.ProductID, Product: r.Product, Route: r.Route, SupplierID: r.SupplierID, LocationID: r.LocationID,
		Qty: qty, Price: r.Price, LeadDays: r.LeadDays, Origin: r.Name})
	if err != nil {
		return nil, err
	}
	tx.Exec("UPDATE stock_warehouse_orderpoint SET qty_to_order_manual=0 WHERE id=?", id)
	return res, nil
}

// procureReq is one replenishment: a purchase (RFQ line) or a manufacturing order.
type procureReq struct {
	ProductID, SupplierID, LocationID, LeadDays int64
	Product, Route, Origin                      string
	Qty, Price                                  float64
	Date                                        time.Time // planned date; zero = now (+ lead time for purchases)
	MergeFrom, MergeTo                          string    // when set, only a draft RFQ planned in [from, to) is reused
}

// procure creates the document: on "manufacture" an MO from the product's BoM, confirmed; on "buy"
// a line added to the vendor's draft RFQ for the receipt type of the location (created if none).
func procure(tx *sql.Tx, r procureReq) (map[string]any, error) {
	switch r.Route {
	case "manufacture":
		bom, ok := bomFor(tx, r.ProductID)
		if !ok {
			return nil, fmt.Errorf("no Bill of Materials found for %s", r.Product)
		}
		var typ, src, dst sql.NullInt64
		tx.QueryRow("SELECT b.picking_type_id, t.default_location_src_id, t.default_location_dest_id FROM mrp_bom b LEFT JOIN stock_picking_type t ON t.id=b.picking_type_id WHERE b.id=?", bom).Scan(&typ, &src, &dst)
		t, _ := loadType(tx, typ.Int64)
		name := nextName(tx, "mrp_production", t.prefix, 5, "")
		start := now()
		if !r.Date.IsZero() && r.Date.After(time.Now()) {
			start = r.Date.Format(tsLayout)
		}
		mo, err := insertRow(tx, findModel("mrp.production"), map[string]any{
			"priority": "0", "name": name, "date_start": start, "product_id": r.ProductID, "product_qty": r.Qty, "product_uom_id": productUom(tx, r.ProductID),
			"bom_id": bom, "picking_type_id": typ.Int64, "location_src_id": src.Int64, "location_dest_id": dst.Int64, "origin": r.Origin,
			"user_id": adminUser, "state": "draft", "create_date": now(),
		})
		if err != nil {
			return nil, err
		}
		if err := moConfirm(tx, mo, "draft"); err != nil {
			return nil, err
		}
		return map[string]any{"model": "mrp.production", "id": mo, "name": name}, nil
	}
	if r.SupplierID == 0 {
		return nil, fmt.Errorf("no vendor for %s: add one on the product or the rule", r.Product)
	}
	typ := receiptTypeFor(tx, r.LocationID)
	lead := r.LeadDays
	if lead <= 0 {
		lead = 1
	}
	planned := time.Now().AddDate(0, 0, int(lead))
	if !r.Date.IsZero() && r.Date.After(planned) {
		planned = r.Date
	}
	var po int64
	var poName string
	find := "SELECT id, name FROM purchase_order WHERE partner_id=? AND picking_type_id=? AND state='draft'"
	args := []any{r.SupplierID, typ}
	if r.MergeFrom != "" {
		find += " AND date_planned>=? AND date_planned<?"
		args = append(args, r.MergeFrom, r.MergeTo)
	}
	if tx.QueryRow(find+" ORDER BY id DESC LIMIT 1", args...).Scan(&po, &poName) != nil {
		poName = nextName(tx, "purchase_order", "PO-", 3, "/HERBATECH/%M/%Y")
		res2, err := tx.Exec(`INSERT INTO purchase_order(priority,name,partner_id,date_order,date_planned,picking_type_id,user_id,origin,amount_untaxed,amount_tax,amount_total,state,invoice_status)
			VALUES('0',?,?,?,?,?,?,?,0,0,0,'draft','no')`, poName, r.SupplierID, now(), planned.Format(tsLayout), typ, adminUser, r.Origin)
		if err != nil {
			return nil, err
		}
		po, _ = res2.LastInsertId()
	} else {
		tx.Exec("UPDATE purchase_order SET origin=CASE WHEN IFNULL(origin,'')='' THEN ? WHEN origin LIKE ? THEN origin ELSE origin||', '||? END WHERE id=?", r.Origin, "%"+r.Origin+"%", r.Origin, po)
	}
	price := r.Price
	var tax sql.NullInt64
	var std float64
	tx.QueryRow("SELECT supplier_taxes_id, IFNULL(standard_price,0) FROM product_template WHERE id=?", r.ProductID).Scan(&tax, &std)
	if price == 0 {
		price = std
	}
	var lineID int64
	var have float64
	if tx.QueryRow("SELECT id, product_qty FROM purchase_order_line WHERE order_id=? AND product_id=? LIMIT 1", po, r.ProductID).Scan(&lineID, &have) == nil {
		u, t := lineAmounts(have+r.Qty, price, tax.Int64)
		tx.Exec("UPDATE purchase_order_line SET product_qty=?, price_subtotal=?, price_tax=? WHERE id=?", have+r.Qty, u, t, lineID)
	} else {
		u, t := lineAmounts(r.Qty, price, tax.Int64)
		if _, err := tx.Exec(`INSERT INTO purchase_order_line(order_id,product_id,name,product_qty,qty_received,qty_invoiced,product_uom_id,price_unit,tax_id,price_subtotal,price_tax)
			VALUES(?,?,?,?,0,0,?,?,?,?,?)`, po, r.ProductID, r.Product, r.Qty, productUom(tx, r.ProductID), price, tax, u, t); err != nil {
			return nil, err
		}
	}
	tx.Exec(`UPDATE purchase_order SET amount_untaxed=(SELECT IFNULL(SUM(price_subtotal),0) FROM purchase_order_line WHERE order_id=?),
		amount_tax=(SELECT IFNULL(SUM(price_tax),0) FROM purchase_order_line WHERE order_id=?) WHERE id=?`, po, po, po)
	tx.Exec("UPDATE purchase_order SET amount_total=amount_untaxed+amount_tax WHERE id=?", po)
	return map[string]any{"model": "purchase.order", "id": po, "name": poName}, nil
}

// runScheduler orders every automated, not snoozed rule below its minimum, then the automated
// Master Production Schedule lines (see mps.go).
func runScheduler(tx *sql.Tx) ([]map[string]any, error) {
	today := time.Now().Format(dayLayout)
	var done []map[string]any
	for _, r := range loadOrderpoints(tx, "o.trigger='auto' AND (IFNULL(o.snoozed_until,'')='' OR o.snoozed_until<?)", today) {
		if r.ToOrder <= 0 {
			continue
		}
		res, err := orderpointOrder(tx, r.ID, -1)
		if err != nil {
			return done, err
		}
		res["rule"] = r.Name
		done = append(done, res)
	}
	mps, err := mpsAutoReplenish(tx)
	return append(done, mps...), err
}

// ---- HTTP ----

func replenishmentRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/replenishment", auth(guard("stock.warehouse.orderpoint", "read", replenishmentList)))
	mux.HandleFunc("POST /api/replenishment/order", auth(guard("stock.warehouse.orderpoint", "write", replenishmentOrder)))
	mux.HandleFunc("POST /api/replenishment/scheduler", auth(guard("stock.warehouse.orderpoint", "write", replenishmentScheduler)))
	mux.HandleFunc("POST /api/replenishment/{id}/snooze", auth(guard("stock.warehouse.orderpoint", "write", replenishmentSnooze)))
}

func replenishmentList(w http.ResponseWriter, r *http.Request) {
	if envOf(r).has(gStockAdmin) {
		ensureManualOrderpoints()
	}
	rows := loadOrderpoints(db, "1=1")
	if rows == nil {
		rows = []*opRow{}
	}
	type vendor struct {
		ID      int64  `json:"id"`
		Name    string `json:"name"`
		Product int64  `json:"product_id"`
	}
	vendors := []vendor{}
	if vr, err := db.Query("SELECT s.partner_id, p.name, s.product_tmpl_id FROM product_supplierinfo s JOIN res_partner p ON p.id=s.partner_id ORDER BY s.sequence, s.id"); err == nil {
		for vr.Next() {
			var v vendor
			vr.Scan(&v.ID, &v.Name, &v.Product)
			vendors = append(vendors, v)
		}
		vr.Close()
	}
	jsonOut(w, 200, map[string]any{"rows": rows, "vendors": vendors, "today": time.Now().Format(dayLayout)})
}

func replenishmentOrder(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs []int64 `json:"ids"`
	}
	json.NewDecoder(r.Body).Decode(&body)
	md := findModel("stock.warehouse.orderpoint")
	for _, id := range body.IDs {
		if deny(w, envOf(r).check(md, id, "write")) {
			return
		}
	}
	tx, err := db.Begin()
	if err != nil {
		jsonOut(w, 500, map[string]string{"error": err.Error()})
		return
	}
	defer tx.Rollback()
	txActor.Store(tx, envOf(r).Name)
	created := []map[string]any{}
	for _, id := range body.IDs {
		res, err := orderpointOrder(tx, id, -1)
		if err != nil {
			jsonOut(w, 400, map[string]string{"error": err.Error()})
			return
		}
		created = append(created, res)
	}
	if err := tx.Commit(); err != nil {
		jsonOut(w, 500, map[string]string{"error": err.Error()})
		return
	}
	jsonOut(w, 200, map[string]any{"created": created})
}

func replenishmentScheduler(w http.ResponseWriter, r *http.Request) {
	tx, err := db.Begin()
	if err != nil {
		jsonOut(w, 500, map[string]string{"error": err.Error()})
		return
	}
	defer tx.Rollback()
	txActor.Store(tx, envOf(r).Name)
	done, err := runScheduler(tx)
	if err != nil {
		jsonOut(w, 400, map[string]string{"error": err.Error()})
		return
	}
	tx.Commit()
	if done == nil {
		done = []map[string]any{}
	}
	jsonOut(w, 200, map[string]any{"created": done})
}

func replenishmentSnooze(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if deny(w, envOf(r).check(findModel("stock.warehouse.orderpoint"), id, "write")) {
		return
	}
	var body struct {
		Days  int    `json:"days"`
		Until string `json:"until"`
	}
	json.NewDecoder(r.Body).Decode(&body)
	until := body.Until
	if body.Days > 0 {
		until = time.Now().AddDate(0, 0, body.Days).Format(dayLayout)
	}
	var v any = until
	if until == "" {
		v = nil // unsnooze
	}
	db.Exec("UPDATE stock_warehouse_orderpoint SET snoozed_until=? WHERE id=?", v, id)
	jsonOut(w, 200, map[string]any{"ok": true, "snoozed_until": until})
}

func seedReplenishment(tx *sql.Tx) {
	q := func(s string, a ...any) {
		if _, err := tx.Exec(s, a...); err != nil {
			panic(fmt.Sprintf("seed replenishment: %v\n%s", err, s))
		}
	}
	q(`INSERT INTO res_partner(id,company_type,name,email,phone,city,country,vat,l10n_id_pkp) VALUES (6,'company','PT Kemasan Prima Plastindo','sales@kemasanprima.example','021-555-0177','Tangerang','Indonesia','',1)`)
	q(`INSERT INTO product_supplierinfo(partner_id,product_tmpl_id,product_code,min_qty,price,delay,sequence) VALUES
		(5,4,'SMI-FC25',50,95000,7,10),(4,5,'TRN-GP50',100,17000,3,10),(6,6,'KPP-SCH30',10000,250,14,10),(6,7,'KPP-DUS-VAB',1000,1800,10,10)`)
	q(`INSERT INTO stock_warehouse_orderpoint(name,product_id,location_id,warehouse_id,route,supplier_id,product_min_qty,product_max_qty,qty_multiple,trigger,active) VALUES
		('OP/00001',4,7,2,'buy',5,800,1500,25,'manual',1),
		('OP/00002',5,7,2,'buy',4,300,600,10,'manual',1),
		('OP/00003',6,10,3,'buy',6,20000,60000,5000,'manual',1),
		('OP/00004',7,10,3,'buy',6,6000,12000,500,'auto',1),
		('OP/00005',1,13,4,'manufacture',NULL,500,1500,100,'manual',1)`)
}
