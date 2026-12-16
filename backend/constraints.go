package main

// Model constraints checked before a create / update is written (Odoo @api.constrains and the
// onchange-computed values that go with them). A constraint sees the record as it will be
// (stored values merged with the incoming ones) and may set computed values in `in`.

import "strings"

var constraints = map[string]func(e *Env, id int64, rec, in map[string]any) error{}

func checkConstraints(md *Model, e *Env, id int64, in map[string]any) error {
	c := constraints[md.Name]
	if c == nil {
		return nil
	}
	rec := map[string]any{}
	if id > 0 {
		if rows, err := db.Query("SELECT * FROM "+table(md.Name)+" WHERE id=?", id); err == nil {
			if d := scanRows(rows); len(d) > 0 {
				rec = d[0]
			}
			rows.Close()
		}
	}
	for k, v := range in {
		rec[k] = v
	}
	return c(e, id, rec, in)
}

// meToken: the value "me" in an f_ filter stands for the current user (res.users fields) or the
// current user's employee (hr.employee fields), e.g. f_employee_id=me for "My Time Off".
func meToken(md *Model, field, v string, e *Env) any {
	if v != "me" || e == nil {
		return v
	}
	for _, f := range md.Fields {
		if f.Name != field {
			continue
		}
		switch strings.TrimSpace(f.Relation) {
		case "res.users":
			return e.UID
		case "hr.employee":
			var emp int64
			db.QueryRow("SELECT id FROM hr_employee WHERE user_id=? ORDER BY id LIMIT 1", e.UID).Scan(&emp)
			return emp
		}
	}
	return v
}
