package main

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"
)

// Chatter (mail.message) and smart buttons, mirroring Odoo's form side panel.

var singular = map[string]string{
	"res.partner": "Contact", "product.template": "Product", "sale.order": "Sales Order",
	"purchase.order": "Purchase Order", "stock.picking": "Transfer", "stock.lot": "Lot/Batch",
	"mrp.bom": "Bill of Materials", "mrp.production": "Manufacturing Order",
	"quality.check": "Quality Check", "quality.alert": "Quality Alert", "quality.point": "Control Point",
	"account.move": "Journal Entry", "account.payment": "Payment", "stock.scrap": "Scrap Order", "crm.lead": "Opportunity",
}

func init() {
	Models = append(Models, Model{
		Name: "mail.message", Label: "Messages", NameField: "body",
		Fields: []Field{
			{Name: "res_model", Label: "Model", Type: "char"},
			{Name: "res_id", Label: "Record", Type: "int"},
			{Name: "author", Label: "Author", Type: "char"},
			{Name: "body", Label: "Body", Type: "text"},
			{Name: "kind", Label: "Type", Type: "select", Options: opts("message", "Message", "note", "Note", "tracking", "Tracking", "activity", "Activity Done")},
			{Name: "old_value", Label: "Old", Type: "char"},
			{Name: "new_value", Label: "New", Type: "char"},
			{Name: "date", Label: "Date", Type: "char"},
		},
	})
}

// logMessage posts as OdooBot (scheduled/automatic postings); logMessageAs as the acting user.
func logMessage(x execer, model string, id int64, kind, body, oldV, newV string) {
	logMessageAs(x, "OdooBot", model, id, kind, body, oldV, newV)
}

func logMessageAs(x execer, author, model string, id int64, kind, body, oldV, newV string) {
	if author == "" {
		author = "OdooBot"
	}
	x.Exec(`INSERT INTO mail_message(res_model,res_id,author,body,kind,old_value,new_value,date) VALUES(?,?,?,?,?,?,?,?)`,
		model, id, author, body, kind, oldV, newV, time.Now().Format(time.RFC3339))
}

func logCreated(md *Model, id int64, author string) {
	name := singular[md.Name]
	if name == "" {
		name = "Record"
	}
	logMessageAs(db, author, md.Name, id, "tracking", name+" created", "", "")
}

func stateLabel(md *Model, v string) string {
	if f := findField(md, md.StateField); f != nil {
		for _, o := range f.Options {
			if o.Value == v {
				return o.Label
			}
		}
	}
	return v
}

func chatterList(w http.ResponseWriter, r *http.Request) {
	rows, err := db.Query(`SELECT * FROM mail_message WHERE res_model=? AND res_id=? ORDER BY id DESC`, r.PathValue("model"), r.PathValue("id"))
	if err != nil {
		jsonOut(w, 500, map[string]string{"error": err.Error()})
		return
	}
	defer rows.Close()
	jsonOut(w, 200, scanRows(rows))
}

func chatterPost(w http.ResponseWriter, r *http.Request) {
	var in struct{ Body, Kind string }
	json.NewDecoder(r.Body).Decode(&in)
	if in.Body == "" {
		jsonOut(w, 400, map[string]string{"error": "empty message"})
		return
	}
	if in.Kind != "note" {
		in.Kind = "message"
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	logMessageAs(db, envOf(r).Name, r.PathValue("model"), id, in.Kind, in.Body, "", "")
	jsonOut(w, 201, map[string]bool{"ok": true})
}

type smart struct {
	Label  string `json:"label"`
	Icon   string `json:"icon"`
	Count  int    `json:"count"`
	Model  string `json:"model"`
	Filter string `json:"filter"`
}

// smartButtons returns the stat buttons shown above a form, like Odoo's oe_stat_button.
func smartButtons(w http.ResponseWriter, r *http.Request) {
	model, id := r.PathValue("model"), r.PathValue("id")
	md := findModel(model)
	out := []smart{}
	if md == nil {
		jsonOut(w, 200, out)
		return
	}
	var name string
	db.QueryRow("SELECT "+md.NameField+" FROM "+table(model)+" WHERE id=?", id).Scan(&name)
	count := func(q string, args ...any) int {
		var n int
		db.QueryRow(q, args...).Scan(&n)
		return n
	}
	switch model {
	case "sale.order":
		out = append(out, smart{"Delivery", "🚚", count("SELECT COUNT(*) FROM stock_picking WHERE origin=?", name), "stock.picking", "origin=" + name})
		out = append(out, smart{"Invoices", "✎", count("SELECT COUNT(*) FROM account_move WHERE invoice_origin=?", name), "account.move", "invoice_origin=" + name})
	case "purchase.order":
		out = append(out, smart{"Receipt", "🚚", count("SELECT COUNT(*) FROM stock_picking WHERE origin=?", name), "stock.picking", "origin=" + name})
		out = append(out, smart{"Vendor Bills", "✎", count("SELECT COUNT(*) FROM account_move WHERE invoice_origin=?", name), "account.move", "invoice_origin=" + name})
	case "mrp.production":
		out = append(out, smart{"Scraps", "🗑", count("SELECT COUNT(*) FROM stock_scrap WHERE production_id=?", id), "stock.scrap", "production_id=" + id})
		out = append(out, smart{"Quality Checks", "✔", count("SELECT COUNT(*) FROM quality_check WHERE production_id=?", id), "quality.check", "production_id=" + id})
	case "stock.picking":
		out = append(out, smart{"Quality Checks", "✔", count("SELECT COUNT(*) FROM quality_check WHERE picking_id=?", id), "quality.check", "picking_id=" + id})
	case "stock.lot":
		out = append(out, smart{"Quality Checks", "✔", count("SELECT COUNT(*) FROM quality_check WHERE lot_name=?", name), "quality.check", "lot_name=" + name})
	case "account.move":
		out = append(out, smart{"Payments", "💵", count("SELECT COUNT(*) FROM account_payment WHERE invoice_id=?", id), "account.payment", "invoice_id=" + id})
	case "account.payment":
		var inv string
		db.QueryRow("SELECT IFNULL(invoice_id,'') FROM account_payment WHERE id=?", id).Scan(&inv)
		if inv != "" {
			out = append(out, smart{"Invoice", "✎", 1, "account.move", "id=" + inv})
		}
	case "crm.lead":
		out = append(out, smart{"Quotations", "✎", count("SELECT COUNT(*) FROM sale_order WHERE opportunity_id=? AND state IN ('draft','sent')", id), "sale.order", "opportunity_id=" + id},
			smart{"Orders", "📈", count("SELECT COUNT(*) FROM sale_order WHERE opportunity_id=? AND state='sale'", id), "sale.order", "opportunity_id=" + id})
	case "res.partner":
		out = append(out, smart{"Sales", "📈", count("SELECT COUNT(*) FROM sale_order WHERE partner_id=?", id), "sale.order", "partner_id=" + id},
			smart{"Purchases", "💳", count("SELECT COUNT(*) FROM purchase_order WHERE partner_id=?", id), "purchase.order", "partner_id=" + id})
	case "product.template":
		var onhand float64
		db.QueryRow("SELECT IFNULL(SUM(q.quantity),0) FROM stock_quant q JOIN stock_location l ON l.id=q.location_id WHERE l.usage='internal' AND q.product_id=?", id).Scan(&onhand)
		out = append(out, smart{"On Hand", "▦", int(onhand), "stock.quant", "product_id=" + id},
			smart{"Bill of Materials", "⚗", count("SELECT COUNT(*) FROM mrp_bom WHERE product_tmpl_id=?", id), "mrp.bom", "product_tmpl_id=" + id})
	}
	jsonOut(w, 200, out)
}
