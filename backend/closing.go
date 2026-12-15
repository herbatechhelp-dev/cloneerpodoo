package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"sort"
	"time"
)

// Periodic inventory closing (Odoo 19 "Inventory Valuation" report, Accounting > Review >
// Inventory). It compares the general-ledger balance of every stock valuation account
// (Initial Balance) with the value of the stock itself (Ending Stock, from valuation layers)
// and books the difference against the category's Stock Variation account (falling back to
// Harga Pokok Penjualan) with "Generate Entry".

type closingLine struct {
	Account string  `json:"account"`
	Value   float64 `json:"value"`
	Debit   float64 `json:"debit,omitempty"`
	Credit  float64 `json:"credit,omitempty"`
}

type closingReport struct {
	Date           string        `json:"date"`
	Initial        []closingLine `json:"initial"`
	InitialTotal   float64       `json:"initialTotal"`
	InventoryLoss  float64       `json:"inventoryLoss"`
	ProductionCost float64       `json:"productionCost"`
	Variation      []closingLine `json:"variation"`
	VariationTotal float64       `json:"variationTotal"`
	Ending         []closingLine `json:"ending"`
	EndingTotal    float64       `json:"endingTotal"`
	Posted         string        `json:"posted,omitempty"` // closing entry already booked for this date
}

type accAmount map[int64]float64

func accLabel(x execer, id int64) string {
	var code, name string
	x.QueryRow("SELECT code,name FROM account_account WHERE id=?", id).Scan(&code, &name)
	return code + " " + name
}

// endingStock values the stock as of the date from the valuation layers, per stock account,
// and remembers each account's variation counterpart.
func endingStock(x execer, date string) (accAmount, map[int64]int64) {
	ending, counter := accAmount{}, map[int64]int64{}
	rows, err := db.Query(`SELECT l.product_id,SUM(l.value) FROM stock_valuation_layer l WHERE substr(l.create_date,1,10)<=? GROUP BY l.product_id`, date)
	if err != nil {
		return ending, counter
	}
	type pv struct {
		product int64
		value   float64
	}
	var ps []pv
	for rows.Next() {
		var p pv
		rows.Scan(&p.product, &p.value)
		ps = append(ps, p)
	}
	rows.Close()
	for _, p := range ps {
		c := productCosting(x, p.product)
		if !c.valued {
			continue
		}
		ending[c.account] += p.value
		if _, ok := counter[c.account]; !ok {
			counter[c.account] = variationAccount(x, p.product)
		}
	}
	return ending, counter
}

// variationAccount: the category's Stock Variation account, else Harga Pokok Penjualan
// (on the live report every category, Packaging included, varies against 51000010).
func variationAccount(x execer, product int64) int64 {
	var v sql.NullInt64
	x.QueryRow(`SELECT c.account_stock_variation_id FROM product_template p
		JOIN product_category c ON c.id=p.categ_id WHERE p.id=?`, product).Scan(&v)
	if v.Valid {
		return v.Int64
	}
	return accID(x, accCOGS)
}

// stockAccounts: every account used as a stock valuation account (categories + company default).
func stockAccounts(x execer) []int64 {
	rows, err := db.Query(`SELECT DISTINCT property_stock_valuation_account_id FROM product_category WHERE property_stock_valuation_account_id IS NOT NULL
		UNION SELECT account_stock_valuation_id FROM res_company WHERE account_stock_valuation_id IS NOT NULL`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		rows.Scan(&id)
		ids = append(ids, id)
	}
	return ids
}

func closingRef(date string) string { return "Inventory Valuation - " + date }

func buildClosing(x execer, date string) (closingReport, []jline) {
	rep := closingReport{Date: date, Initial: []closingLine{}, Variation: []closingLine{}, Ending: []closingLine{}}
	initial := accAmount{}
	for _, acc := range stockAccounts(x) {
		var bal sql.NullFloat64
		x.QueryRow("SELECT SUM(debit-credit) FROM account_move_line WHERE account_id=? AND parent_state='posted' AND date<=?", acc, date).Scan(&bal)
		initial[acc] = round2(bal.Float64)
	}
	ending, counter := endingStock(x, date)
	accs := map[int64]bool{}
	for a := range initial {
		accs[a] = true
	}
	for a := range ending {
		accs[a] = true
	}
	ids := make([]int64, 0, len(accs))
	for a := range accs {
		ids = append(ids, a)
	}
	sort.Slice(ids, func(i, j int) bool { return accLabel(x, ids[i]) < accLabel(x, ids[j]) })

	var jls []jline
	cDebit, cCredit := map[int64]float64{}, map[int64]float64{}
	for _, a := range ids {
		label := accLabel(x, a)
		if v := initial[a]; v != 0 {
			rep.Initial = append(rep.Initial, closingLine{Account: label, Value: v})
			rep.InitialTotal += v
		}
		if v := round2(ending[a]); v != 0 {
			rep.Ending = append(rep.Ending, closingLine{Account: label, Value: v})
			rep.EndingTotal += v
		}
		diff := round2(ending[a] - initial[a])
		if diff == 0 {
			continue
		}
		cp := counter[a]
		if cp == 0 {
			cp = accID(x, accCOGS)
		}
		if diff > 0 { // stock worth more than booked: Dr stock / Cr variation
			rep.Variation = append(rep.Variation, closingLine{Account: label, Debit: diff})
			jls = append(jls, jline{a, closingRef(date), diff, 0})
			cCredit[cp] += diff
		} else {
			rep.Variation = append(rep.Variation, closingLine{Account: label, Credit: -diff})
			jls = append(jls, jline{a, closingRef(date), 0, -diff})
			cDebit[cp] += -diff
		}
	}
	// counterpart lines, debit and credit kept apart like the live report
	for cp, v := range cDebit {
		rep.Variation = append(rep.Variation, closingLine{Account: accLabel(x, cp), Debit: round2(v)})
		jls = append(jls, jline{cp, closingRef(date), round2(v), 0})
		rep.VariationTotal += v
	}
	for cp, v := range cCredit {
		rep.Variation = append(rep.Variation, closingLine{Account: accLabel(x, cp), Credit: round2(v)})
		jls = append(jls, jline{cp, closingRef(date), 0, round2(v)})
		rep.VariationTotal += v
	}
	rep.InitialTotal, rep.EndingTotal, rep.VariationTotal = round2(rep.InitialTotal), round2(rep.EndingTotal), round2(rep.VariationTotal)
	var posted string
	x.QueryRow("SELECT name FROM account_move WHERE ref=? AND state='posted' ORDER BY id DESC LIMIT 1", closingRef(date)).Scan(&posted)
	rep.Posted = posted
	return rep, jls
}

func closingDate(r *http.Request) string {
	d := r.URL.Query().Get("date")
	if _, err := time.Parse("2006-01-02", d); err != nil {
		d = time.Now().Format("2006-01-02")
	}
	return d
}

func stockClosingReport(w http.ResponseWriter, r *http.Request) {
	rep, _ := buildClosing(db, closingDate(r))
	jsonOut(w, 200, rep)
}

// postClosing books the variation entry in the stock journal (STJ) dated at the closing date.
func postClosing(date string) (string, error) {
	tx, err := db.Begin()
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	_, jls := buildClosing(tx, date)
	if len(jls) == 0 {
		return "", errors.New("the inventory valuation already matches the accounting: nothing to post")
	}
	var total float64
	for _, l := range jls {
		total += l.debit
	}
	prefix, pad := journalSeq(tx, journalStock, false)
	name := nextName(tx, "account_move", prefix, pad, "")
	mid, err := insertRow(tx, findModel("account.move"), map[string]any{
		"move_type": "entry", "name": name, "journal_id": journalStock, "date": date, "ref": closingRef(date),
		"state": "posted", "amount_total": round2(total),
	})
	if err != nil {
		return "", err
	}
	if err := writeLines(tx, mid, journalStock, date, 0, jls, "posted"); err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	logMessage(db, "account.move", mid, "tracking", "Inventory valuation closing entry", "", "")
	return name, nil
}

func stockClosingPost(w http.ResponseWriter, r *http.Request) {
	var in struct{ Date string }
	json.NewDecoder(r.Body).Decode(&in)
	if _, err := time.Parse("2006-01-02", in.Date); err != nil {
		in.Date = time.Now().Format("2006-01-02")
	}
	name, err := postClosing(in.Date)
	if err != nil {
		jsonOut(w, 400, map[string]string{"error": err.Error()})
		return
	}
	jsonOut(w, 200, map[string]string{"entry": name})
}

// closingCron mirrors "Stock Account: Inventory Valuation Closing": with a daily or monthly
// Inventory Period the closing is posted automatically for the last closed period.
func closingCron() {
	for {
		var period, valuation string
		db.QueryRow("SELECT IFNULL(inventory_period,'manual'),IFNULL(inventory_valuation,'periodic') FROM res_company ORDER BY id LIMIT 1").Scan(&period, &valuation)
		if valuation == "periodic" && period != "manual" {
			today := time.Now()
			date := today.AddDate(0, 0, -1) // daily: yesterday
			if period == "monthly" {
				date = time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, today.Location()).AddDate(0, 0, -1) // last day of previous month
			}
			d := date.Format("2006-01-02")
			var n int
			db.QueryRow("SELECT COUNT(*) FROM account_move WHERE ref=? AND state='posted'", closingRef(d)).Scan(&n)
			if n == 0 {
				if name, err := postClosing(d); err == nil {
					log.Printf("inventory valuation closing %s posted as %s", d, name)
				}
			}
		}
		time.Sleep(time.Hour)
	}
}
