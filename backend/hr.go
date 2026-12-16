package main

// Employees (Odoo 19 hr): presence status, direct reports and department statistics used by the
// employee kanban / hierarchy and the department kanban; a fuller demo organisation.

import (
	"database/sql"
	"fmt"
	"time"
)

func init() {
	viewModel["employees"] = "hr.employee"
	viewModel["departments"] = "hr.department"
}

// computeEmployee: hr_presence_state like Odoo (absent when on approved time off today; present
// for employees with a user; undetermined otherwise) and the number of direct reports.
func computeEmployee(row map[string]any) {
	today := time.Now().Format("2006-01-02")
	var off int
	var typ sql.NullString
	db.QueryRow(`SELECT COUNT(*), MAX(t.name) FROM hr_leave l LEFT JOIN hr_leave_type t ON t.id=l.holiday_status_id
		WHERE l.employee_id=? AND l.state='validate' AND l.request_date_from<=? AND l.request_date_to>=?`, row["id"], today, today).Scan(&off, &typ)
	switch {
	case off > 0:
		row["presence_state"] = "absent"
		row["leave_type_today"] = typ.String
	case truthy(row["user_id"]):
		row["presence_state"] = "present"
	default:
		row["presence_state"] = "undetermined"
	}
	var n int
	db.QueryRow("SELECT COUNT(*) FROM hr_employee WHERE parent_id=? AND IFNULL(active,1)=1", row["id"]).Scan(&n)
	row["child_count"] = n
}

// computeDepartment: employees, absent today and time off requests to approve.
func computeDepartment(row map[string]any) {
	today := time.Now().Format("2006-01-02")
	var total, absent, toApprove int
	db.QueryRow("SELECT COUNT(*) FROM hr_employee WHERE department_id=? AND IFNULL(active,1)=1", row["id"]).Scan(&total)
	db.QueryRow(`SELECT COUNT(DISTINCT l.employee_id) FROM hr_leave l JOIN hr_employee e ON e.id=l.employee_id
		WHERE e.department_id=? AND l.state='validate' AND l.request_date_from<=? AND l.request_date_to>=?`, row["id"], today, today).Scan(&absent)
	db.QueryRow(`SELECT COUNT(*) FROM hr_leave l JOIN hr_employee e ON e.id=l.employee_id WHERE e.department_id=? AND l.state='confirm'`, row["id"]).Scan(&toApprove)
	row["total_employee"] = total
	row["absence_of_today"] = absent
	row["leave_to_approve_count"] = toApprove
}

// seedOrganisation: department managers, a three-level hierarchy and fictitious employees.
func seedOrganisation(tx *sql.Tx) {
	q := func(s string, a ...any) {
		if _, err := tx.Exec(s, a...); err != nil {
			panic(fmt.Sprintf("seed hr: %v\n%s", err, s))
		}
	}
	q(`INSERT INTO hr_employee(id,name,job_title,work_email,work_phone,department_id,user_id,employee_type,category_names,work_location_name,active) VALUES
		(8,'Sales Manager','Sales Manager','salesmgr@herbatech.example','+62 21 555 0108',5,8,'employee','Manajemen','Kantor Pusat',1),
		(9,'Dewi Lestari','Supervisor Produksi','dewi@herbatech.example','+62 21 555 0109',2,NULL,'employee','Manajemen, CPOTB','Pabrik',1),
		(10,'Agus Pratama','Operator Mixing','agus@herbatech.example',NULL,2,NULL,'worker','CPOTB','Pabrik',1),
		(11,'Siti Rahmawati','Analis Mikrobiologi','siti@herbatech.example',NULL,3,NULL,'employee','Lab','Pabrik',1),
		(12,'Rudi Hartono','Staff Gudang','rudi@herbatech.example',NULL,4,NULL,'worker',NULL,'Gudang',1),
		(13,'Maya Anggraini','Sales Executive','maya@herbatech.example','+62 21 555 0113',5,NULL,'employee',NULL,'Kantor Pusat',1),
		(14,'Fajar Nugroho','Operator Filling','fajar@herbatech.example',NULL,2,NULL,'trainee','CPOTB','Pabrik',1)`)
	// hierarchy: director > department heads > staff
	for emp, boss := range map[int]int{2: 1, 4: 1, 5: 1, 7: 1, 8: 1, 9: 1, 3: 8, 13: 8, 6: 9, 10: 9, 14: 9, 11: 7, 12: 5} {
		q("UPDATE hr_employee SET parent_id=?, coach_id=? WHERE id=?", boss, boss, emp)
	}
	for dept, mgr := range map[int]int{1: 1, 2: 9, 3: 7, 4: 5, 5: 8, 6: 2, 7: 4} {
		q("UPDATE hr_department SET manager_id=? WHERE id=?", mgr, dept)
	}
	q("UPDATE hr_department SET parent_id=1 WHERE id>1")
	q(`UPDATE hr_employee SET work_location_name='Kantor Pusat' WHERE work_location_name IS NULL AND id IN (1,2,3,4)`)
	q(`UPDATE hr_employee SET work_location_name='Pabrik' WHERE work_location_name IS NULL`)
	q(`UPDATE hr_employee SET category_names='Manajemen' WHERE id IN (1,2,4,5,7) AND category_names IS NULL`)
	// someone on approved time off today, so presence and department absences show up
	today := time.Now().Format("2006-01-02")
	q(`INSERT INTO hr_leave(employee_id,holiday_status_id,request_date_from,request_date_to,number_of_days,name,state) VALUES (11,1,?,?,2,'Cuti keluarga','validate')`,
		today, time.Now().AddDate(0, 0, 1).Format("2006-01-02"))
}
