package main

// Activities (mail.activity) shared by every model with a chatter, like Odoo's mail module:
// schedule from the chatter, mark done with feedback (posted as a message), the systray
// counter, "My Activities" and the activity view. Models that declare activity_* fields
// (crm.lead) get them kept in sync with their nearest activity so lists and filters work.

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// txActor remembers who runs an action's transaction, so messages posted inside it carry their name.
var txActor sync.Map

func actorOf(tx *sql.Tx) string {
	if v, ok := txActor.Load(tx); ok {
		return v.(string)
	}
	return ""
}

func init() {
	Models = append(Models, Model{
		Name: "mail.activity", Label: "Activities", NameField: "summary",
		Fields: []Field{
			ch("res_model", "Document Model").L(), it("res_id", "Document ID"), ch("res_name", "Document Name").L(),
			m2o("activity_type_id", "Activity Type", "mail.activity.type").L(), ch("summary", "Summary").L(),
			da("date_deadline", "Due Date").Req().L(), m2o("user_id", "Assigned to", "res.users").L(),
			m2o("create_user_id", "Created by", "res.users").R(), tx("note", "Note"),
			ch("state", "State").C().L(),
		},
	})
	accessSeed = append(accessSeed, "mail.activity 1:rwcu")
	ruleSeeds = append(ruleSeeds,
		// Odoo checks the document's access; the generic list only shows one's own activities
		ruleSeed{"mail.activity: user: own", "mail.activity", 1, "['|',('user_id','=',user.id),('create_user_id','=',user.id)]", "rwcu"},
		ruleSeed{"mail.activity: admin: all", "mail.activity", 4, "[(1,'=',1)]", "rwcu"},
	)
	viewModel["activities"] = "mail.activity"
	writeHooks["hr.leave"] = leaveActivitySync
}

func activityState(deadline string) string {
	today := time.Now().Format("2006-01-02")
	d := deadline[:min(10, len(deadline))]
	switch {
	case d == "":
		return ""
	case d < today:
		return "overdue"
	case d == today:
		return "today"
	}
	return "planned"
}

func computeActivity(row map[string]any) {
	d, _ := row["date_deadline"].(string)
	row["state"] = activityState(d)
}

// recordName is the display name stored on the activity (res_name).
func recordName(x execer, model string, id int64) string {
	md := findModel(model)
	if md == nil {
		return ""
	}
	var n sql.NullString
	x.QueryRow("SELECT "+md.NameField+" FROM "+table(model)+" WHERE id=?", id).Scan(&n)
	if n.String == "" {
		return fmt.Sprintf("%s #%d", md.Label, id)
	}
	return n.String
}

// scheduleActivity creates an activity; the due date defaults to the type's delay.
func scheduleActivity(x execer, model string, id, typeID int64, summary, note, deadline string, user, author int64) (int64, error) {
	if deadline == "" {
		var n int
		var unit string
		x.QueryRow("SELECT IFNULL(delay_count,0), IFNULL(delay_unit,'days') FROM mail_activity_type WHERE id=?", typeID).Scan(&n, &unit)
		t := time.Now()
		switch unit {
		case "weeks":
			t = t.AddDate(0, 0, 7*n)
		case "months":
			t = t.AddDate(0, n, 0)
		default:
			t = t.AddDate(0, 0, n)
		}
		deadline = t.Format("2006-01-02")
	}
	if summary == "" {
		x.QueryRow("SELECT IFNULL(summary,'') FROM mail_activity_type WHERE id=?", typeID).Scan(&summary)
	}
	var typ any = typeID
	if typeID == 0 {
		typ = nil
	}
	res, err := x.Exec(`INSERT INTO mail_activity(res_model,res_id,res_name,activity_type_id,summary,note,date_deadline,user_id,create_user_id,create_date)
		VALUES(?,?,?,?,?,?,?,?,?,?)`, model, id, recordName(x, model, id), typ, summary, note, deadline, user, author, nowStr())
	if err != nil {
		return 0, err
	}
	aid, _ := res.LastInsertId()
	syncActivityCache(x, model, id)
	return aid, nil
}

// syncActivityCache mirrors the nearest activity into the document's activity_* columns.
func syncActivityCache(x execer, model string, id int64) {
	md := findModel(model)
	if md == nil || !hasField(md, "activity_date_deadline") {
		return
	}
	var typ sql.NullInt64
	var summary, deadline sql.NullString
	x.QueryRow("SELECT activity_type_id, summary, date_deadline FROM mail_activity WHERE res_model=? AND res_id=? ORDER BY date_deadline, id LIMIT 1", model, id).
		Scan(&typ, &summary, &deadline)
	x.Exec("UPDATE "+table(model)+" SET activity_type_id=?, activity_summary=?, activity_date_deadline=? WHERE id=?", typ, summary, deadline, id)
}

// doneActivity posts the "done" message on the document (as the user who did it) and removes the activity.
func doneActivity(x execer, aid int64, feedback, author string) (model string, id int64, err error) {
	var typeName, summary, note sql.NullString
	err = x.QueryRow(`SELECT a.res_model, a.res_id, t.name, a.summary, a.note FROM mail_activity a
		LEFT JOIN mail_activity_type t ON t.id=a.activity_type_id WHERE a.id=?`, aid).Scan(&model, &id, &typeName, &summary, &note)
	if err != nil {
		return "", 0, errors.New("activity not found")
	}
	label := typeName.String
	if label == "" {
		label = "Activity"
	}
	body := "✓ " + label + " done"
	if summary.String != "" {
		body += ": " + summary.String
	}
	if note.String != "" {
		body += "\nOriginal note: " + note.String
	}
	if feedback != "" {
		body += "\nFeedback: " + feedback
	}
	logMessageAs(x, author, model, id, "activity", body, "", "")
	x.Exec("DELETE FROM mail_activity WHERE id=?", aid)
	syncActivityCache(x, model, id)
	return model, id, nil
}

// ---- HTTP ----

func activityRows(where string, args ...any) []map[string]any {
	rows, err := db.Query(`SELECT a.*, t.name AS activity_type_id_name, t.category AS category, u.name AS user_id_name, c.name AS create_user_id_name
		FROM mail_activity a LEFT JOIN mail_activity_type t ON t.id=a.activity_type_id
		LEFT JOIN res_users u ON u.id=a.user_id LEFT JOIN res_users c ON c.id=a.create_user_id
		WHERE `+where+` ORDER BY a.date_deadline, a.id`, args...)
	if err != nil {
		return []map[string]any{}
	}
	defer rows.Close()
	out := scanRows(rows)
	for _, r := range out {
		computeActivity(r)
	}
	return out
}

func activityList(w http.ResponseWriter, r *http.Request) {
	jsonOut(w, 200, activityRows("a.res_model=? AND a.res_id=?", r.PathValue("model"), r.PathValue("id")))
}

type activityIn struct {
	ActivityTypeID int64  `json:"activity_type_id"`
	Summary        string `json:"summary"`
	Note           string `json:"note"`
	DateDeadline   string `json:"date_deadline"`
	UserID         int64  `json:"user_id"`
	Done           bool   `json:"done"` // "Mark as Done" straight from the schedule dialog
	Feedback       string `json:"feedback"`
}

func activitySchedule(w http.ResponseWriter, r *http.Request) {
	var in activityIn
	json.NewDecoder(r.Body).Decode(&in)
	e := envOf(r)
	if in.UserID == 0 {
		in.UserID = e.UID
	}
	model := r.PathValue("model")
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	aid, err := scheduleActivity(db, model, id, in.ActivityTypeID, in.Summary, in.Note, in.DateDeadline, in.UserID, e.UID)
	if err != nil {
		jsonOut(w, 400, map[string]string{"error": err.Error()})
		return
	}
	if in.Done {
		doneActivity(db, aid, in.Feedback, e.Name)
	}
	jsonOut(w, 201, map[string]any{"id": aid})
}

// activityGuard loads the activity of /activities/{aid} and checks access to its document.
func activityGuard(perm string, h func(w http.ResponseWriter, r *http.Request, aid int64)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		aid, _ := strconv.ParseInt(r.PathValue("aid"), 10, 64)
		var model string
		var id int64
		if db.QueryRow("SELECT res_model, res_id FROM mail_activity WHERE id=?", aid).Scan(&model, &id) != nil {
			jsonOut(w, 404, map[string]string{"error": "activity not found"})
			return
		}
		if md := findModel(model); md != nil && deny(w, envOf(r).check(md, id, perm)) {
			return
		}
		h(w, r, aid)
	}
}

func activityDone(w http.ResponseWriter, r *http.Request, aid int64) {
	var in activityIn
	json.NewDecoder(r.Body).Decode(&in)
	if _, _, err := doneActivity(db, aid, in.Feedback, envOf(r).Name); err != nil {
		jsonOut(w, 400, map[string]string{"error": err.Error()})
		return
	}
	jsonOut(w, 200, map[string]bool{"ok": true})
}

func activityUpdate(w http.ResponseWriter, r *http.Request, aid int64) {
	var in activityIn
	json.NewDecoder(r.Body).Decode(&in)
	var model string
	var id int64
	db.QueryRow("SELECT res_model, res_id FROM mail_activity WHERE id=?", aid).Scan(&model, &id)
	var typ any = in.ActivityTypeID
	if in.ActivityTypeID == 0 {
		typ = nil
	}
	if in.UserID == 0 {
		in.UserID = envOf(r).UID
	}
	if in.DateDeadline == "" {
		jsonOut(w, 400, map[string]string{"error": "Due Date is required"})
		return
	}
	db.Exec("UPDATE mail_activity SET activity_type_id=?, summary=?, note=?, date_deadline=?, user_id=? WHERE id=?", typ, in.Summary, in.Note, in.DateDeadline, in.UserID, aid)
	syncActivityCache(db, model, id)
	jsonOut(w, 200, map[string]bool{"ok": true})
}

func activityCancel(w http.ResponseWriter, r *http.Request, aid int64) {
	var model string
	var id int64
	db.QueryRow("SELECT res_model, res_id FROM mail_activity WHERE id=?", aid).Scan(&model, &id)
	db.Exec("DELETE FROM mail_activity WHERE id=?", aid)
	syncActivityCache(db, model, id)
	jsonOut(w, 200, map[string]bool{"ok": true})
}

// activitySystray: the clock menu in the navbar — my activities per model.
func activitySystray(w http.ResponseWriter, r *http.Request) {
	e := envOf(r)
	type group struct {
		Model   string `json:"model"`
		Name    string `json:"name"`
		Overdue int    `json:"overdue"`
		Today   int    `json:"today"`
		Planned int    `json:"planned"`
		Total   int    `json:"total"`
	}
	by := map[string]*group{}
	for _, a := range activityRows("a.user_id=?", e.UID) {
		m, _ := a["res_model"].(string)
		md := findModel(m)
		if md == nil || !e.canAccess(m, "read") {
			continue
		}
		g := by[m]
		if g == nil {
			g = &group{Model: m, Name: md.Label}
			if s := singular[m]; s != "" {
				g.Name = s
			}
			by[m] = g
		}
		switch a["state"] {
		case "overdue":
			g.Overdue++
		case "today":
			g.Today++
		default:
			g.Planned++
		}
		g.Total++
	}
	out := []*group{}
	for _, g := range by {
		out = append(out, g)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	jsonOut(w, 200, out)
}

// activityMine: activities for the activity view — of one model (or all), mine unless all=1.
func activityMine(w http.ResponseWriter, r *http.Request) {
	e := envOf(r)
	conds, args := []string{"1=1"}, []any{}
	if m := r.URL.Query().Get("model"); m != "" {
		conds, args = append(conds, "a.res_model=?"), append(args, m)
	}
	if r.URL.Query().Get("all") == "" {
		conds, args = append(conds, "a.user_id=?"), append(args, e.UID)
	}
	out := []map[string]any{}
	for _, a := range activityRows(strings.Join(conds, " AND "), args...) {
		m, _ := a["res_model"].(string)
		md := findModel(m)
		if md == nil || e.check(md, asInt(a["res_id"]), "read") != nil {
			continue
		}
		a["res_model_name"] = md.Label
		out = append(out, a)
	}
	jsonOut(w, 200, out)
}

func activityRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/activities/{model}/{id}", auth(guardRecord("read", activityList)))
	mux.HandleFunc("POST /api/activities/{model}/{id}", auth(guardRecord("read", activitySchedule)))
	mux.HandleFunc("POST /api/activity/{aid}/done", auth(activityGuard("read", activityDone)))
	mux.HandleFunc("PUT /api/activity/{aid}", auth(activityGuard("read", activityUpdate)))
	mux.HandleFunc("DELETE /api/activity/{aid}", auth(activityGuard("read", activityCancel)))
	mux.HandleFunc("GET /api/activity-systray", auth(activitySystray))
	mux.HandleFunc("GET /api/activity-list", auth(activityMine))
}

// ---- Time Off: approval activity for the time off officer (hr_holidays) ----

func leaveTypeApproval(x execer) int64 {
	var id int64
	x.QueryRow("SELECT id FROM mail_activity_type WHERE name='Time Off Approval' LIMIT 1").Scan(&id)
	return id
}

func leaveActivitySync(id int64, before, _ map[string]any) {
	var state string
	db.QueryRow("SELECT IFNULL(state,'') FROM hr_leave WHERE id=?", id).Scan(&state)
	prev, _ := before["state"].(string)
	if state == "confirm" && (before == nil || prev != "confirm") {
		var n int
		db.QueryRow("SELECT COUNT(*) FROM mail_activity WHERE res_model='hr.leave' AND res_id=?", id).Scan(&n)
		if n == 0 {
			scheduleActivity(db, "hr.leave", id, leaveTypeApproval(db), "", "", "", adminUser, adminUser)
		}
	}
}

// leaveCloseActivities is called by approve (done) and refuse (cancel), like Odoo's
// activity_feedback / activity_unlink on hr.leave.
func leaveCloseActivities(tx *sql.Tx, id int64, done bool, author string) {
	rows, _ := tx.Query("SELECT id FROM mail_activity WHERE res_model='hr.leave' AND res_id=?", id)
	var ids []int64
	for rows.Next() {
		var a int64
		rows.Scan(&a)
		ids = append(ids, a)
	}
	rows.Close()
	for _, a := range ids {
		if done {
			doneActivity(tx, a, "", author)
		} else {
			tx.Exec("DELETE FROM mail_activity WHERE id=?", a)
		}
	}
}

// seedActivities: demo activities on other apps (the CRM ones are created by seedCRM).
func seedActivities() {
	tx, err := db.Begin()
	if err != nil {
		return
	}
	d := func(days int) string { return time.Now().AddDate(0, 0, days).Format("2006-01-02") }
	typeID := func(name string) int64 {
		var id int64
		tx.QueryRow("SELECT id FROM mail_activity_type WHERE name=?", name).Scan(&id)
		return id
	}
	type act struct {
		model    string
		id       int64
		typ, sum string
		days     int
		user     int64
	}
	for _, a := range []act{
		{"sale.order", 1, "Call", "Follow up penawaran ke customer", 0, 3},
		{"sale.order", 2, "Email", "Kirim proforma invoice", 2, 8},
		{"purchase.order", 1, "Email", "Konfirmasi tanggal kirim vendor", -1, 4},
		{"mrp.production", 1, "To-Do", "Siapkan bahan baku sebelum produksi", 1, 6},
		{"res.partner", 2, "Meeting", "Kunjungan rutin apotek", 4, 1},
		{"project.task", 1, "To-Do", "Lengkapi formulir A", 1, 1},
		{"project.task", 7, "Call", "Konfirmasi jadwal teknisi vendor", -1, 6},
	} {
		var ok int
		tx.QueryRow("SELECT COUNT(*) FROM "+table(a.model)+" WHERE id=?", a.id).Scan(&ok)
		if ok > 0 {
			scheduleActivity(tx, a.model, a.id, typeID(a.typ), a.sum, "", d(a.days), a.user, adminUser)
		}
	}
	// pending time off requests wait for the officer's approval
	rows, _ := tx.Query("SELECT id FROM hr_leave WHERE state='confirm'")
	var leaves []int64
	for rows.Next() {
		var id int64
		rows.Scan(&id)
		leaves = append(leaves, id)
	}
	rows.Close()
	for _, id := range leaves {
		scheduleActivity(tx, "hr.leave", id, leaveTypeApproval(tx), "", "", d(0), adminUser, adminUser)
	}
	tx.Commit()
}
