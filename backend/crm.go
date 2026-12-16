package main

// CRM pipeline as in Odoo 19 (crm module). Stages and lost reasons are the live instance's;
// the live database has no leads yet, so the demo opportunities below are invented.

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"time"
)

var crmModels = []Model{
	{Name: "crm.stage", Label: "Stages", NameField: "name", Fields: []Field{
		ch("name", "Stage Name").Req().L(), it("sequence", "Sequence").L(), bo("is_won", "Is Won Stage?").L(), bo("fold", "Folded in Pipeline").L(),
		m2o("team_id", "Sales Team", "crm.team").L(), tx("requirements", "Requirements")}},
	{Name: "crm.lost.reason", Label: "Lost Reasons", NameField: "name", Fields: []Field{
		ch("name", "Description").Req().L(), bo("active", "Active").Def("1"), ch("leads_count", "Leads Count").C().L()}},
	{
		Name: "crm.lead", Label: "Pipeline", NameField: "name", StateField: "won_status", Stage: "stage_id", Ribbon: "won_status", Calendar: &CalSpec{Start: "date_deadline", Color: "user_id", Mode: "month"},
		Buttons: []Button{
			{Name: "new_quotation", Label: "New Quotation", States: []string{"pending", "won"}, Primary: true, If: "type=opportunity"},
			{Name: "won", Label: "Won", States: []string{"pending"}, Primary: true, If: "type=opportunity"},
			{Name: "lost", Label: "Lost", States: []string{"pending"}, Wizard: "crm.lead.lost"},
			{Name: "convert", Label: "Convert to Opportunity", States: []string{"pending"}, Primary: true, If: "type=lead"},
			{Name: "restore", Label: "Restore", States: []string{"lost"}},
		},
		Fields: []Field{
			priority3(),
			ch("name", "Opportunity").Req().L(),
			fl("expected_revenue", "Expected Revenue").L().W("monetary"),
			fl("probability", "Probability").L().W("percent"),
			fl("automated_probability", "Automated Probability").R().LO(),
			m2o("partner_id", "Contact", "res.partner").L(),
			ch("email_from", "Email").L(), ch("phone", "Phone"),
			m2o("lost_reason_id", "Lost Reason", "crm.lost.reason").R().When("won_status=lost"),
			m2o("user_id", "Salesperson", "res.users").L().Rt(),
			m2o("team_id", "Sales Team", "crm.team").Rt(),
			da("date_deadline", "Expected Closing").Rt(),
			ch("tag_ids", "Tags").W("tags").Rt(),
			m2o("stage_id", "Stage", "crm.stage").L().LO(),
			sel("won_status", "Is Won", "pending", "Pending", "won", "Won", "lost", "Lost").R().LO(),
			sel("type", "Type", "lead", "Lead", "opportunity", "Opportunity").Def("opportunity").LO(),
			// next activity (Odoo: mail.activity on the record)
			// nearest activity, mirrored from mail.activity (scheduled from the chatter)
			m2o("activity_type_id", "Next Activity", "mail.activity.type").R().LO(),
			ch("activity_summary", "Next Activity Summary").R().LO(),
			da("activity_date_deadline", "Next Activity Deadline").R().LO(),
			ch("activity_state", "Activity State").C().LO(),
			tx("description", "Notes").P("Notes"),
			ch("partner_name", "Company Name").P("Contacts"),
			ch("street", "Street").P("Contacts"), ch("street2", "Street2").P("Contacts"), ch("city", "City").P("Contacts"),
			m2o("state_id", "State", "res.country.state").P("Contacts"), ch("zip", "Zip").P("Contacts"), m2o("country_id", "Country", "res.country").P("Contacts"),
			ch("contact_name", "Contact Name").P("Contacts"), ch("function", "Job Position").P("Contacts"), ch("website", "Website").P("Contacts"),
			m2o("campaign_id", "Campaign", "utm.campaign").P("Contacts"), m2o("medium_id", "Medium", "utm.medium").P("Contacts"),
			m2o("source_id", "Source", "utm.source").P("Contacts"), ch("referred", "Referred By").P("Contacts"),
			dt("date_open", "Assignment Date").R().P("Contacts"), dt("date_closed", "Closed Date").R().P("Contacts"),
			dt("date_last_stage_update", "Last Stage Update").R().LO(),
			it("color", "Color Index").LO(),
			bo("active", "Active").Def("1").LO(),
			ch("lost_feedback", "Closing Note").R().When("won_status=lost"),
		},
	},
	{Name: "crm.lead.lost", Label: "Mark Lost", NameField: "lost_reason_id", Fields: []Field{
		m2o("lost_reason_id", "Lost Reason", "crm.lost.reason"), tx("lost_feedback", "Closing Note")}},
}

func priority3() Field {
	return sel("priority", "Priority", "0", "Low", "1", "Medium", "2", "High", "3", "Very High").W("priority3").L().Def("0")
}

var wizardActions = map[string]map[string]func(tx *sql.Tx, id int64, state string, vals map[string]any) error{
	"crm.lead": {"lost": leadLost},
}

var writeHooks = map[string]func(id int64, before, in map[string]any){
	"crm.lead": leadSync,
}

func init() {
	Models = append(Models, crmModels...)
	accessSeed = append(accessSeed,
		"crm.lead 21:rwc- 23:rwcu",
		"crm.stage 1:r--- 23:rwcu",
		"crm.lost.reason 1:r--- 21:r--- 23:rwcu",
		"crm.lead.lost 21:rwcu",
	)
	ruleSeeds = append(ruleSeeds,
		ruleSeed{"Personal Leads", "crm.lead", 21, "['|',('user_id','=',user.id),('user_id','=',False)]", "rwcu"},
		ruleSeed{"All Leads", "crm.lead", 22, "[(1,'=',1)]", "rwcu"},
	)
	actions["crm.lead"] = map[string]actionFn{
		"won":     leadWon,
		"restore": leadRestore,
		"convert": func(tx *sql.Tx, id int64, _ string) error {
			_, err := tx.Exec("UPDATE crm_lead SET type='opportunity' WHERE id=?", id)
			return err
		},
		"new_quotation": leadNewQuotation,
	}
	viewModel["crm-pipeline"] = "crm.lead"
}

// ---- hooks & actions ----

func snapshot(md *Model, id int64) map[string]any {
	if writeHooks[md.Name] == nil {
		return nil
	}
	rows, err := db.Query("SELECT * FROM "+table(md.Name)+" WHERE id=?", id)
	if err != nil {
		return nil
	}
	defer rows.Close()
	if d := scanRows(rows); len(d) > 0 {
		return d[0]
	}
	return nil
}

func runWriteHook(md *Model, id int64, before, in map[string]any) {
	if h := writeHooks[md.Name]; h != nil {
		h(id, before, in)
	}
}

func wonStage(x execer) int64 {
	var id int64
	x.QueryRow("SELECT id FROM crm_stage WHERE is_won=1 ORDER BY sequence, id LIMIT 1").Scan(&id)
	return id
}

// stageProbability approximates Odoo's predictive lead scoring: the share of closed
// opportunities that were won after reaching at least this stage, with a prior based on
// the stage position (so an empty database still gives New < Qualified < Proposition).
func stageProbability(x execer, stage int64) float64 {
	var seq int
	var isWon bool
	x.QueryRow("SELECT IFNULL(sequence,0), IFNULL(is_won,0) FROM crm_stage WHERE id=?", stage).Scan(&seq, &isWon)
	if isWon {
		return 100
	}
	var pos, n int
	x.QueryRow("SELECT COUNT(*) FROM crm_stage WHERE IFNULL(is_won,0)=0 AND (sequence < ? OR (sequence = ? AND id <= ?))", seq, seq, stage).Scan(&pos)
	x.QueryRow("SELECT COUNT(*) FROM crm_stage").Scan(&n)
	prior := float64(pos) / float64(n+1)
	var won, closed float64
	x.QueryRow(`SELECT COUNT(*) FROM crm_lead WHERE won_status='won'`).Scan(&won)
	x.QueryRow(`SELECT COUNT(*) FROM crm_lead l JOIN crm_stage s ON s.id=l.stage_id
		WHERE l.won_status='won' OR (l.won_status='lost' AND s.sequence >= ?)`, seq).Scan(&closed)
	p := (won + 2*prior) / (closed + 2)
	return math.Round(math.Min(p, 0.99)*10000) / 100
}

func nowStr() string { return time.Now().Format("2006-01-02 15:04:05") }

// leadSync keeps won status, probabilities and dates consistent after a create/write,
// like crm.lead's onchange/compute of stage_id, probability and date_closed.
func leadSync(id int64, before, in map[string]any) {
	var stage sql.NullInt64
	var active int
	var prob, auto sql.NullFloat64
	var user sql.NullInt64
	var dateOpen sql.NullString
	db.QueryRow("SELECT stage_id, IFNULL(active,1), probability, automated_probability, user_id, date_open FROM crm_lead WHERE id=?", id).
		Scan(&stage, &active, &prob, &auto, &user, &dateOpen)
	if !stage.Valid { // new opportunities start in the first stage
		db.QueryRow("SELECT id FROM crm_stage ORDER BY sequence, id LIMIT 1").Scan(&stage)
		db.Exec("UPDATE crm_lead SET stage_id=? WHERE id=?", stage.Int64, id)
	}
	stageChanged := before == nil || asInt(before["stage_id"]) != stage.Int64
	if stageChanged {
		db.Exec("UPDATE crm_lead SET date_last_stage_update=? WHERE id=?", nowStr(), id)
	}
	if user.Valid && !dateOpen.Valid {
		db.Exec("UPDATE crm_lead SET date_open=? WHERE id=?", nowStr(), id)
	}
	newAuto := stageProbability(db, stage.Int64)
	_, probGiven := in["probability"]
	// the probability follows the automated one unless the user set it by hand
	followsAuto := !probGiven && (before == nil || !prob.Valid || math.Abs(asFloat(before["probability"])-asFloat(before["automated_probability"])) < 0.01)
	var isWon bool
	db.QueryRow("SELECT IFNULL(is_won,0) FROM crm_stage WHERE id=?", stage.Int64).Scan(&isWon)
	switch {
	case active == 0:
		db.Exec("UPDATE crm_lead SET won_status='lost', probability=0 WHERE id=?", id)
	case isWon:
		db.Exec("UPDATE crm_lead SET won_status='won', probability=100, automated_probability=100, date_closed=IFNULL(date_closed,?) WHERE id=?", nowStr(), id)
	default:
		db.Exec("UPDATE crm_lead SET won_status='pending', date_closed=NULL, automated_probability=? WHERE id=?", newAuto, id)
		if followsAuto || (before != nil && before["won_status"] == "won") {
			db.Exec("UPDATE crm_lead SET probability=? WHERE id=?", newAuto, id)
		}
	}
}

func asFloat(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case int64:
		return float64(x)
	}
	return 0
}

func leadWon(tx *sql.Tx, id int64, state string) error {
	if state != "pending" {
		return notAllowed(state)
	}
	ws := wonStage(tx)
	if ws == 0 {
		return errors.New("there is no Won stage: mark one stage as \"Is Won Stage?\"")
	}
	_, err := tx.Exec("UPDATE crm_lead SET stage_id=?, won_status='won', probability=100, automated_probability=100, date_closed=?, date_last_stage_update=? WHERE id=?",
		ws, nowStr(), nowStr(), id)
	if err == nil {
		logMessage(tx, "crm.lead", id, "note", "🎉 Opportunity won", "", "")
	}
	return err
}

func leadLost(tx *sql.Tx, id int64, state string, vals map[string]any) error {
	if state != "pending" {
		return notAllowed(state)
	}
	reason := vals["lost_reason_id"]
	if empty(reason) {
		reason = nil
	}
	_, err := tx.Exec("UPDATE crm_lead SET active=0, won_status='lost', probability=0, lost_reason_id=?, lost_feedback=?, date_closed=? WHERE id=?",
		reason, vals["lost_feedback"], nowStr(), id)
	if err == nil {
		var rn string
		tx.QueryRow("SELECT name FROM crm_lost_reason WHERE id=?", reason).Scan(&rn)
		body := "Marked as lost"
		if rn != "" {
			body += ": " + rn
		}
		if fb, _ := vals["lost_feedback"].(string); fb != "" {
			body += " — " + fb
		}
		author, _ := vals["_author"].(string)
		logMessageAs(tx, author, "crm.lead", id, "note", body, "", "")
	}
	return err
}

func leadRestore(tx *sql.Tx, id int64, state string) error {
	if state != "lost" {
		return notAllowed(state)
	}
	var stage int64
	tx.QueryRow("SELECT IFNULL(stage_id,0) FROM crm_lead WHERE id=?", id).Scan(&stage)
	p := stageProbability(tx, stage)
	_, err := tx.Exec("UPDATE crm_lead SET active=1, won_status='pending', lost_reason_id=NULL, lost_feedback=NULL, date_closed=NULL, probability=?, automated_probability=? WHERE id=?", p, p, id)
	return err
}

// leadNewQuotation creates the draft quotation linked to the opportunity, creating the
// customer from the lead's company/contact when it has none (Odoo's "Create a new customer").
func leadNewQuotation(tx *sql.Tx, id int64, state string) error {
	if state == "lost" {
		return notAllowed(state)
	}
	var name string
	var partner, user, team sql.NullInt64
	var pname, cname, email, phone, street, city sql.NullString
	tx.QueryRow("SELECT name, partner_id, user_id, team_id, partner_name, contact_name, email_from, phone, street, city FROM crm_lead WHERE id=?", id).
		Scan(&name, &partner, &user, &team, &pname, &cname, &email, &phone, &street, &city)
	if !partner.Valid {
		nm := pname.String
		if nm == "" {
			nm = cname.String
		}
		if nm == "" {
			return errors.New("set a Contact (or a company / contact name) on the opportunity before creating a quotation")
		}
		ctype := "person"
		if pname.String != "" {
			ctype = "company"
		}
		res, err := tx.Exec("INSERT INTO res_partner(name,company_type,email,phone,street,city) VALUES(?,?,?,?,?,?)", nm, ctype, email, phone, street, city)
		if err != nil {
			return err
		}
		pid, _ := res.LastInsertId()
		partner = sql.NullInt64{Int64: pid, Valid: true}
		tx.Exec("UPDATE crm_lead SET partner_id=? WHERE id=?", pid, id)
	}
	in := map[string]any{"partner_id": partner.Int64, "opportunity_id": id, "origin": name}
	if user.Valid {
		in["user_id"] = user.Int64
	}
	if team.Valid {
		in["team_id"] = team.Int64
	}
	md := findModel("sale.order")
	if err := defaults(md, in); err != nil {
		return err
	}
	sid, err := insertRow(tx, md, in)
	if err != nil {
		return err
	}
	return openRecord{"sale.order", sid}
}

func computeLead(row map[string]any) {
	d, _ := row["activity_date_deadline"].(string)
	today := time.Now().Format("2006-01-02")
	switch {
	case d == "":
		row["activity_state"] = ""
	case d[:min(10, len(d))] < today:
		row["activity_state"] = "overdue"
	case d[:min(10, len(d))] == today:
		row["activity_state"] = "today"
	default:
		row["activity_state"] = "planned"
	}
}

func seedCRM(tx *sql.Tx) {
	q := func(s string, a ...any) {
		if _, err := tx.Exec(s, a...); err != nil {
			panic(fmt.Sprintf("seed crm: %v\n%s", err, s))
		}
	}
	// live instance configuration
	q(`INSERT INTO crm_stage(id,name,sequence,is_won,fold) VALUES (1,'New',1,0,0),(2,'Qualified',2,0,0),(3,'Proposition',3,0,0),(4,'Won',70,1,0)`)
	q(`INSERT INTO crm_lost_reason(id,name,active) VALUES (1,'Too expensive',1),(2,'We don''t have people/skills',1),(3,'Not enough stock',1)`)
	// demo opportunities (the live database has none)
	d := func(days int) string { return time.Now().AddDate(0, 0, days).Format("2006-01-02") }
	type lead struct {
		name, partnerName, contact, email string
		partner                           any
		revenue                           float64
		stage, user                       int
		prio, tags, actSummary            string
		actType                           any
		actDays                           int
		deadline                          int
		color                             int
	}
	leads := []lead{
		{"Distribusi jamu sachet Jabodetabek", "", "", "", 2, 85000000, 1, 3, "2", "Product", "Kirim katalog & price list", 1, 2, 30, 0},
		{"Maklon kapsul herbal 50.000 pcs", "CV Sehat Alami", "Ibu Rina", "rina@sehatalami.example", nil, 240000000, 2, 8, "3", "Services, Consulting", "Meeting teknis formula", 3, 0, 21, 2},
		{"Pengadaan rutin apotek jaringan", "", "", "", 3, 62000000, 2, 3, "1", "Product", "Follow up penawaran", 2, -2, 14, 0},
		{"Private label minuman herbal", "PT Nusantara Retail", "Pak Dodi", "dodi@nusantararetail.example", nil, 175000000, 3, 8, "2", "Services", "Kirim draft kontrak", 1, 5, 10, 4},
		{"Ekspor ekstrak jahe ke Singapura", "Lion Herbs Pte Ltd", "Mr. Tan", "tan@lionherbs.example", nil, 310000000, 1, 1, "1", "Product, Information", "", nil, 0, 45, 0},
		{"Tender rumah sakit daerah", "", "", "", 2, 128000000, 3, 3, "3", "Product", "Presentasi ke panitia", 3, -1, 7, 1},
		{"Repeat order toko herbal", "", "", "", 3, 18500000, 4, 3, "1", "Product", "", nil, 0, -3, 0},
		{"Kerja sama klinik kecantikan", "Klinik Ayu", "dr. Sari", "sari@klinikayu.example", nil, 54000000, 1, 0, "0", "Information", "Telepon perkenalan", 2, 0, 25, 0},
	}
	for i, l := range leads {
		created := time.Now().AddDate(0, 0, -4*i).Format("2006-01-02 15:04:05") // history for the team dashboard graph
		var user any
		if l.user > 0 {
			user = l.user
		}
		var actDate any
		if l.actSummary != "" {
			actDate = d(l.actDays)
		}
		res, err := tx.Exec(`INSERT INTO crm_lead(name,type,partner_id,partner_name,contact_name,email_from,expected_revenue,stage_id,user_id,team_id,priority,tag_ids,
			date_deadline,color,active,won_status,date_open,create_date)
			VALUES(?,'opportunity',?,?,?,?,?,?,?,1,?,?,?,?,1,'pending',?,?)`,
			l.name, l.partner, l.partnerName, l.contact, l.email, l.revenue, l.stage, user, l.prio, l.tags, d(l.deadline), l.color,
			created, created)
		if err != nil {
			panic(err)
		}
		id, _ := res.LastInsertId()
		if actDate != nil {
			owner := int64(l.user)
			if owner == 0 {
				owner = adminUser
			}
			if _, err := scheduleActivity(tx, "crm.lead", id, asInt(l.actType), l.actSummary, "", actDate.(string), owner, owner); err != nil {
				panic(err)
			}
		}
		var won bool
		tx.QueryRow("SELECT is_won FROM crm_stage WHERE id=?", l.stage).Scan(&won)
		if won {
			tx.Exec("UPDATE crm_lead SET won_status='won', probability=100, automated_probability=100, date_closed=? WHERE id=?", nowStr(), id)
		} else {
			p := stageProbability(tx, int64(l.stage))
			tx.Exec("UPDATE crm_lead SET probability=?, automated_probability=? WHERE id=?", p, p, id)
		}
	}
	tx.Exec("UPDATE crm_lead SET team_id=2 WHERE user_id=8") // the pharmacy distribution team
	// incoming leads not yet assigned (Leads menu, "Unassigned Leads" on the team dashboard)
	q(`INSERT INTO crm_lead(name,type,partner_name,contact_name,email_from,expected_revenue,stage_id,team_id,priority,active,won_status,probability,create_date) VALUES
		('Permintaan katalog produk','lead','Toko Herbal Sejahtera','Bu Rina','rina@herbalsejahtera.example',12000000,1,1,'0',1,'pending',10,?),
		('Tanya harga grosir via website','lead','CV Sehat Alami','Pak Doni','doni@sehatalami.example',8000000,1,1,'0',1,'pending',10,?)`, nowStr(), nowStr())
	// one lost opportunity, archived like in Odoo
	q(`INSERT INTO crm_lead(name,type,partner_id,expected_revenue,stage_id,user_id,team_id,priority,active,won_status,probability,automated_probability,lost_reason_id,date_closed,create_date)
		VALUES('Supply bahan baku kunyit','opportunity',2,45000000,2,3,1,'1',0,'lost',0,0,1,?,?)`, nowStr(), nowStr())
	// scoring cron: refresh the automated probability of open opportunities
	rows, _ := tx.Query("SELECT id, stage_id FROM crm_lead WHERE won_status='pending'")
	type ls struct{ id, stage int64 }
	var open []ls
	for rows.Next() {
		var x ls
		rows.Scan(&x.id, &x.stage)
		open = append(open, x)
	}
	rows.Close()
	for _, x := range open {
		p := stageProbability(tx, x.stage)
		tx.Exec("UPDATE crm_lead SET probability=?, automated_probability=? WHERE id=?", p, p, x.id)
	}
}
