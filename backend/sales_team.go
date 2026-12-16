package main

// Sales Teams dashboard (Odoo 19 crm.team kanban): per team the open / overdue opportunities,
// unassigned leads, quotations, orders to invoice, invoicing this month against the target, and
// the "Pipeline: New Opportunities" weekly graph. Every figure is computed under the caller's
// access rights and record rules, like Odoo's read_group on the dashboard.

import (
	"net/http"
	"time"
)

type teamStat struct {
	Count  int     `json:"count"`
	Amount float64 `json:"amount"`
}

type teamBar struct {
	Label string `json:"label"`
	From  string `json:"from"`
	To    string `json:"to"`
	Value int    `json:"value"`
}

type teamCard struct {
	ID         int64     `json:"id"`
	Name       string    `json:"name"`
	Leader     string    `json:"leader"`
	Alias      string    `json:"alias"`
	Color      int       `json:"color"`
	UseLeads   bool      `json:"use_leads"`
	UseOpps    bool      `json:"use_opportunities"`
	Target     float64   `json:"invoiced_target"`
	Members    []string  `json:"members"`
	OpenOpps   *teamStat `json:"open_opportunities,omitempty"`
	Overdue    *teamStat `json:"overdue_opportunities,omitempty"`
	Unassigned *teamStat `json:"unassigned_leads,omitempty"`
	Quotations *teamStat `json:"quotations,omitempty"`
	ToInvoice  *teamStat `json:"to_invoice,omitempty"`
	Invoiced   *float64  `json:"invoiced,omitempty"`
	Graph      []teamBar `json:"graph,omitempty"`
}

func init() {
	viewModel["sales-teams"] = "crm.team"
}

func teamRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/team-dashboard", auth(guard("crm.team", "read", teamDashboard)))
}

// scoped returns the caller's record-rule condition for model, or ok=false without read access.
func (e *Env) scoped(model string) (string, []any, bool) {
	md := findModel(model)
	if md == nil || !e.canAccess(model, "read") {
		return "", nil, false
	}
	w, a := e.ruleSQL(md, "read")
	if w == "" {
		w = "1=1"
	}
	return "(" + w + ")", a, true
}

func (e *Env) teamStat(model, sumExpr, cond string, args ...any) *teamStat {
	rule, ra, ok := e.scoped(model)
	if !ok {
		return nil
	}
	s := &teamStat{}
	db.QueryRow("SELECT COUNT(*), IFNULL(SUM("+sumExpr+"),0) FROM "+table(model)+" WHERE "+cond+" AND "+rule, append(args, ra...)...).Scan(&s.Count, &s.Amount)
	s.Amount = round2(s.Amount)
	return s
}

// weekBars: the last five weeks (Monday based), oldest first, like Odoo's dashboard graph.
func weekBars(now time.Time) []teamBar {
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	monday := day.AddDate(0, 0, -((int(day.Weekday()) + 6) % 7))
	bars := []teamBar{}
	for i := 4; i >= 0; i-- {
		from := monday.AddDate(0, 0, -7*i)
		to := from.AddDate(0, 0, 7)
		last := to.AddDate(0, 0, -1)
		label := from.Format("2") + "–" + last.Format("2 Jan")
		if from.Month() != last.Month() {
			label = from.Format("2 Jan") + "–" + last.Format("2 Jan")
		}
		if i == 0 {
			label = "This Week"
		}
		bars = append(bars, teamBar{Label: label, From: from.Format("2006-01-02"), To: to.Format("2006-01-02")})
	}
	return bars
}

func teamDashboard(w http.ResponseWriter, r *http.Request) {
	e := envOf(r)
	rule, ra, _ := e.scoped("crm.team")
	rows, err := db.Query(`SELECT t.id, t.name, IFNULL(u.name,''), IFNULL(t.alias_name,''), IFNULL(t.color,0), IFNULL(t.use_leads,0), IFNULL(t.use_opportunities,1), IFNULL(t.invoiced_target,0)
		FROM crm_team t LEFT JOIN res_users u ON u.id=t.user_id
		WHERE IFNULL(t.active,1)=1 AND t.id IN (SELECT id FROM crm_team WHERE `+rule+`) ORDER BY IFNULL(t.sequence,0), t.id`, ra...)
	if err != nil {
		jsonOut(w, 500, map[string]string{"error": err.Error()})
		return
	}
	cards := []*teamCard{}
	for rows.Next() {
		c := &teamCard{Members: []string{}}
		rows.Scan(&c.ID, &c.Name, &c.Leader, &c.Alias, &c.Color, &c.UseLeads, &c.UseOpps, &c.Target)
		cards = append(cards, c)
	}
	rows.Close()

	now := time.Now()
	today, month := now.Format("2006-01-02"), now.Format("2006-01")
	const openOpp = "type='opportunity' AND IFNULL(active,1)=1 AND IFNULL(won_status,'pending')='pending' AND team_id=?"
	for _, c := range cards {
		mr, _ := db.Query(`SELECT u.name FROM crm_team_member m JOIN res_users u ON u.id=m.user_id
			WHERE m.crm_team_id=? AND IFNULL(m.active,1)=1 ORDER BY m.id`, c.ID)
		for mr.Next() {
			var n string
			mr.Scan(&n)
			c.Members = append(c.Members, n)
		}
		mr.Close()
		if c.UseOpps {
			c.OpenOpps = e.teamStat("crm.lead", "expected_revenue", openOpp, c.ID)
			c.Overdue = e.teamStat("crm.lead", "expected_revenue", openOpp+" AND date_deadline<?", c.ID, today)
		}
		if c.UseLeads {
			c.Unassigned = e.teamStat("crm.lead", "expected_revenue", "type='lead' AND IFNULL(active,1)=1 AND user_id IS NULL AND team_id=?", c.ID)
		}
		c.Quotations = e.teamStat("sale.order", "amount_total", "state IN ('draft','sent') AND team_id=?", c.ID)
		c.ToInvoice = e.teamStat("sale.order", "amount_total", "state='sale' AND invoice_status='to invoice' AND team_id=?", c.ID)
		if rule, ra, ok := e.scoped("account.move"); ok {
			var v float64
			db.QueryRow(`SELECT IFNULL(SUM(CASE WHEN move_type='out_refund' THEN -amount_untaxed ELSE amount_untaxed END),0) FROM account_move
				WHERE team_id=? AND state='posted' AND move_type IN ('out_invoice','out_refund') AND strftime('%Y-%m', IFNULL(invoice_date,date))=? AND `+rule,
				append([]any{c.ID, month}, ra...)...).Scan(&v)
			v = round2(v)
			c.Invoiced = &v
		}
		if rule, ra, ok := e.scoped("crm.lead"); ok && c.UseOpps {
			c.Graph = weekBars(now)
			for i := range c.Graph {
				b := &c.Graph[i]
				db.QueryRow(`SELECT COUNT(*) FROM crm_lead WHERE type='opportunity' AND IFNULL(active,1)=1 AND team_id=? AND create_date>=? AND create_date<? AND `+rule,
					append([]any{c.ID, b.From, b.To}, ra...)...).Scan(&b.Value)
			}
		}
	}
	jsonOut(w, 200, cards)
}
