package main

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"
)

// Accounting: chart of accounts, journals, invoices/bills, journal items, payments and reports.
// Field names and labels mirror the live instance (account.move / account.payment views).

const (
	accReceivable  = "11210010" // Piutang Usaha
	accPayable     = "21100010" // Utang Usaha
	accTaxSale     = "21221020" // PPN Keluaran
	accTaxPurchase = "21221010" // PPN Masukan
	accOutReceipts = "11120002" // Outstanding Receipts
	accOutPayments = "11120003" // Outstanding Payments
	journalSale    = 1          // INV
	journalBill    = 2          // BILL
	journalBank    = 6          // BSI
)

var moveTypes = []string{"entry", "Journal Entry", "out_invoice", "Customer Invoice", "out_refund", "Customer Credit Note",
	"in_invoice", "Vendor Bill", "in_refund", "Vendor Credit Note"}

var accountTypes = []string{"asset_receivable", "Receivable", "asset_cash", "Bank and Cash", "asset_current", "Current Assets",
	"asset_non_current", "Non-current Assets", "asset_prepayments", "Prepayments", "asset_fixed", "Fixed Assets",
	"liability_payable", "Payable", "liability_credit_card", "Credit Card", "liability_current", "Current Liabilities",
	"liability_non_current", "Non-current Liabilities", "equity", "Equity", "equity_unaffected", "Current Year Earnings",
	"income", "Income", "income_other", "Other Income", "expense", "Expenses", "expense_other", "Other Expenses",
	"expense_depreciation", "Depreciation", "expense_direct_cost", "Cost of Revenue", "off_balance", "Off-Balance Sheet"}

var accountingModels = []Model{
	{Name: "account.account", Label: "Chart of Accounts", NameField: "display",
		Fields: []Field{
			ch("code", "Code").Req().L(), ch("name", "Account Name").Req().L(), ch("display", "Display").R(),
			sel("account_type", "Type", accountTypes...).Req().L(),
			bo("reconcile", "Allow Reconciliation").L(),
			fl("current_balance", "Balance").L().C(),
		}},
	{Name: "account.journal", Label: "Journals", NameField: "name",
		Fields: []Field{
			ch("name", "Journal Name").Req().L(),
			sel("type", "Type", "sale", "Sales", "purchase", "Purchase", "cash", "Cash", "bank", "Bank", "general", "Miscellaneous", "credit", "Credit Card").Req().L(),
			ch("code", "Short Code").Req().L(),
			m2o("default_account_id", "Default Account", "account.account").L(),
			ch("seq_prefix", "Sequence Prefix"), it("seq_pad", "Sequence Padding"),
		}},
	{
		Name: "account.move", Label: "Journal Entries", NameField: "name",
		StateField: "state", Steps: []string{"draft", "posted"}, LockStates: []string{"posted", "cancel"},
		Buttons: []Button{
			btn("post", "Confirm", true, "draft"),
			{Name: "pay", Label: "Pay", States: []string{"posted"}, Primary: true, If: "can_pay=1"},
			{Name: "reverse", Label: "Credit Note", States: []string{"posted"}, If: "can_reverse=1"},
			btn("draft", "Reset to Draft", false, "posted", "cancel"),
			btn("cancel", "Cancel", false, "draft"),
		},
		Fields: []Field{
			sel("move_type", "Type", moveTypes...).LO().Def("entry"),
			ch("name", "Number").L().R(),
			m2o("partner_id", "Partner", "res.partner").L(),
			sel("x_studio_invoice_type", "Invoice Type", "INV", "INV", "INV-2", "INV-2").When("move_type!=entry"),
			ch("x_studio_nomor_do", "Nomor DO").When("move_type!=entry"), ch("x_studio_invoice_no", "Nomor Invoice").When("move_type!=entry"),
			da("x_studio_tanggal_pengajuan", "Masa Jurnal"),
			ch("ref", "Reference"),
			da("invoice_date", "Invoice/Bill Date").L().Rt().When("move_type!=entry"),
			da("date", "Accounting Date").Rt(),
			ch("payment_reference", "Payment Reference").Rt().When("move_type!=entry"),
			da("invoice_date_due", "Due Date").L().Rt().When("move_type!=entry"),
			m2o("invoice_payment_term_id", "Payment Terms", "account.payment.term").Rt().When("move_type!=entry"),
			m2o("journal_id", "Journal", "account.journal").Req().Rt(),
			da("x_studio_delivery_date", "Delivery Date").Rt().When("move_type!=entry"),
			fl("amount_untaxed", "Tax Excluded").L().R(),
			fl("amount_tax", "Tax").R(),
			fl("amount_total", "Total").L().R(),
			fl("amount_residual", "Amount Due").L().R().LO(),
			sel("state", "Status", "draft", "Draft", "posted", "Posted", "cancel", "Cancelled").R(),
			sel("payment_state", "Payment Status", "not_paid", "Not Paid", "in_payment", "In Payment", "paid", "Paid", "partial", "Partially Paid", "reversed", "Reversed").L().R().W("badge").LO(),
			bo("can_pay", "Can Pay").C().LO(), bo("can_reverse", "Can Reverse").C().LO(),
			o2m("invoice_line_ids", "Invoice Lines", "account.invoice.line", "move_id").P("Invoice Lines").When("move_type!=entry").
				Cols("product_id", "name", "account_id", "quantity", "product_uom_id", "price_unit", "tax_id", "price_subtotal"),
			tx("narration", "Terms and Conditions").P("Invoice Lines").When("move_type!=entry"),
			o2m("entry_line_ids", "Journal Items", "account.move.line", "move_id").P("Journal Items").When("move_type=entry").
				Cols("account_id", "partner_id", "name", "debit", "credit"),
			o2m("line_ids", "Journal Items", "account.move.line", "move_id").R().P("Journal Items").When("move_type!=entry").
				Cols("account_id", "partner_id", "name", "debit", "credit"),
			ch("invoice_origin", "Source Document").P("Other Info"),
			m2o("invoice_user_id", "Salesperson", "res.users").P("Other Info"),
			m2o("team_id", "Sales Team", "crm.team").P("Other Info"),
			ch("x_studio_keterangan", "Keterangan").P("Other Info"),
			sel("l10n_id_kode_transaksi", "Kode Transaksi",
				"01", "01 To the Parties that is not VAT Collector (Regular Customers)", "02", "02 To the Treasurer",
				"03", "03 To other VAT Collectors other than the Treasurer", "04", "04 Other Value of VAT Imposition Base",
				"05", "05 Specified Amount (Article 9A Paragraph (1) VAT Law)", "06", "06 to individuals holding foreign passports",
				"07", "07 Deliveries that the VAT is not Collected", "08", "08 Deliveries that the VAT is Exempted",
				"09", "09 Deliveries of Assets (Article 16D of VAT Law)", "10", "10 Other deliveries").P("Other Info"),
			ch("x_nomor_faktur_pajak", "Nomor Faktur Pajak").P("Other Info"),
			m2o("reversed_entry_id", "Reversal of", "account.move").R().P("Other Info"),
		},
	},
	{
		Name: "account.invoice.line", Label: "Invoice Lines", NameField: "name", Subtotal: []string{"quantity", "price_unit"},
		Fields: []Field{
			m2o("move_id", "Journal Entry", "account.move"),
			m2o("product_id", "Product", "product.template").L().Price("auto"),
			ch("name", "Label").L(),
			m2o("account_id", "Account", "account.account").L(),
			fl("quantity", "Quantity").L(),
			m2o("product_uom_id", "Unit", "uom.uom").L(),
			fl("price_unit", "Price").L(),
			m2o("tax_id", "Taxes", "account.tax").L(),
			fl("price_subtotal", "Amount").L().R(),
			fl("price_tax", "Tax").R(),
		},
	},
	{
		Name: "account.move.line", Label: "Journal Items", NameField: "name",
		StateField: "parent_state", LockStates: []string{"posted", "cancel"},
		Fields: []Field{
			da("date", "Date").L().R(),
			m2o("move_id", "Journal Entry", "account.move").L().R(),
			m2o("journal_id", "Journal", "account.journal").R(),
			m2o("account_id", "Account", "account.account").L().Req(),
			m2o("partner_id", "Partner", "res.partner").L(),
			ch("name", "Label").L(),
			fl("debit", "Debit").L(),
			fl("credit", "Credit").L(),
			sel("parent_state", "Status", "draft", "Draft", "posted", "Posted", "cancel", "Cancelled").R(),
		},
	},
	{
		Name: "account.payment", Label: "Payments", NameField: "name",
		StateField: "state", Steps: []string{"draft", "in_process", "paid"}, LockStates: []string{"in_process", "paid", "canceled"},
		Buttons: []Button{
			btn("confirm", "Confirm", true, "draft"),
			btn("validate", "Validate", true, "in_process"),
			btn("draft", "Reset to Draft", false, "in_process", "canceled"),
			btn("cancel", "Cancel", false, "draft"),
		},
		Fields: []Field{
			da("date", "Date").Req().L().Rt(),
			ch("name", "Number").L().R(),
			m2o("journal_id", "Journal", "account.journal").Req().L().Rt(),
			sel("payment_type", "Payment Type", "outbound", "Send", "inbound", "Receive").Req(),
			sel("partner_type", "Partner Type", "customer", "Customer", "supplier", "Vendor").Req(),
			m2o("partner_id", "Customer/Vendor", "res.partner").Req().L(),
			fl("amount", "Amount").Req().L(),
			ch("memo", "Memo").Rt(),
			m2o("invoice_id", "Invoice/Bill", "account.move").Rt(),
			m2o("move_id", "Journal Entry", "account.move").R().Rt(),
			sel("state", "State", "draft", "Draft", "in_process", "In Process", "paid", "Paid", "canceled", "Canceled", "rejected", "Rejected").L().R(),
		},
	},
}

func init() {
	Models = append(Models, accountingModels...)
	actions["account.move"] = map[string]actionFn{
		"post": movePost, "pay": movePay, "reverse": moveReverse, "draft": moveDraft, "cancel": moveCancel,
	}
	actions["account.payment"] = map[string]actionFn{
		"confirm": paymentConfirm, "validate": paymentValidate, "draft": paymentDraft, "cancel": setState("account_payment", "canceled", "draft"),
	}
	actions["sale.order"]["invoice"] = saleCreateInvoice
	actions["purchase.order"]["bill"] = purchaseCreateBill
}

// openRecord is returned by actions that should send the user to another record (like an Odoo wizard result).
type openRecord struct {
	model string
	id    int64
}

func (o openRecord) Error() string { return "open " + o.model }

func accID(x execer, code string) int64 {
	var id int64
	x.QueryRow("SELECT id FROM account_account WHERE code=?", code).Scan(&id)
	return id
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

func isInbound(t string) bool  { return t == "out_invoice" || t == "in_refund" }  // partner owes us
func isCustomer(t string) bool { return t == "out_invoice" || t == "out_refund" } // sales side

func seedAccounting() {
	for i, l := range strings.Split(chartOfAccounts, "\n") {
		p := strings.Split(l, "|")
		db.Exec("INSERT INTO account_account(id,code,name,display,account_type,reconcile) VALUES(?,?,?,?,?,?)",
			i+1, p[0], p[1], p[0]+" "+p[1], p[2], map[bool]int{true: 1, false: 0}[p[3] == "R"])
	}
	for i, j := range journalSeed {
		var acc any
		if j.account != "" {
			acc = accID(db, j.account)
		}
		db.Exec("INSERT INTO account_journal(id,name,type,code,default_account_id,seq_prefix,seq_pad) VALUES(?,?,?,?,?,?,?)",
			i+1, j.name, j.typ, j.code, acc, j.prefix, j.pad)
	}
}

func journalSeq(x execer, journal int64, refund bool) (string, int) {
	var prefix string
	var pad int
	x.QueryRow("SELECT seq_prefix,seq_pad FROM account_journal WHERE id=?", journal).Scan(&prefix, &pad)
	if refund {
		prefix = "R" + prefix
	}
	return prefix, pad
}

// accountingDefaults is called from defaults() for the accounting models.
func accountingDefaults(md *Model, in map[string]any) {
	set := func(k string, v any) {
		if empty(in[k]) {
			in[k] = v
		}
	}
	switch md.Name {
	case "account.move":
		set("move_type", "entry")
		mt, _ := in["move_type"].(string)
		switch {
		case strings.HasPrefix(mt, "out_"):
			set("journal_id", journalSale)
			set("x_studio_invoice_type", "INV-2")
		case strings.HasPrefix(mt, "in_"):
			set("journal_id", journalBill)
		default:
			set("journal_id", 3)
		}
		in["name"] = "/"
		in["state"] = "draft"
		set("date", time.Now().Format("2006-01-02"))
		set("invoice_user_id", adminUser)
	case "account.payment":
		in["name"] = "/"
		in["state"] = "draft"
		set("journal_id", journalBank)
		set("date", time.Now().Format("2006-01-02"))
		set("payment_type", "inbound")
		set("partner_type", "customer")
	}
}

// fillLineAccounts gives invoice lines without an account their default account
// (storable goods on bills go to Interim Stock, see lineAccount).
func fillLineAccounts(moveID int64) {
	var mt string
	var journal int64
	db.QueryRow("SELECT move_type,journal_id FROM account_move WHERE id=?", moveID).Scan(&mt, &journal)
	rows, err := db.Query("SELECT id,IFNULL(product_id,0) FROM account_invoice_line WHERE move_id=? AND account_id IS NULL", moveID)
	if err != nil {
		return
	}
	type l struct{ id, product int64 }
	var ls []l
	for rows.Next() {
		var x l
		rows.Scan(&x.id, &x.product)
		ls = append(ls, x)
	}
	rows.Close()
	for _, x := range ls {
		db.Exec("UPDATE account_invoice_line SET account_id=? WHERE id=?", lineAccount(db, mt, journal, x.product), x.id)
	}
}

// lineAccount: storable goods on vendor bills/refunds are booked on Interim Stock (cleared by
// the receipt valuation); everything else uses the journal's default account.
func lineAccount(x execer, mt string, journal, product int64) int64 {
	if strings.HasPrefix(mt, "in_") && product > 0 && isValued(x, product) {
		// periodic: bills are booked straight on the category's stock account (as on the live instance)
		if companyValuation(x) == "periodic" {
			return productCosting(x, product).account
		}
		return accID(x, accInterim)
	}
	// otherwise the product category's income (sales) / expense (purchases) account
	col := "property_account_income_categ_id"
	if strings.HasPrefix(mt, "in_") {
		col = "property_account_expense_categ_id"
	}
	var cat sql.NullInt64
	if product > 0 {
		x.QueryRow("SELECT c."+col+" FROM product_template p JOIN product_category c ON c.id=p.categ_id WHERE p.id=?", product).Scan(&cat)
		if cat.Valid {
			return cat.Int64
		}
	}
	var acc sql.NullInt64
	x.QueryRow("SELECT default_account_id FROM account_journal WHERE id=?", journal).Scan(&acc)
	return acc.Int64
}

func computeAccounting(md *Model, row map[string]any) {
	switch md.Name {
	case "account.move":
		mt, _ := row["move_type"].(string)
		st, _ := row["state"].(string)
		ps, _ := row["payment_state"].(string)
		inv := mt != "entry"
		row["can_pay"] = b2i(inv && st == "posted" && ps != "paid" && ps != "in_payment" && num(row["amount_residual"]) > 0.005)
		row["can_reverse"] = b2i(st == "posted" && (mt == "out_invoice" || mt == "in_invoice"))
	case "account.account":
		var bal sql.NullFloat64
		db.QueryRow("SELECT SUM(debit-credit) FROM account_move_line WHERE account_id=? AND parent_state='posted'", row["id"]).Scan(&bal)
		row["current_balance"] = bal.Float64
	}
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

type jline struct {
	account       int64
	name          string
	debit, credit float64
}

// movePost validates an invoice/bill: assigns the number, dates and generates balanced journal items.
func movePost(tx *sql.Tx, id int64, state string) error {
	if state != "draft" {
		return notAllowed(state)
	}
	var mt, name, idate string
	var partner, journal, term sql.NullInt64
	tx.QueryRow("SELECT move_type,IFNULL(name,'/'),IFNULL(invoice_date,''),partner_id,journal_id,invoice_payment_term_id FROM account_move WHERE id=?", id).
		Scan(&mt, &name, &idate, &partner, &journal, &term)
	if mt == "entry" {
		return postEntry(tx, id, name, journal.Int64)
	}
	if !partner.Valid {
		return errors.New("the field 'Partner' is required, please complete it to validate the invoice")
	}
	rows, err := tx.Query(`SELECT IFNULL(l.name,''),IFNULL(l.account_id,0),l.quantity,l.price_unit,l.tax_id,IFNULL(t.amount,0),IFNULL(t.price_include,0)
		FROM account_invoice_line l LEFT JOIN account_tax t ON t.id=l.tax_id WHERE l.move_id=?`, id)
	if err != nil {
		return err
	}
	type il struct {
		name       string
		account    int64
		qty, price float64
		tax        sql.NullInt64
		rate       float64
		incl       int
	}
	var lines []il
	for rows.Next() {
		var l il
		rows.Scan(&l.name, &l.account, &l.qty, &l.price, &l.tax, &l.rate, &l.incl)
		lines = append(lines, l)
	}
	rows.Close()
	if len(lines) == 0 {
		return errors.New("you need to add a line before posting")
	}
	inbound := isInbound(mt)
	sale := isCustomer(mt)
	taxAcc := accID(tx, accTaxPurchase)
	partnerAcc := accID(tx, accPayable)
	if sale {
		taxAcc, partnerAcc = accID(tx, accTaxSale), accID(tx, accReceivable)
	}
	var jls []jline
	var untaxed, tax float64
	// sign: amounts on the income/expense side go opposite to the partner line
	side := func(amount float64, label string, acc int64) jline {
		if inbound {
			return jline{acc, label, 0, round2(amount)}
		}
		return jline{acc, label, round2(amount), 0}
	}
	for _, l := range lines {
		if l.account == 0 {
			return fmt.Errorf("line %q has no account", l.name)
		}
		sub := l.qty * l.price
		u, t := sub, 0.0
		if l.tax.Valid {
			if l.incl == 1 {
				u = sub / (1 + l.rate/100)
				t = sub - u
			} else {
				t = sub * l.rate / 100
			}
		}
		untaxed += u
		tax += t
		jls = append(jls, side(u, l.name, l.account))
	}
	if round2(tax) != 0 {
		var tname string
		tx.QueryRow("SELECT name FROM account_account WHERE id=?", taxAcc).Scan(&tname)
		jls = append(jls, side(tax, tname, taxAcc))
	}
	total := round2(untaxed) + round2(tax)
	if name == "/" || name == "" {
		prefix, pad := journalSeq(tx, journal.Int64, mt == "out_refund" || mt == "in_refund")
		if mt == "out_invoice" {
			var it string
			tx.QueryRow("SELECT IFNULL(x_studio_invoice_type,'INV-2') FROM account_move WHERE id=?", id).Scan(&it)
			prefix = it + "/%Y/%M/"
		}
		name = nextName(tx, "account_move", prefix, pad, "")
	}
	if idate == "" {
		idate = time.Now().Format("2006-01-02")
	}
	due := idate
	if term.Valid {
		var days int
		tx.QueryRow("SELECT days FROM account_payment_term WHERE id=?", term.Int64).Scan(&days)
		d, _ := time.Parse("2006-01-02", idate)
		due = d.AddDate(0, 0, days).Format("2006-01-02")
	}
	// partner line
	if inbound {
		jls = append([]jline{{partnerAcc, name, total, 0}}, jls...)
	} else {
		jls = append([]jline{{partnerAcc, name, 0, total}}, jls...)
	}
	if mt == "out_invoice" || mt == "out_refund" {
		cogs, err := cogsLines(tx, id, mt == "out_refund")
		if err != nil {
			return err
		}
		jls = append(jls, cogs...)
	}
	if err := writeLines(tx, id, journal.Int64, idate, partner.Int64, jls, "posted"); err != nil {
		return err
	}
	_, err = tx.Exec(`UPDATE account_move SET name=?,state='posted',invoice_date=?,date=?,invoice_date_due=?,payment_reference=IFNULL(NULLIF(payment_reference,''),?),
		amount_untaxed=?,amount_tax=?,amount_total=?,amount_residual=?,payment_state='not_paid' WHERE id=?`,
		name, idate, idate, due, name, round2(untaxed), round2(tax), total, total, id)
	return err
}

func writeLines(tx *sql.Tx, move, journal int64, date string, partner int64, jls []jline, state string) error {
	var d, c float64
	for _, l := range jls {
		d += l.debit
		c += l.credit
	}
	if math.Abs(d-c) > 0.01 {
		return fmt.Errorf("the entry is not balanced (debit %.2f, credit %.2f)", d, c)
	}
	tx.Exec("DELETE FROM account_move_line WHERE move_id=?", move)
	for _, l := range jls {
		if _, err := tx.Exec(`INSERT INTO account_move_line(move_id,journal_id,date,account_id,partner_id,name,debit,credit,parent_state)
			VALUES(?,?,?,?,?,?,?,?,?)`, move, journal, date, l.account, partner, l.name, l.debit, l.credit, state); err != nil {
			return err
		}
	}
	return nil
}

func moveDraft(tx *sql.Tx, id int64, state string) error {
	if state != "posted" && state != "cancel" {
		return notAllowed(state)
	}
	var n int
	tx.QueryRow("SELECT COUNT(*) FROM account_payment WHERE invoice_id=? AND state IN ('in_process','paid')", id).Scan(&n)
	if n > 0 {
		return errors.New("you cannot reset to draft an invoice with registered payments: reset the payments first")
	}
	var mt string
	tx.QueryRow("SELECT move_type FROM account_move WHERE id=?", id).Scan(&mt)
	if mt == "entry" { // manual entries keep their lines
		tx.Exec("UPDATE account_move_line SET parent_state='draft' WHERE move_id=?", id)
	} else {
		tx.Exec("DELETE FROM account_move_line WHERE move_id=?", id)
	}
	_, err := tx.Exec("UPDATE account_move SET state='draft',payment_state='not_paid' WHERE id=?", id)
	return err
}

// moveCancel cancels a draft and frees the quantities it invoiced on the source order.
func moveCancel(tx *sql.Tx, id int64, state string) error {
	if state != "draft" {
		return notAllowed(state)
	}
	var mt, origin string
	tx.QueryRow("SELECT move_type,IFNULL(invoice_origin,'') FROM account_move WHERE id=?", id).Scan(&mt, &origin)
	if origin != "" && (mt == "out_invoice" || mt == "in_invoice") {
		tbl, qty := "sale_order", "product_uom_qty"
		if mt == "in_invoice" {
			tbl, qty = "purchase_order", "product_qty"
		}
		_ = qty
		tx.Exec(`UPDATE `+tbl+`_line SET qty_invoiced=MAX(0,IFNULL(qty_invoiced,0)-IFNULL((SELECT SUM(l.quantity) FROM account_invoice_line l
			WHERE l.move_id=? AND l.product_id=`+tbl+`_line.product_id),0)) WHERE order_id=(SELECT id FROM `+tbl+` WHERE name=?)`, id, origin)
		tx.Exec("UPDATE "+tbl+" SET invoice_status='to invoice' WHERE name=?", origin)
	}
	_, err := tx.Exec("UPDATE account_move SET state='cancel' WHERE id=?", id)
	return err
}

// movePay opens a draft payment for the residual amount (the "Pay" wizard).
func movePay(tx *sql.Tx, id int64, state string) error {
	if state != "posted" {
		return notAllowed(state)
	}
	var mt, name string
	var partner int64
	var residual float64
	tx.QueryRow("SELECT move_type,name,partner_id,amount_residual FROM account_move WHERE id=?", id).Scan(&mt, &name, &partner, &residual)
	if residual <= 0.005 {
		return errors.New("nothing left to pay")
	}
	ptype, partnerType := "inbound", "customer"
	if !isInbound(mt) {
		ptype = "outbound"
	}
	if !isCustomer(mt) {
		partnerType = "supplier"
	}
	pid, err := insertRow(tx, findModel("account.payment"), map[string]any{
		"name": "/", "date": time.Now().Format("2006-01-02"), "journal_id": journalBank, "payment_type": ptype, "partner_type": partnerType,
		"partner_id": partner, "amount": round2(residual), "memo": name, "invoice_id": id, "state": "draft",
	})
	if err != nil {
		return err
	}
	return openRecord{"account.payment", pid}
}

// moveReverse creates a draft credit note copying the invoice lines.
func moveReverse(tx *sql.Tx, id int64, state string) error {
	if state != "posted" {
		return notAllowed(state)
	}
	var mt, name string
	var partner, journal, owner int64
	tx.QueryRow("SELECT move_type,name,partner_id,journal_id,IFNULL(invoice_user_id,1) FROM account_move WHERE id=?", id).Scan(&mt, &name, &partner, &journal, &owner)
	rt := map[string]string{"out_invoice": "out_refund", "in_invoice": "in_refund"}[mt]
	if rt == "" {
		return errors.New("only invoices and bills can be reversed")
	}
	nid, err := insertRow(tx, findModel("account.move"), map[string]any{
		"move_type": rt, "name": "/", "partner_id": partner, "journal_id": journal, "ref": "Reversal of: " + name,
		"reversed_entry_id": id, "date": time.Now().Format("2006-01-02"), "state": "draft", "invoice_user_id": owner,
	})
	if err != nil {
		return err
	}
	_, err = tx.Exec(`INSERT INTO account_invoice_line(move_id,product_id,name,account_id,quantity,product_uom_id,price_unit,tax_id,price_subtotal,price_tax)
		SELECT ?,product_id,name,account_id,quantity,product_uom_id,price_unit,tax_id,price_subtotal,price_tax FROM account_invoice_line WHERE move_id=?`, nid, id)
	if err != nil {
		return err
	}
	tx.Exec(`UPDATE account_move SET amount_untaxed=(SELECT amount_untaxed FROM account_move WHERE id=?),amount_tax=(SELECT amount_tax FROM account_move WHERE id=?),
		amount_total=(SELECT amount_total FROM account_move WHERE id=?) WHERE id=?`, id, id, id, nid)
	return openRecord{"account.move", nid}
}

// paymentConfirm posts the payment against Outstanding Receipts/Payments and reduces the invoice's amount due.
func paymentConfirm(tx *sql.Tx, id int64, state string) error {
	if state != "draft" {
		return notAllowed(state)
	}
	var ptype, ptnType, date string
	var partner, journal int64
	var invoice sql.NullInt64
	var amount float64
	tx.QueryRow("SELECT payment_type,partner_type,date,partner_id,journal_id,invoice_id,amount FROM account_payment WHERE id=?", id).
		Scan(&ptype, &ptnType, &date, &partner, &journal, &invoice, &amount)
	if amount <= 0 {
		return errors.New("the payment amount must be strictly positive")
	}
	prefix, pad := journalSeq(tx, journal, false)
	name := nextName(tx, "account_payment", prefix, pad, "")
	partnerAcc := accID(tx, accReceivable)
	if ptnType == "supplier" {
		partnerAcc = accID(tx, accPayable)
	}
	var jls []jline
	if ptype == "inbound" {
		jls = []jline{{accID(tx, accOutReceipts), name, amount, 0}, {partnerAcc, name, 0, amount}}
	} else {
		jls = []jline{{partnerAcc, name, amount, 0}, {accID(tx, accOutPayments), name, 0, amount}}
	}
	mid, err := insertRow(tx, findModel("account.move"), map[string]any{
		"move_type": "entry", "name": name, "partner_id": partner, "journal_id": journal, "date": date, "ref": name,
		"state": "posted", "amount_total": amount,
	})
	if err != nil {
		return err
	}
	if err := writeLines(tx, mid, journal, date, partner, jls, "posted"); err != nil {
		return err
	}
	tx.Exec("UPDATE account_payment SET name=?,state='in_process',move_id=? WHERE id=?", name, mid, id)
	if invoice.Valid {
		var residual float64
		tx.QueryRow("SELECT amount_residual FROM account_move WHERE id=?", invoice.Int64).Scan(&residual)
		if amount-residual > 0.005 {
			return fmt.Errorf("the payment (%.2f) is higher than the amount due (%.2f)", amount, residual)
		}
		residual = round2(residual - amount)
		ps := "partial"
		if residual <= 0.005 {
			ps = "in_payment"
		}
		tx.Exec("UPDATE account_move SET amount_residual=?,payment_state=? WHERE id=?", residual, ps, invoice.Int64)
	}
	return nil
}

// paymentValidate simulates the bank reconciliation: moves the amount from Outstanding to the bank account.
func paymentValidate(tx *sql.Tx, id int64, state string) error {
	if state != "in_process" {
		return notAllowed(state)
	}
	var ptype, name, date string
	var journal, partner int64
	var invoice sql.NullInt64
	var amount float64
	tx.QueryRow("SELECT payment_type,name,date,journal_id,partner_id,invoice_id,amount FROM account_payment WHERE id=?", id).
		Scan(&ptype, &name, &date, &journal, &partner, &invoice, &amount)
	var bank sql.NullInt64
	tx.QueryRow("SELECT default_account_id FROM account_journal WHERE id=?", journal).Scan(&bank)
	if !bank.Valid {
		return errors.New("the journal has no default bank/cash account")
	}
	var jls []jline
	if ptype == "inbound" {
		jls = []jline{{bank.Int64, name, amount, 0}, {accID(tx, accOutReceipts), name, 0, amount}}
	} else {
		jls = []jline{{accID(tx, accOutPayments), name, amount, 0}, {bank.Int64, name, 0, amount}}
	}
	mid, err := insertRow(tx, findModel("account.move"), map[string]any{
		"move_type": "entry", "name": nextName(tx, "account_move", "BNK/%Y/%M/", 5, ""), "partner_id": partner, "journal_id": journal,
		"date": date, "ref": "Bank reconciliation: " + name, "state": "posted", "amount_total": amount,
	})
	if err != nil {
		return err
	}
	if err := writeLines(tx, mid, journal, date, partner, jls, "posted"); err != nil {
		return err
	}
	tx.Exec("UPDATE account_payment SET state='paid' WHERE id=?", id)
	if invoice.Valid {
		var residual float64
		var open int
		tx.QueryRow("SELECT amount_residual FROM account_move WHERE id=?", invoice.Int64).Scan(&residual)
		tx.QueryRow("SELECT COUNT(*) FROM account_payment WHERE invoice_id=? AND state='in_process'", invoice.Int64).Scan(&open)
		if residual <= 0.005 && open == 0 {
			tx.Exec("UPDATE account_move SET payment_state='paid' WHERE id=?", invoice.Int64)
		}
	}
	return nil
}

func paymentDraft(tx *sql.Tx, id int64, state string) error {
	if state != "in_process" && state != "canceled" {
		return notAllowed(state)
	}
	var mid, invoice sql.NullInt64
	var amount float64
	tx.QueryRow("SELECT move_id,invoice_id,amount FROM account_payment WHERE id=?", id).Scan(&mid, &invoice, &amount)
	if state == "in_process" {
		if mid.Valid {
			tx.Exec("DELETE FROM account_move_line WHERE move_id=?", mid.Int64)
			tx.Exec("DELETE FROM account_move WHERE id=?", mid.Int64)
		}
		if invoice.Valid {
			tx.Exec(`UPDATE account_move SET amount_residual=amount_residual+?,
				payment_state=CASE WHEN amount_residual+? >= amount_total-0.005 THEN 'not_paid' ELSE 'partial' END WHERE id=?`, amount, amount, invoice.Int64)
		}
	}
	_, err := tx.Exec("UPDATE account_payment SET state='draft',move_id=NULL WHERE id=?", id)
	return err
}

// ---- invoicing from orders ----

func saleCreateInvoice(tx *sql.Tx, id int64, state string) error {
	if state != "sale" {
		return notAllowed(state)
	}
	return invoiceFromOrder(tx, id, "sale_order", "out_invoice", journalSale,
		`SELECT l.id,l.product_id,l.name,l.product_uom_qty-IFNULL(l.qty_invoiced,0),l.product_uom_id,l.price_unit,l.tax_id
		 FROM sale_order_line l WHERE l.order_id=? AND l.product_uom_qty-IFNULL(l.qty_invoiced,0) > 0`)
}

// purchaseCreateBill bills received quantities (or ordered ones for services/no receipt yet).
func purchaseCreateBill(tx *sql.Tx, id int64, state string) error {
	if state != "purchase" {
		return notAllowed(state)
	}
	return invoiceFromOrder(tx, id, "purchase_order", "in_invoice", journalBill,
		`SELECT l.id,l.product_id,l.name,
			CASE WHEN IFNULL(l.qty_received,0) > 0 THEN l.qty_received ELSE l.product_qty END - IFNULL(l.qty_invoiced,0),
			l.product_uom_id,l.price_unit,l.tax_id
		 FROM purchase_order_line l WHERE l.order_id=?
		   AND CASE WHEN IFNULL(l.qty_received,0) > 0 THEN l.qty_received ELSE l.product_qty END - IFNULL(l.qty_invoiced,0) > 0`)
}

func invoiceFromOrder(tx *sql.Tx, id int64, tbl, mt string, journal int64, linesSQL string) error {
	var name string
	var partner int64
	var term, owner sql.NullInt64
	termCol := "payment_term_id"
	tx.QueryRow("SELECT name,partner_id,"+termCol+",user_id FROM "+tbl+" WHERE id=?", id).Scan(&name, &partner, &term, &owner)
	if !owner.Valid {
		owner.Int64 = adminUser
	}
	rows, err := tx.Query(linesSQL, id)
	if err != nil {
		return err
	}
	type ol struct {
		id, product int64
		name        string
		qty, price  float64
		uom, tax    sql.NullInt64
	}
	var lines []ol
	for rows.Next() {
		var l ol
		rows.Scan(&l.id, &l.product, &l.name, &l.qty, &l.uom, &l.price, &l.tax)
		lines = append(lines, l)
	}
	rows.Close()
	if len(lines) == 0 {
		return errors.New("there is nothing to invoice")
	}
	move := map[string]any{
		"move_type": mt, "name": "/", "partner_id": partner, "journal_id": journal, "invoice_origin": name,
		"date": time.Now().Format("2006-01-02"), "state": "draft", "invoice_user_id": owner.Int64,
	}
	if term.Valid {
		move["invoice_payment_term_id"] = term.Int64
	}
	if mt == "out_invoice" {
		move["x_studio_invoice_type"] = "INV-2"
		var team sql.NullInt64
		tx.QueryRow("SELECT team_id FROM sale_order WHERE id=?", id).Scan(&team)
		if team.Valid {
			move["team_id"] = team.Int64 // Odoo carries the order's sales team to the invoice
		}
	} else {
		move["ref"] = name
	}
	mid, err := insertRow(tx, findModel("account.move"), move)
	if err != nil {
		return err
	}
	var untaxed, tax float64
	for _, l := range lines {
		u, t := lineAmounts(l.qty, l.price, nullable(l.tax))
		untaxed += u
		tax += t
		if _, err := insertRow(tx, findModel("account.invoice.line"), map[string]any{
			"move_id": mid, "product_id": l.product, "name": l.name, "account_id": lineAccount(tx, mt, journal, l.product), "quantity": l.qty,
			"product_uom_id": nullable(l.uom), "price_unit": l.price, "tax_id": nullable(l.tax), "price_subtotal": u, "price_tax": t,
		}); err != nil {
			return err
		}
		tx.Exec("UPDATE "+tbl+"_line SET qty_invoiced=IFNULL(qty_invoiced,0)+? WHERE id=?", l.qty, l.id)
	}
	tx.Exec("UPDATE account_move SET amount_untaxed=?,amount_tax=?,amount_total=? WHERE id=?", round2(untaxed), round2(tax), round2(untaxed+tax), mid)
	qtyCol := "product_uom_qty"
	if tbl == "purchase_order" {
		qtyCol = "product_qty"
	}
	var open int
	tx.QueryRow("SELECT COUNT(*) FROM "+tbl+"_line WHERE order_id=? AND IFNULL(qty_invoiced,0) < "+qtyCol, id).Scan(&open)
	if open == 0 {
		tx.Exec("UPDATE "+tbl+" SET invoice_status='invoiced' WHERE id=?", id)
	}
	return openRecord{"account.move", mid}
}

func nullable(v sql.NullInt64) any {
	if v.Valid {
		return v.Int64
	}
	return nil
}

// ---- reports ----

type repRow struct {
	Label  string    `json:"label"`
	Values []float64 `json:"values"`
	Level  int       `json:"level"`
	Bold   bool      `json:"bold,omitempty"`
	Link   string    `json:"link,omitempty"` // account id for drill-down
}

type report struct {
	Title   string   `json:"title"`
	Columns []string `json:"columns"`
	Rows    []repRow `json:"rows"`
}

type accBal struct {
	id              int64
	code, name, typ string
	debit, credit   float64
}

func balances(from, to string) []accBal {
	rows, err := db.Query(`SELECT a.id,a.code,a.name,a.account_type,IFNULL(SUM(l.debit),0),IFNULL(SUM(l.credit),0)
		FROM account_account a JOIN account_move_line l ON l.account_id=a.id AND l.parent_state='posted' AND l.date>=? AND l.date<=?
		GROUP BY a.id ORDER BY a.code`, from, to)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []accBal
	for rows.Next() {
		var b accBal
		rows.Scan(&b.id, &b.code, &b.name, &b.typ, &b.debit, &b.credit)
		out = append(out, b)
	}
	return out
}

func reportHandler(w http.ResponseWriter, r *http.Request) {
	from, to := r.URL.Query().Get("date_from"), r.URL.Query().Get("date_to")
	if to == "" {
		to = time.Now().Format("2006-01-02")
	}
	if from == "" {
		from = to[:4] + "-01-01"
	}
	var rep report
	switch r.PathValue("name") {
	case "trial-balance":
		rep = report{Title: "Trial Balance", Columns: []string{"Debit", "Credit", "Balance"}}
		var td, tc float64
		for _, b := range balances(from, to) {
			rep.Rows = append(rep.Rows, repRow{Label: b.code + " " + b.name, Values: []float64{b.debit, b.credit, b.debit - b.credit}, Level: 1, Link: fmt.Sprint(b.id)})
			td += b.debit
			tc += b.credit
		}
		rep.Rows = append(rep.Rows, repRow{Label: "Total", Values: []float64{td, tc, td - tc}, Bold: true})
	case "profit-and-loss":
		rep = profitLoss(from, to)
	case "balance-sheet":
		rep = balanceSheet(to)
	case "general-ledger":
		rep = generalLedger(from, to)
	case "aged-receivable":
		rep = aged(to, true)
	case "aged-payable":
		rep = aged(to, false)
	case "partner-ledger":
		rep = partnerLedger(from, to)
	default:
		jsonOut(w, 404, map[string]string{"error": "unknown report"})
		return
	}
	jsonOut(w, 200, rep)
}

func section(rep *report, title string, bals []accBal, types []string, sign float64) float64 {
	var total float64
	var rows []repRow
	for _, b := range bals {
		for _, t := range types {
			if b.typ == t {
				v := sign * (b.debit - b.credit)
				total += v
				rows = append(rows, repRow{Label: b.code + " " + b.name, Values: []float64{v}, Level: 2, Link: fmt.Sprint(b.id)})
			}
		}
	}
	rep.Rows = append(rep.Rows, repRow{Label: title, Values: []float64{total}, Level: 1, Bold: true})
	rep.Rows = append(rep.Rows, rows...)
	return total
}

func profitLoss(from, to string) report {
	rep := report{Title: "Profit and Loss", Columns: []string{"Balance"}}
	bals := balances(from, to)
	rev := section(&rep, "Revenue", bals, []string{"income"}, -1)
	cor := section(&rep, "Less Cost of Revenue", bals, []string{"expense_direct_cost"}, 1)
	rep.Rows = append(rep.Rows, repRow{Label: "Gross Profit", Values: []float64{rev - cor}, Bold: true})
	oth := section(&rep, "Plus Other Income", bals, []string{"income_other"}, -1)
	exp := section(&rep, "Less Operating Expenses", bals, []string{"expense", "expense_other", "expense_depreciation"}, 1)
	rep.Rows = append(rep.Rows, repRow{Label: "Net Profit", Values: []float64{rev - cor + oth - exp}, Bold: true})
	return rep
}

func balanceSheet(to string) report {
	rep := report{Title: "Balance Sheet", Columns: []string{"Balance"}}
	bals := balances("1900-01-01", to)
	rep.Rows = append(rep.Rows, repRow{Label: "ASSETS", Bold: true, Values: []float64{0}})
	assets := section(&rep, "Bank and Cash Accounts", bals, []string{"asset_cash"}, 1)
	assets += section(&rep, "Receivables", bals, []string{"asset_receivable"}, 1)
	assets += section(&rep, "Current Assets", bals, []string{"asset_current"}, 1)
	assets += section(&rep, "Prepayments", bals, []string{"asset_prepayments"}, 1)
	assets += section(&rep, "Fixed Assets", bals, []string{"asset_fixed"}, 1)
	assets += section(&rep, "Non-current Assets", bals, []string{"asset_non_current"}, 1)
	rep.Rows[0].Values[0] = assets
	li := len(rep.Rows)
	rep.Rows = append(rep.Rows, repRow{Label: "LIABILITIES", Bold: true, Values: []float64{0}})
	liab := section(&rep, "Payables", bals, []string{"liability_payable"}, -1)
	liab += section(&rep, "Current Liabilities", bals, []string{"liability_current", "liability_credit_card"}, -1)
	liab += section(&rep, "Non-current Liabilities", bals, []string{"liability_non_current"}, -1)
	rep.Rows[li].Values[0] = liab
	ei := len(rep.Rows)
	rep.Rows = append(rep.Rows, repRow{Label: "EQUITY", Bold: true, Values: []float64{0}})
	eq := section(&rep, "Equity", bals, []string{"equity"}, -1)
	var earn float64
	for _, b := range bals {
		if strings.HasPrefix(b.typ, "income") || strings.HasPrefix(b.typ, "expense") || b.typ == "equity_unaffected" {
			earn += b.credit - b.debit
		}
	}
	rep.Rows = append(rep.Rows, repRow{Label: "Current Year Unallocated Earnings", Values: []float64{earn}, Level: 1, Bold: true})
	rep.Rows[ei].Values[0] = eq + earn
	rep.Rows = append(rep.Rows, repRow{Label: "LIABILITIES + EQUITY", Values: []float64{liab + eq + earn}, Bold: true})
	return rep
}

func generalLedger(from, to string) report {
	rep := report{Title: "General Ledger", Columns: []string{"Debit", "Credit", "Balance"}}
	rows, err := db.Query(`SELECT a.code||' '||a.name,l.date,IFNULL(m.name,''),IFNULL(l.name,''),l.debit,l.credit
		FROM account_move_line l JOIN account_account a ON a.id=l.account_id LEFT JOIN account_move m ON m.id=l.move_id
		WHERE l.parent_state='posted' AND l.date>=? AND l.date<=? ORDER BY a.code,l.date,l.id`, from, to)
	if err != nil {
		return rep
	}
	defer rows.Close()
	cur, hdr := "", -1
	var bal float64
	for rows.Next() {
		var acc, date, move, label string
		var d, c float64
		rows.Scan(&acc, &date, &move, &label, &d, &c)
		if acc != cur {
			cur, bal = acc, 0
			rep.Rows = append(rep.Rows, repRow{Label: acc, Values: []float64{0, 0, 0}, Level: 1, Bold: true})
			hdr = len(rep.Rows) - 1
		}
		bal += d - c
		rep.Rows[hdr].Values[0] += d
		rep.Rows[hdr].Values[1] += c
		rep.Rows[hdr].Values[2] = bal
		rep.Rows = append(rep.Rows, repRow{Label: date + "  " + move + "  " + label, Values: []float64{d, c, bal}, Level: 2})
	}
	return rep
}

func partnerLedger(from, to string) report {
	rep := report{Title: "Partner Ledger", Columns: []string{"Debit", "Credit", "Balance"}}
	rows, err := db.Query(`SELECT IFNULL(p.name,'Unknown'),SUM(l.debit),SUM(l.credit) FROM account_move_line l
		JOIN account_account a ON a.id=l.account_id LEFT JOIN res_partner p ON p.id=l.partner_id
		WHERE l.parent_state='posted' AND a.account_type IN ('asset_receivable','liability_payable') AND l.date>=? AND l.date<=?
		GROUP BY l.partner_id ORDER BY p.name`, from, to)
	if err != nil {
		return rep
	}
	defer rows.Close()
	var td, tc float64
	for rows.Next() {
		var n string
		var d, c float64
		rows.Scan(&n, &d, &c)
		td += d
		tc += c
		rep.Rows = append(rep.Rows, repRow{Label: n, Values: []float64{d, c, d - c}, Level: 1})
	}
	rep.Rows = append(rep.Rows, repRow{Label: "Total", Values: []float64{td, tc, td - tc}, Bold: true})
	return rep
}

// aged buckets the amount due of open invoices/bills by days past due.
func aged(to string, receivable bool) report {
	title, types := "Aged Payable", "'in_invoice','in_refund'"
	if receivable {
		title, types = "Aged Receivable", "'out_invoice','out_refund'"
	}
	rep := report{Title: title, Columns: []string{"At Date", "1-30", "31-60", "61-90", "91-120", "Older", "Total"}}
	rows, err := db.Query(`SELECT IFNULL(p.name,'Unknown'),m.move_type,IFNULL(m.invoice_date_due,m.date),m.amount_residual FROM account_move m
		LEFT JOIN res_partner p ON p.id=m.partner_id WHERE m.state='posted' AND m.move_type IN (` + types + `) AND m.amount_residual>0.005`)
	if err != nil {
		return rep
	}
	defer rows.Close()
	ref, _ := time.Parse("2006-01-02", to)
	byPartner := map[string][]float64{}
	for rows.Next() {
		var n, mt, due string
		var res float64
		rows.Scan(&n, &mt, &due, &res)
		if strings.HasSuffix(mt, "refund") {
			res = -res
		}
		d, _ := time.Parse("2006-01-02", due)
		days := int(ref.Sub(d).Hours() / 24)
		b := 0
		switch {
		case days <= 0:
			b = 0
		case days <= 30:
			b = 1
		case days <= 60:
			b = 2
		case days <= 90:
			b = 3
		case days <= 120:
			b = 4
		default:
			b = 5
		}
		if byPartner[n] == nil {
			byPartner[n] = make([]float64, 7)
		}
		byPartner[n][b] += res
		byPartner[n][6] += res
	}
	names := make([]string, 0, len(byPartner))
	for n := range byPartner {
		names = append(names, n)
	}
	sort.Strings(names)
	tot := make([]float64, 7)
	for _, n := range names {
		rep.Rows = append(rep.Rows, repRow{Label: n, Values: byPartner[n], Level: 1})
		for i, v := range byPartner[n] {
			tot[i] += v
		}
	}
	rep.Rows = append(rep.Rows, repRow{Label: "Total", Values: tot, Bold: true})
	return rep
}
