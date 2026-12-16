package main

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"

	_ "modernc.org/sqlite"
)

var db *sql.DB

func table(model string) string { return strings.ReplaceAll(model, ".", "_") }

func sqlType(t string) string {
	switch t {
	case "bool", "int", "many2one":
		return "INTEGER"
	case "float":
		return "REAL"
	}
	return "TEXT"
}

func migrate() {
	for _, md := range Models {
		cols := []string{"id INTEGER PRIMARY KEY AUTOINCREMENT"}
		for _, f := range md.Fields {
			if !f.stored() {
				continue
			}
			cols = append(cols, f.Name+" "+sqlType(f.Type))
		}
		if findField(&md, "create_date") == nil {
			cols = append(cols, "create_date TEXT DEFAULT CURRENT_TIMESTAMP")
		}
		if _, err := db.Exec("CREATE TABLE IF NOT EXISTS " + table(md.Name) + " (" + strings.Join(cols, ",") + ")"); err != nil {
			log.Fatal(err)
		}
	}
}

// ---- auth (in-memory sessions; dev only) ----
var (
	sessMu   sync.Mutex
	sessions = map[string]int64{}
)

func auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie("sid")
		sessMu.Lock()
		uid, ok := sessions[valOf(c, err)]
		sessMu.Unlock()
		if !ok {
			jsonOut(w, 401, map[string]string{"error": "unauthorized"})
			return
		}
		e, err := loadEnv(uid)
		if err != nil {
			jsonOut(w, 401, map[string]string{"error": "unauthorized"})
			return
		}
		e.Debug = r.Header.Get("X-Debug") == "1"
		next(w, withEnv(r, e))
	}
}

func valOf(c *http.Cookie, err error) string {
	if err != nil {
		return ""
	}
	return c.Value
}

func jsonOut(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func login(w http.ResponseWriter, r *http.Request) {
	var in struct{ Login, Password string }
	json.NewDecoder(r.Body).Decode(&in)
	var uid int64
	var hash, utype string
	err := db.QueryRow("SELECT id, IFNULL(password,''), IFNULL(user_type,'internal') FROM res_users WHERE login=? AND IFNULL(active,1)=1", in.Login).Scan(&uid, &hash, &utype)
	if err != nil || !checkPassword(hash, in.Password) {
		jsonOut(w, 401, map[string]string{"error": "Wrong login/password"})
		return
	}
	if utype != "internal" {
		jsonOut(w, 403, map[string]string{"error": "Portal and public users cannot open the backend"})
		return
	}
	b := make([]byte, 24)
	rand.Read(b)
	sid := hex.EncodeToString(b)
	sessMu.Lock()
	sessions[sid] = uid
	sessMu.Unlock()
	http.SetCookie(w, &http.Cookie{Name: "sid", Value: sid, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode})
	e, _ := loadEnv(uid)
	sessionInfo(w, withEnv(r, e))
}

func deny(w http.ResponseWriter, err error) bool {
	if err != nil {
		jsonOut(w, 403, map[string]string{"error": err.Error()})
		return true
	}
	return false
}

// ---- generic CRUD ----
func modelOr404(w http.ResponseWriter, r *http.Request) *Model {
	md := findModel(r.PathValue("model"))
	if md == nil {
		jsonOut(w, 404, map[string]string{"error": "unknown model"})
	}
	return md
}

func scanRows(rows *sql.Rows) []map[string]any {
	cols, _ := rows.Columns()
	out := []map[string]any{}
	for rows.Next() {
		vals := make([]any, len(cols))
		ptr := make([]any, len(cols))
		for i := range vals {
			ptr[i] = &vals[i]
		}
		rows.Scan(ptr...)
		row := map[string]any{}
		for i, c := range cols {
			if b, ok := vals[i].([]byte); ok {
				row[c] = string(b)
			} else {
				row[c] = vals[i]
			}
		}
		out = append(out, row)
	}
	return out
}

func decorate(md *Model, rows []map[string]any) {
	for _, f := range md.Fields {
		if f.Type != "many2one" {
			continue
		}
		rel := findModel(f.Relation)
		if rel == nil {
			continue
		}
		for _, row := range rows {
			if id, ok := row[f.Name].(int64); ok {
				var nm string
				db.QueryRow("SELECT "+rel.NameField+" FROM "+table(rel.Name)+" WHERE id=?", id).Scan(&nm)
				row[f.Name+"_name"] = nm
			}
		}
	}
}

func list(w http.ResponseWriter, r *http.Request) {
	md := modelOr404(w, r)
	if md == nil {
		return
	}
	e := envOf(r)
	if deny(w, e.check(md, 0, "read")) {
		return
	}
	where, args := listWhere(md, e, r)
	q := "SELECT * FROM " + table(md.Name) + where
	q += " ORDER BY id DESC LIMIT 2000"
	rows, err := db.Query(q, args...)
	if err != nil {
		jsonOut(w, 500, map[string]string{"error": err.Error()})
		return
	}
	defer rows.Close()
	data := scanRows(rows)
	decorate(md, data)
	compute(md, data)
	jsonOut(w, 200, data)
}

func get(w http.ResponseWriter, r *http.Request) {
	md := modelOr404(w, r)
	if md == nil {
		return
	}
	gid, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if deny(w, envOf(r).check(md, gid, "read")) {
		return
	}
	rows, err := db.Query("SELECT * FROM "+table(md.Name)+" WHERE id=?", r.PathValue("id"))
	if err != nil {
		jsonOut(w, 500, map[string]string{"error": err.Error()})
		return
	}
	defer rows.Close()
	data := scanRows(rows)
	if len(data) == 0 {
		jsonOut(w, 404, map[string]string{"error": "not found"})
		return
	}
	decorate(md, data)
	compute(md, data)
	attachChildren(md, data[0])
	jsonOut(w, 200, data[0])
}

func values(md *Model, in map[string]any) ([]string, []any) {
	var names []string
	var vals []any
	for _, f := range md.Fields {
		v, ok := in[f.Name]
		if !ok || !f.stored() {
			continue
		}
		if f.Type == "bool" {
			if truthy(v) {
				v = 1
			} else {
				v = 0
			}
		}
		names = append(names, f.Name)
		vals = append(vals, v)
	}
	return names, vals
}

func create(w http.ResponseWriter, r *http.Request) {
	md := modelOr404(w, r)
	if md == nil {
		return
	}
	if md.Readonly {
		jsonOut(w, 403, map[string]string{"error": "these records are generated automatically and cannot be changed"})
		return
	}
	e := envOf(r)
	if deny(w, e.check(md, 0, "create")) {
		return
	}
	in := map[string]any{}
	json.NewDecoder(r.Body).Decode(&in)
	stripReadonly(md, in)
	passwordInput(md, in)
	ownerDefaults(md, in, e)
	if err := defaults(md, in); err != nil {
		jsonOut(w, 400, map[string]string{"error": err.Error()})
		return
	}
	if err := checkConstraints(md, e, 0, in); err != nil {
		jsonOut(w, 400, map[string]string{"error": err.Error()})
		return
	}
	names, vals := values(md, in)
	if len(names) == 0 {
		jsonOut(w, 400, map[string]string{"error": "no fields"})
		return
	}
	ph := strings.TrimRight(strings.Repeat("?,", len(names)), ",")
	res, err := db.Exec("INSERT INTO "+table(md.Name)+"("+strings.Join(names, ",")+") VALUES("+ph+")", vals...)
	if err != nil {
		jsonOut(w, 400, map[string]string{"error": err.Error()})
		return
	}
	id, _ := res.LastInsertId()
	if !e.recordAllowed(md, id, "create") {
		db.Exec("DELETE FROM "+table(md.Name)+" WHERE id=?", id)
		deny(w, e.check(md, id, "create"))
		return
	}
	saveChildren(md, id, in)
	runWriteHook(md, id, nil, in)
	logCreated(md, id, envOf(r).Name)
	jsonOut(w, 201, map[string]int64{"id": id})
}

func update(w http.ResponseWriter, r *http.Request) {
	md := modelOr404(w, r)
	if md == nil {
		return
	}
	if md.Readonly {
		jsonOut(w, 403, map[string]string{"error": "these records are generated automatically and cannot be changed"})
		return
	}
	in := map[string]any{}
	json.NewDecoder(r.Body).Decode(&in)
	idn, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if deny(w, envOf(r).check(md, idn, "write")) {
		return
	}
	if locked(md, idn) {
		jsonOut(w, 400, map[string]string{"error": "This document is locked in its current state"})
		return
	}
	stripReadonly(md, in)
	passwordInput(md, in)
	before := snapshot(md, idn)
	if err := checkConstraints(md, envOf(r), idn, in); err != nil {
		jsonOut(w, 400, map[string]string{"error": err.Error()})
		return
	}
	names, vals := values(md, in)
	if len(names) == 0 {
		saveChildren(md, idn, in)
		jsonOut(w, 200, map[string]bool{"ok": true})
		return
	}
	sets := make([]string, len(names))
	for i, n := range names {
		sets[i] = n + "=?"
	}
	vals = append(vals, r.PathValue("id"))
	if _, err := db.Exec("UPDATE "+table(md.Name)+" SET "+strings.Join(sets, ",")+" WHERE id=?", vals...); err != nil {
		jsonOut(w, 400, map[string]string{"error": err.Error()})
		return
	}
	saveChildren(md, idn, in)
	runWriteHook(md, idn, before, in)
	jsonOut(w, 200, map[string]bool{"ok": true})
}

func remove(w http.ResponseWriter, r *http.Request) {
	md := modelOr404(w, r)
	if md == nil {
		return
	}
	if md.Readonly {
		jsonOut(w, 403, map[string]string{"error": "these records are generated automatically and cannot be changed"})
		return
	}
	id, _ := strconv.Atoi(r.PathValue("id"))
	if deny(w, envOf(r).check(md, int64(id), "unlink")) {
		return
	}
	if locked(md, int64(id)) && stateOf(md, int64(id)) != "cancel" {
		jsonOut(w, 400, map[string]string{"error": "Cancel this document before deleting it"})
		return
	}
	for _, f := range md.Fields {
		if f.Type == "one2many" {
			db.Exec("DELETE FROM "+table(f.Relation)+" WHERE "+f.Inverse+"=?", id)
		}
	}
	db.Exec("DELETE FROM "+table(md.Name)+" WHERE id=?", id)
	jsonOut(w, 200, map[string]bool{"ok": true})
}

func main() {
	var err error
	db, err = sql.Open("sqlite", "erp.db")
	if err != nil {
		log.Fatal(err)
	}
	migrate()
	seed()
	go closingCron()

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/login", login)
	mux.HandleFunc("POST /api/logout", logout)
	mux.HandleFunc("GET /api/session", auth(sessionInfo))
	mux.HandleFunc("GET /api/menus", auth(func(w http.ResponseWriter, r *http.Request) { jsonOut(w, 200, visibleMenus(envOf(r), Menus)) }))
	mux.HandleFunc("GET /api/meta/{model}", auth(func(w http.ResponseWriter, r *http.Request) {
		if md := modelOr404(w, r); md != nil {
			jsonOut(w, 200, metaFor(md, envOf(r)))
		}
	}))
	mux.HandleFunc("GET /api/models/{model}", auth(list))
	mux.HandleFunc("GET /api/group/{model}", auth(groupHandler))
	mux.HandleFunc("GET /api/models/{model}/{id}", auth(get))
	mux.HandleFunc("POST /api/models/{model}", auth(create))
	mux.HandleFunc("PUT /api/models/{model}/{id}", auth(update))
	mux.HandleFunc("DELETE /api/models/{model}/{id}", auth(remove))
	mux.HandleFunc("POST /api/models/{model}/{id}/action/{name}", auth(runAction))
	mux.HandleFunc("POST /api/models/{model}/action/{name}", auth(runCollectionAction))
	mux.HandleFunc("GET /api/chatter/{model}/{id}", auth(guardRecord("read", chatterList)))
	mux.HandleFunc("POST /api/chatter/{model}/{id}", auth(guardRecord("read", chatterPost)))
	mux.HandleFunc("GET /api/smart/{model}/{id}", auth(guardRecord("read", smartButtons)))
	activityRoutes(mux)
	teamRoutes(mux)
	mrpOverviewRoutes(mux)
	shopFloorRoutes(mux)
	timeOffRoutes(mux)
	replenishmentRoutes(mux)
	mpsRoutes(mux)
	mux.HandleFunc("GET /api/report/{name}", auth(guardGroups(reportHandler, gAccReadonly, gInvBanks)))
	mux.HandleFunc("GET /api/stock-closing", auth(guardGroups(stockClosingReport, gAccReadonly)))
	mux.HandleFunc("POST /api/stock-closing", auth(guardGroups(stockClosingPost, gBookkeeper, gAccAdmin)))

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	fmt.Println("listening on :" + port)
	log.Fatal(http.ListenAndServe(":"+port, mux))
}

// listWhere builds the WHERE clause shared by list and group (record rules, search, f_ filters, active).
func listWhere(md *Model, e *Env, r *http.Request) (string, []any) {
	args := []any{}
	conds := []string{}
	if where, a := e.ruleSQL(md, "read"); where != "" {
		conds = append(conds, "("+where+")")
		args = append(args, a...)
	}
	if s := r.URL.Query().Get("q"); s != "" {
		conds = append(conds, md.NameField+" LIKE ?")
		args = append(args, "%"+s+"%")
	}
	// filters: f_<field>=a,b  ->  field IN (a,b); field must exist on the model
	for k, v := range r.URL.Query() {
		fn, ok := strings.CutPrefix(k, "f_")
		fn, neg := strings.CutSuffix(fn, "!") // f_<field>!=a,b -> NOT IN; f_<field>!= -> is set
		if !ok || len(v) == 0 || (fn != "id" && !hasField(md, fn)) {
			continue
		}
		if neg && v[0] == "" {
			conds = append(conds, "IFNULL("+fn+",'')<>''")
			continue
		}
		parts := strings.Split(v[0], ",")
		op := " IN ("
		if neg {
			op = " NOT IN ("
		}
		conds = append(conds, fn+op+strings.TrimRight(strings.Repeat("?,", len(parts)), ",")+")")
		for _, p := range parts {
			args = append(args, meToken(md, fn, p, e))
		}
	}
	// calendar window: records overlapping [cal_from, cal_to)
	if c := md.Calendar; c != nil {
		if from, to := r.URL.Query().Get("cal_from"), r.URL.Query().Get("cal_to"); from != "" && to != "" {
			stop := c.Start
			if c.Stop != "" {
				stop = "IFNULL(NULLIF(" + c.Stop + ",'')," + c.Start + ")"
			}
			conds = append(conds, c.Start+" < ?", stop+" >= ?")
			args = append(args, to, from)
		}
	}
	// archived records are hidden unless asked for (Odoo's active_test)
	if hasField(md, "active") && r.URL.Query().Get("f_active") == "" {
		conds = append(conds, "IFNULL(active,1)=1")
	}
	if len(conds) == 0 {
		return "", args
	}
	return " WHERE " + strings.Join(conds, " AND "), args
}
