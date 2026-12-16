package main

// Time Off (Odoo 19 hr_holidays): allocations (regular and accrual), public holidays, mandatory
// days, the request rules and the balance used by the dashboard and the Balance report.
//
// Rules on a time off request (hr.leave), checked before it is saved:
//   - the duration is the number of working days (Mon–Fri) in the period minus public holidays;
//     a period with no working day is refused
//   - it may not overlap another request of the same employee (refused / cancelled ignored)
//   - only Time Off Officers may request time off on a mandatory day
//   - types that require an allocation need enough balance: approved allocations valid on the
//     start date minus the days already requested or taken (to approve + approved)

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"time"
)

var timeOffModels = []Model{
	{Name: "hr.leave.accrual.plan", Label: "Accrual Plans", NameField: "name", Fields: []Field{
		ch("name", "Name").Req().L(),
		fl("added_value", "Days Accrued").Req().L().Def("1"),
		sel("frequency", "Frequency", "monthly", "Monthly", "yearly", "Yearly").Req().L().Def("monthly"),
		fl("maximum_leave", "Cap (days)").L(),
		m2o("time_off_type_id", "Time Off Type", "hr.leave.type").L(),
		bo("active", "Active").Def("1")}},
	{Name: "hr.leave.allocation", Label: "Allocations", NameField: "name", StateField: "state",
		Steps: []string{"confirm", "validate"}, LockStates: []string{"validate", "refuse"},
		Buttons: []Button{
			{Name: "approve", Label: "Approve", States: []string{"confirm"}, Primary: true, Groups: []int{gLeaveOfficer}},
			{Name: "refuse", Label: "Refuse", States: []string{"confirm", "validate"}, Groups: []int{gLeaveOfficer}},
			{Name: "reset", Label: "Reset to To Approve", States: []string{"refuse"}, Groups: []int{gLeaveOfficer}},
		},
		Fields: []Field{
			ch("name", "Description").L(),
			m2o("employee_id", "Employee", "hr.employee").Req().L(),
			m2o("holiday_status_id", "Time Off Type", "hr.leave.type").Req().L(),
			sel("allocation_type", "Allocation Type", "regular", "Regular Allocation", "accrual", "Accrual Allocation").Req().L().Def("regular"),
			m2o("accrual_plan_id", "Accrual Plan", "hr.leave.accrual.plan"),
			fl("number_of_days", "Allocation (days)").L(),
			da("date_from", "Start Date").Req().L(),
			da("date_to", "End Date").L(),
			sel("state", "Status", "confirm", "To Approve", "validate", "Approved", "refuse", "Refused").L().R().Def("confirm"),
			m2o("approver_id", "Approved by", "res.users").R().Rt(),
			tx("notes", "Reason")}},
	{Name: "resource.calendar.leaves", Label: "Public Holidays", NameField: "name", Fields: []Field{
		ch("name", "Reason").Req().L(), da("date_from", "Start Date").Req().L(), da("date_to", "End Date").Req().L()}},
	{Name: "hr.leave.mandatory.day", Label: "Mandatory Days", NameField: "name", Fields: []Field{
		ch("name", "Name").Req().L(), da("start_date", "Start Date").Req().L(), da("end_date", "End Date").Req().L(), it("color", "Color")}},
}

func init() {
	Models = append(Models, timeOffModels...)
	accessSeed = append(accessSeed,
		"hr.leave.allocation 1:rwc- 105:rwcu", "hr.leave.accrual.plan 1:r--- 106:rwcu",
		"resource.calendar.leaves 1:r--- 106:rwcu", "hr.leave.mandatory.day 1:r--- 106:rwcu")
	ruleSeeds = append(ruleSeeds,
		ruleSeed{"Allocations: employee: read/modify own", "hr.leave.allocation", 1, "[('employee_id.user_id','=',user.id)]", "rwcu"},
		ruleSeed{"Allocations: officer: all", "hr.leave.allocation", 105, "[(1,'=',1)]", "rwcu"})
	constraints["hr.leave"] = leaveConstraint
	constraints["hr.leave.allocation"] = allocationConstraint
	actions["hr.leave.allocation"] = map[string]actionFn{
		"approve": func(tx *sql.Tx, id int64, state string) error {
			if state != "confirm" {
				return notAllowed(state)
			}
			_, err := tx.Exec("UPDATE hr_leave_allocation SET state='validate', approver_id=(SELECT id FROM res_users WHERE name=? LIMIT 1) WHERE id=?", actorOf(tx), id)
			return err
		},
		"refuse": func(tx *sql.Tx, id int64, state string) error {
			if state != "confirm" && state != "validate" {
				return notAllowed(state)
			}
			_, err := tx.Exec("UPDATE hr_leave_allocation SET state='refuse' WHERE id=?", id)
			return err
		},
		"reset": func(tx *sql.Tx, id int64, state string) error {
			if state != "refuse" {
				return notAllowed(state)
			}
			_, err := tx.Exec("UPDATE hr_leave_allocation SET state='confirm' WHERE id=?", id)
			return err
		},
	}
	viewModel["time-off"] = "hr.leave"
	viewModel["leave-balance"] = "hr.leave.allocation"
}

const dayLayout = "2006-01-02"

func parseDay(v any) (time.Time, bool) {
	s := fmt.Sprint(v)
	if len(s) >= 10 {
		s = s[:10]
	}
	t, err := time.ParseInLocation(dayLayout, s, time.Local)
	return t, err == nil
}

// publicHolidays: set of holiday days (yyyy-mm-dd) between from and to.
func publicHolidays(from, to time.Time) map[string]string {
	out := map[string]string{}
	rows, err := db.Query("SELECT name, date_from, date_to FROM resource_calendar_leaves WHERE date_from<=? AND date_to>=?", to.Format(dayLayout), from.Format(dayLayout))
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var name, a, b string
		rows.Scan(&name, &a, &b)
		s, ok1 := parseDay(a)
		e, ok2 := parseDay(b)
		for d := s; ok1 && ok2 && !d.After(e); d = d.AddDate(0, 0, 1) {
			out[d.Format(dayLayout)] = name
		}
	}
	return out
}

// workingDays: Monday–Friday in [from, to] that are not public holidays.
func workingDays(from, to time.Time) float64 {
	hol := publicHolidays(from, to)
	n := 0.0
	for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
		if wd := d.Weekday(); wd != time.Saturday && wd != time.Sunday && hol[d.Format(dayLayout)] == "" {
			n++
		}
	}
	return n
}

func leaveConstraint(e *Env, id int64, rec, in map[string]any) error {
	from, ok1 := parseDay(rec["request_date_from"])
	to, ok2 := parseDay(rec["request_date_to"])
	if !ok1 || !ok2 {
		return nil // required-field check reports it
	}
	if to.Before(from) {
		return errors.New("the start date of the time off must be before its end date")
	}
	st := fmt.Sprint(rec["state"])
	if st == "refuse" || st == "cancel" {
		return nil
	}
	days := workingDays(from, to)
	if days == 0 {
		return errors.New("there is no working day in this period (weekend or public holiday)")
	}
	in["number_of_days"] = days
	emp, typ := asInt(rec["employee_id"]), asInt(rec["holiday_status_id"])
	var other string
	if db.QueryRow(`SELECT request_date_from||' → '||request_date_to FROM hr_leave WHERE employee_id=? AND id<>? AND state NOT IN ('refuse','cancel')
		AND request_date_from<=? AND request_date_to>=? LIMIT 1`, emp, id, to.Format(dayLayout), from.Format(dayLayout)).Scan(&other) == nil {
		return fmt.Errorf("this employee already has time off in this period (%s)", other)
	}
	if !e.has(gLeaveOfficer) {
		var md string
		if db.QueryRow("SELECT name FROM hr_leave_mandatory_day WHERE start_date<=? AND end_date>=? LIMIT 1", to.Format(dayLayout), from.Format(dayLayout)).Scan(&md) == nil {
			return fmt.Errorf("you cannot take time off on a mandatory day (%s)", md)
		}
	}
	var needs, tname string
	db.QueryRow("SELECT IFNULL(requires_allocation,'yes'), name FROM hr_leave_type WHERE id=?", typ).Scan(&needs, &tname)
	if needs == "yes" {
		allocated := allocatedDays(emp, typ, from)
		var used float64
		db.QueryRow("SELECT IFNULL(SUM(number_of_days),0) FROM hr_leave WHERE employee_id=? AND holiday_status_id=? AND id<>? AND state IN ('confirm','validate1','validate')", emp, typ, id).Scan(&used)
		if left := allocated - used; days > left+1e-9 {
			return fmt.Errorf("not enough %s: %s available, %s requested", tname, fmtDays(math.Max(0, left)), fmtDays(days))
		}
	}
	return nil
}

func fmtDays(d float64) string {
	s := strconv.FormatFloat(d, 'f', -1, 64)
	if d == 1 {
		return s + " day"
	}
	return s + " days"
}

func allocationConstraint(_ *Env, _ int64, rec, in map[string]any) error {
	from, ok := parseDay(rec["date_from"])
	if !ok {
		return nil
	}
	if to, ok := parseDay(rec["date_to"]); ok && to.Before(from) {
		return errors.New("the start date of the allocation must be before its end date")
	}
	if fmt.Sprint(rec["allocation_type"]) == "accrual" {
		if !truthy(rec["accrual_plan_id"]) {
			return errors.New("an accrual allocation needs an accrual plan")
		}
		return nil
	}
	if num(rec["number_of_days"]) <= 0 {
		return errors.New("the number of allocated days must be positive")
	}
	return nil
}

// accruedDays: days earned by an accrual allocation from its start date until `at`.
func accruedDays(plan int64, start, at time.Time) float64 {
	var added, capDays float64
	var freq string
	if db.QueryRow("SELECT IFNULL(added_value,0), IFNULL(frequency,'monthly'), IFNULL(maximum_leave,0) FROM hr_leave_accrual_plan WHERE id=?", plan).Scan(&added, &freq, &capDays) != nil || at.Before(start) {
		return 0
	}
	months := (at.Year()-start.Year())*12 + int(at.Month()) - int(start.Month())
	if at.Day() < start.Day() {
		months--
	}
	periods := months
	if freq == "yearly" {
		periods = months / 12
	}
	d := float64(max(periods, 0)) * added
	if capDays > 0 && d > capDays {
		d = capDays
	}
	return d
}

// allocationDays: the days an allocation row gives (accrual ones as earned until today).
func allocationDays(row map[string]any) float64 {
	if fmt.Sprint(row["allocation_type"]) == "accrual" {
		start, ok := parseDay(row["date_from"])
		if !ok {
			return 0
		}
		at := time.Now()
		if end, ok := parseDay(row["date_to"]); ok && end.Before(at) {
			at = end
		}
		return accruedDays(asInt(row["accrual_plan_id"]), start, at)
	}
	return num(row["number_of_days"])
}

func computeAllocation(row map[string]any) {
	if fmt.Sprint(row["allocation_type"]) == "accrual" {
		row["number_of_days"] = allocationDays(row)
	}
}

// allocatedDays: approved allocations of the employee for the type valid on day `at`.
func allocatedDays(emp, typ int64, at time.Time) float64 {
	rows, err := db.Query(`SELECT allocation_type, number_of_days, date_from, date_to, accrual_plan_id FROM hr_leave_allocation
		WHERE employee_id=? AND holiday_status_id=? AND state='validate' AND date_from<=? AND (IFNULL(date_to,'')='' OR date_to>=?)`,
		emp, typ, at.Format(dayLayout), at.Format(dayLayout))
	if err != nil {
		return 0
	}
	list := scanRows(rows)
	rows.Close()
	total := 0.0
	for _, r := range list {
		total += allocationDays(r)
	}
	return total
}

// ---- dashboard and balance ----

type leaveCard struct {
	TypeID     int64   `json:"type_id"`
	Name       string  `json:"name"`
	Color      int64   `json:"color"`
	Requires   bool    `json:"requires_allocation"`
	Allocated  float64 `json:"allocated"`
	Taken      float64 `json:"taken"`
	Planned    float64 `json:"planned"`
	Available  float64 `json:"available"`
	ValidUntil string  `json:"valid_until,omitempty"`
	Accrual    bool    `json:"accrual,omitempty"`
}

func leaveCards(emp int64) []leaveCard {
	cards := []leaveCard{}
	today := time.Now()
	rows, err := db.Query("SELECT id, name, IFNULL(color,0), IFNULL(requires_allocation,'yes')='yes' FROM hr_leave_type WHERE IFNULL(active,1)=1 ORDER BY id")
	if err != nil {
		return cards
	}
	for rows.Next() {
		var c leaveCard
		rows.Scan(&c.TypeID, &c.Name, &c.Color, &c.Requires)
		cards = append(cards, c)
	}
	rows.Close()
	out := cards[:0]
	for _, c := range cards {
		yearStart := fmt.Sprintf("%d-01-01", today.Year())
		db.QueryRow("SELECT IFNULL(SUM(number_of_days),0) FROM hr_leave WHERE employee_id=? AND holiday_status_id=? AND state='validate'"+
			map[bool]string{true: "", false: " AND request_date_from>='" + yearStart + "'"}[c.Requires], emp, c.TypeID).Scan(&c.Taken)
		db.QueryRow("SELECT IFNULL(SUM(number_of_days),0) FROM hr_leave WHERE employee_id=? AND holiday_status_id=? AND state IN ('confirm','validate1')", emp, c.TypeID).Scan(&c.Planned)
		if c.Requires {
			c.Allocated = allocatedDays(emp, c.TypeID, today)
			if c.Allocated == 0 && c.Taken == 0 && c.Planned == 0 {
				continue // like Odoo: allocation types the employee has nothing for are not shown
			}
			c.Available = math.Max(0, c.Allocated-c.Taken-c.Planned)
			db.QueryRow(`SELECT IFNULL(MAX(date_to),''), MAX(allocation_type='accrual') FROM hr_leave_allocation WHERE employee_id=? AND holiday_status_id=? AND state='validate'
				AND date_from<=? AND (IFNULL(date_to,'')='' OR date_to>=?)`, emp, c.TypeID, today.Format(dayLayout), today.Format(dayLayout)).Scan(&c.ValidUntil, &c.Accrual)
		}
		out = append(out, c)
	}
	return out
}

func timeOffRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/time-off-dashboard", auth(guard("hr.leave", "read", timeOffDashboard)))
	mux.HandleFunc("GET /api/leave-balance", auth(guard("hr.leave.allocation", "read", leaveBalance)))
}

func myEmployee(e *Env) int64 {
	var id int64
	db.QueryRow("SELECT id FROM hr_employee WHERE user_id=? ORDER BY id LIMIT 1", e.UID).Scan(&id)
	return id
}

func timeOffDashboard(w http.ResponseWriter, r *http.Request) {
	e := envOf(r)
	emp := myEmployee(e)
	officer := e.has(gLeaveOfficer)
	if v, _ := strconv.ParseInt(r.URL.Query().Get("employee"), 10, 64); v > 0 && (officer || v == emp) {
		emp = v
	}
	type day struct {
		Name string `json:"name"`
		From string `json:"date_from"`
		To   string `json:"date_to"`
	}
	type person struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	}
	out := struct {
		Employee   person      `json:"employee"`
		Employees  []person    `json:"employees"`
		Officer    bool        `json:"officer"`
		Cards      []leaveCard `json:"cards"`
		Holidays   []day       `json:"holidays"`
		Mandatory  []day       `json:"mandatory"`
		ToApprove  int         `json:"to_approve"`
		AllocToApp int         `json:"allocations_to_approve"`
	}{Employees: []person{}, Holidays: []day{}, Mandatory: []day{}, Officer: officer}
	out.Employee.ID = emp
	db.QueryRow("SELECT name FROM hr_employee WHERE id=?", emp).Scan(&out.Employee.Name)
	out.Cards = leaveCards(emp)
	if officer {
		if rows, err := db.Query("SELECT id, name FROM hr_employee WHERE IFNULL(active,1)=1 ORDER BY name"); err == nil {
			for rows.Next() {
				var p person
				rows.Scan(&p.ID, &p.Name)
				out.Employees = append(out.Employees, p)
			}
			rows.Close()
		}
		db.QueryRow("SELECT COUNT(*) FROM hr_leave WHERE state='confirm'").Scan(&out.ToApprove)
		db.QueryRow("SELECT COUNT(*) FROM hr_leave_allocation WHERE state='confirm'").Scan(&out.AllocToApp)
	}
	for _, q := range []struct {
		sql string
		dst *[]day
	}{{"SELECT name, date_from, date_to FROM resource_calendar_leaves ORDER BY date_from", &out.Holidays},
		{"SELECT name, start_date, end_date FROM hr_leave_mandatory_day ORDER BY start_date", &out.Mandatory}} {
		if rows, err := db.Query(q.sql); err == nil {
			for rows.Next() {
				var d day
				rows.Scan(&d.Name, &d.From, &d.To)
				*q.dst = append(*q.dst, d)
			}
			rows.Close()
		}
	}
	jsonOut(w, 200, out)
}

// leaveBalance: allocated / taken / planned / left per employee and allocation type (officers see
// everybody, employees themselves only).
func leaveBalance(w http.ResponseWriter, r *http.Request) {
	e := envOf(r)
	type cell struct {
		Allocated float64 `json:"allocated"`
		Taken     float64 `json:"taken"`
		Planned   float64 `json:"planned"`
		Left      float64 `json:"left"`
	}
	type line struct {
		ID         int64            `json:"id"`
		Name       string           `json:"name"`
		Department string           `json:"department"`
		Cells      map[string]*cell `json:"cells"`
	}
	type typ struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	}
	out := struct {
		Types []typ   `json:"types"`
		Lines []*line `json:"lines"`
	}{[]typ{}, []*line{}}
	if rows, err := db.Query("SELECT id, name FROM hr_leave_type WHERE IFNULL(active,1)=1 AND IFNULL(requires_allocation,'yes')='yes' ORDER BY id"); err == nil {
		for rows.Next() {
			var t typ
			rows.Scan(&t.ID, &t.Name)
			out.Types = append(out.Types, t)
		}
		rows.Close()
	}
	cond, args := "IFNULL(e.active,1)=1", []any{}
	if !e.has(gLeaveOfficer) {
		cond += " AND e.user_id=?"
		args = append(args, e.UID)
	}
	rows, err := db.Query("SELECT e.id, e.name, IFNULL(d.name,'') FROM hr_employee e LEFT JOIN hr_department d ON d.id=e.department_id WHERE "+cond+" ORDER BY e.name", args...)
	if err != nil {
		jsonOut(w, 500, map[string]string{"error": err.Error()})
		return
	}
	for rows.Next() {
		l := &line{Cells: map[string]*cell{}}
		rows.Scan(&l.ID, &l.Name, &l.Department)
		out.Lines = append(out.Lines, l)
	}
	rows.Close()
	today := time.Now()
	for _, l := range out.Lines {
		for _, t := range out.Types {
			c := &cell{Allocated: allocatedDays(l.ID, t.ID, today)}
			db.QueryRow("SELECT IFNULL(SUM(CASE WHEN state='validate' THEN number_of_days END),0), IFNULL(SUM(CASE WHEN state IN ('confirm','validate1') THEN number_of_days END),0) FROM hr_leave WHERE employee_id=? AND holiday_status_id=?",
				l.ID, t.ID).Scan(&c.Taken, &c.Planned)
			c.Left = c.Allocated - c.Taken - c.Planned
			l.Cells[strconv.FormatInt(t.ID, 10)] = c
		}
	}
	jsonOut(w, 200, out)
}

// seedTimeOff: yearly allocations, an accrual plan, an allocation request, public holidays and a
// mandatory day (stock count at year end), plus some time off already taken.
func seedTimeOff(tx *sql.Tx) {
	q := func(s string, a ...any) {
		if _, err := tx.Exec(s, a...); err != nil {
			panic(fmt.Sprintf("seed time off: %v\n%s", err, s))
		}
	}
	y := time.Now().Year()
	ys, ye := fmt.Sprintf("%d-01-01", y), fmt.Sprintf("%d-12-31", y)
	q(`UPDATE hr_leave_type SET color=CASE id WHEN 1 THEN 4 WHEN 2 THEN 1 WHEN 3 THEN 10 ELSE 8 END`)
	q(`INSERT INTO hr_leave_accrual_plan(id,name,added_value,frequency,maximum_leave,time_off_type_id,active) VALUES (1,'Cuti Tahunan Karyawan Baru (1 hari/bulan)',1,'monthly',12,1,1)`)
	for emp := 1; emp <= 13; emp++ {
		q(`INSERT INTO hr_leave_allocation(name,employee_id,holiday_status_id,allocation_type,number_of_days,date_from,date_to,state,approver_id) VALUES (?,?,1,'regular',12,?,?,'validate',1)`,
			fmt.Sprintf("Cuti Tahunan %d", y), emp, ys, ye)
	}
	q(`INSERT INTO hr_leave_allocation(name,employee_id,holiday_status_id,allocation_type,accrual_plan_id,number_of_days,date_from,state,approver_id) VALUES ('Cuti Tahunan (accrual)',14,1,'accrual',1,0,?,'validate',1)`,
		fmt.Sprintf("%d-06-01", y))
	q(`INSERT INTO hr_leave_allocation(name,employee_id,holiday_status_id,allocation_type,number_of_days,date_from,date_to,state,approver_id) VALUES ('Lembur stock opname',6,3,'regular',2,?,?,'validate',1)`, ys, ye)
	q(`INSERT INTO hr_leave_allocation(name,employee_id,holiday_status_id,allocation_type,number_of_days,date_from,date_to,state,notes) VALUES ('Lembur produksi akhir pekan',10,3,'regular',3,?,?,'confirm','Lembur 2 Sabtu bulan November')`, ys, ye)
	for _, h := range [][2]string{{"01-01", "Tahun Baru Masehi"}, {"05-01", "Hari Buruh Internasional"}, {"06-01", "Hari Lahir Pancasila"}, {"08-17", "Hari Kemerdekaan RI"}, {"12-25", "Hari Raya Natal"}} {
		for _, yr := range []int{y, y + 1} {
			d := fmt.Sprintf("%d-%s", yr, h[0])
			q(`INSERT INTO resource_calendar_leaves(name,date_from,date_to) VALUES (?,?,?)`, h[1], d, d)
		}
	}
	q(`INSERT INTO hr_leave_mandatory_day(name,start_date,end_date,color) VALUES ('Stock Opname Akhir Tahun',?,?,2)`, fmt.Sprintf("%d-12-30", y), fmt.Sprintf("%d-12-31", y))
	q(`INSERT INTO hr_leave(employee_id,holiday_status_id,request_date_from,request_date_to,number_of_days,name,state) VALUES
		(6,1,?,?,3,'Pulang kampung','validate'),(1,1,?,?,2,'Liburan keluarga','validate'),(3,1,?,?,1,'Urusan pribadi','validate')`,
		fmt.Sprintf("%d-10-14", y), fmt.Sprintf("%d-10-16", y), fmt.Sprintf("%d-08-10", y), fmt.Sprintf("%d-08-11", y), fmt.Sprintf("%d-11-06", y), fmt.Sprintf("%d-11-06", y))
}
