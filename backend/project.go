package main

// Project (Odoo 19 project): task stages per project, stage/state bookkeeping, project
// counters, and demo projects with tasks.

import (
	"database/sql"
	"fmt"
	"time"
)

// default stages of a new project (Odoo creates them with the project)
var defaultTaskStages = []struct {
	name string
	fold bool
}{{"New", false}, {"In Progress", false}, {"Done", true}, {"Cancelled", true}}

func init() {
	writeHooks["project.project"] = func(id int64, before, _ map[string]any) {
		if before == nil {
			createDefaultStages(db, id)
		}
	}
	writeHooks["project.task"] = taskSync
	viewModel["projects"] = "project.project"
	viewModel["tasks"] = "project.task"
}

func createDefaultStages(x execer, project int64) {
	var n int
	x.QueryRow("SELECT COUNT(*) FROM project_task_type WHERE project_id=?", project).Scan(&n)
	if n > 0 {
		return
	}
	for i, st := range defaultTaskStages {
		x.Exec("INSERT INTO project_task_type(name,sequence,project_id,fold) VALUES(?,?,?,?)", st.name, i+1, project, st.fold)
	}
}

// taskSync: a task always sits in a stage of its own project; date_last_stage_update follows
// stage changes; closing states set date_end and the personal stage, like Odoo.
func taskSync(id int64, before, _ map[string]any) {
	var project, stage sql.NullInt64
	var state string
	db.QueryRow("SELECT project_id, stage_id, IFNULL(state,'') FROM project_task WHERE id=?", id).Scan(&project, &stage, &state)
	if project.Valid {
		var ok int
		db.QueryRow("SELECT COUNT(*) FROM project_task_type WHERE id=? AND project_id=?", stage.Int64, project.Int64).Scan(&ok)
		if !stage.Valid || ok == 0 {
			createDefaultStages(db, project.Int64)
			db.QueryRow("SELECT id FROM project_task_type WHERE project_id=? ORDER BY sequence, id LIMIT 1", project.Int64).Scan(&stage)
			db.Exec("UPDATE project_task SET stage_id=? WHERE id=?", stage, id)
		}
	} else if stage.Valid {
		db.Exec("UPDATE project_task SET stage_id=NULL WHERE id=?", id) // private task
	}
	if before == nil || asInt(before["stage_id"]) != stage.Int64 {
		db.Exec("UPDATE project_task SET date_last_stage_update=? WHERE id=?", nowStr(), id)
	}
	prev, _ := before["state"].(string)
	if state != prev {
		switch state {
		case "1_done":
			db.Exec("UPDATE project_task SET date_end=?, personal_stage='done' WHERE id=?", nowStr(), id)
		case "1_canceled":
			db.Exec("UPDATE project_task SET date_end=?, personal_stage='cancel' WHERE id=?", nowStr(), id)
		default:
			if prev == "1_done" || prev == "1_canceled" {
				db.Exec("UPDATE project_task SET date_end=NULL, personal_stage='inbox' WHERE id=?", id)
			}
		}
	}
}

func computeProject(row map[string]any) {
	var all, open int
	db.QueryRow("SELECT COUNT(*), IFNULL(SUM(CASE WHEN state NOT IN ('1_done','1_canceled') THEN 1 ELSE 0 END),0) FROM project_task WHERE project_id=? AND IFNULL(active,1)=1", row["id"]).Scan(&all, &open)
	row["task_count"] = fmt.Sprint(all)
	row["open_task_count"] = fmt.Sprint(open)
}

func seedProject(tx *sql.Tx) {
	q := func(s string, a ...any) {
		if _, err := tx.Exec(s, a...); err != nil {
			panic(fmt.Sprintf("seed project: %v\n%s", err, s))
		}
	}
	d := func(days int) string { return time.Now().AddDate(0, 0, days).Format("2006-01-02") }
	q(`INSERT INTO project_project(id,name,user_id,partner_id,date_start,date,label_tasks,privacy_visibility,color,is_favorite,last_update_status,tag_names,sequence,active) VALUES
		(1,'Registrasi BPOM Produk Baru',1,NULL,?,?,'Tasks','employees',4,1,'on_track','Regulatory',1,1),
		(2,'Validasi Proses Produksi',1,NULL,?,?,'Tasks','employees',10,0,'at_risk','Production, QA',2,1),
		(3,'Peluncuran Varian Rasa Jahe',8,2,?,?,'Tasks','employees',2,1,'to_define','Marketing',3,1)`,
		d(-15), d(60), d(-10), d(45), d(-3), d(90))
	for p := int64(1); p <= 3; p++ {
		createDefaultStages(tx, p)
	}
	stage := func(project int64, name string) int64 {
		var id int64
		tx.QueryRow("SELECT id FROM project_task_type WHERE project_id=? AND name=?", project, name).Scan(&id)
		return id
	}
	type task struct {
		name              string
		project           int64
		stage             string
		user              any
		deadline          int
		state, prio, tags string
		color             int
		hours             float64
		personal          string
	}
	tasks := []task{
		{"Siapkan dossier registrasi", 1, "In Progress", 1, 4, "01_in_progress", "1", "Dokumen", 0, 16, "week"},
		{"Review label kemasan", 1, "In Progress", 3, 2, "03_approved", "0", "Label", 3, 4, "today"},
		{"Uji klaim khasiat", 1, "New", 7, 20, "01_in_progress", "0", "Lab", 0, 24, "month"},
		{"Submit e-registrasi BPOM", 1, "New", 1, 30, "01_in_progress", "1", "Dokumen", 0, 6, "later"},
		{"Kumpulkan sertifikat halal bahan", 1, "Done", 4, -5, "1_done", "0", "Dokumen", 0, 8, "done"},
		{"Uji stabilitas 3 batch", 2, "In Progress", 7, 30, "01_in_progress", "0", "Lab, QA", 6, 40, "month"},
		{"Kualifikasi mesin filling", 2, "In Progress", 6, -2, "02_changes_requested", "1", "Mesin", 1, 12, "today"},
		{"Protokol validasi pembersihan", 2, "New", 7, 10, "01_in_progress", "0", "QA", 0, 10, "week"},
		{"Laporan validasi batch 1", 2, "Done", 6, -8, "1_done", "0", "QA", 0, 6, "done"},
		{"Riset preferensi rasa konsumen", 3, "New", 8, 14, "01_in_progress", "0", "Riset", 0, 20, "week"},
		{"Desain kemasan varian jahe", 3, "New", 3, 21, "01_in_progress", "1", "Desain", 9, 12, "month"},
		{"Hitung HPP varian baru", 3, "In Progress", 2, 7, "01_in_progress", "0", "Costing", 0, 6, "week"},
	}
	for i, t := range tasks {
		res, err := tx.Exec(`INSERT INTO project_task(name,project_id,stage_id,user_id,date_deadline,state,priority,tag_names,color,allocated_hours,personal_stage,sequence,date_last_stage_update,active)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,1)`, t.name, t.project, stage(t.project, t.stage), t.user, d(t.deadline), t.state, t.prio, t.tags, t.color, t.hours, t.personal, i+1, nowStr())
		if err != nil {
			panic(err)
		}
		if t.state == "1_done" {
			id, _ := res.LastInsertId()
			tx.Exec("UPDATE project_task SET date_end=? WHERE id=?", nowStr(), id)
		}
	}
	// a private task (no project), only visible to its assignee
	q(`INSERT INTO project_task(name,user_id,date_deadline,state,priority,personal_stage,active) VALUES ('Follow up vendor bahan baku',4,?,'01_in_progress','0','today',1)`, d(0))
}
