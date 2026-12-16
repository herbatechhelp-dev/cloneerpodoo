package main

// read_group for the pivot and graph views: GROUP BY stored fields (dates by day / week /
// month / quarter / year), SUM of numeric measures plus the record count, with the same
// record rules and filters as the list.

import (
	"database/sql"
	"fmt"
	"net/http"
	"strings"
	"time"
)

type groupRow struct {
	Keys   []any              `json:"keys"`
	Labels []string           `json:"labels"`
	Sums   map[string]float64 `json:"sums"`
	Count  int                `json:"count"`
}

var dateFmt = map[string]string{
	"day":     "substr(%s,1,10)",
	"week":    "strftime('%%Y-W%%W',%s)",
	"month":   "substr(%s,1,7)",
	"year":    "substr(%s,1,4)",
	"quarter": "substr(%[1]s,1,4)||'-Q'||((CAST(substr(%[1]s,6,2) AS INTEGER)+2)/3)",
}

// groupExpr validates "field" or "date_field:interval" and returns its SQL expression.
func groupExpr(md *Model, spec string) (string, *Field, string, error) {
	name, interval, _ := strings.Cut(spec, ":")
	f := findField(md, name)
	if f == nil || f.Computed || f.Type == "one2many" || f.Type == "text" {
		return "", nil, "", fmt.Errorf("cannot group by %q", spec)
	}
	if f.Type == "date" || f.Type == "datetime" {
		if interval == "" {
			interval = "month"
		}
		pat, ok := dateFmt[interval]
		if !ok {
			return "", nil, "", fmt.Errorf("unknown interval %q", interval)
		}
		return fmt.Sprintf(pat, name), f, interval, nil
	}
	return name, f, "", nil
}

func groupLabel(f *Field, interval string, v any, names map[string]map[int64]string) string {
	if v == nil || v == "" {
		return "None"
	}
	switch f.Type {
	case "many2one":
		if n := names[f.Relation][asInt(v)]; n != "" {
			return n
		}
		return fmt.Sprint(v)
	case "select":
		for _, o := range f.Options {
			if o.Value == fmt.Sprint(v) {
				return o.Label
			}
		}
	case "bool":
		if truthy(v) {
			return "Yes"
		}
		return "No"
	case "date", "datetime":
		s := fmt.Sprint(v)
		switch interval {
		case "month":
			if t, err := time.Parse("2006-01", s); err == nil {
				return t.Format("January 2006")
			}
		case "day":
			if t, err := time.Parse("2006-01-02", s); err == nil {
				return t.Format("02 Jan 2006")
			}
		case "week":
			if y, w, ok := strings.Cut(s, "-W"); ok {
				return "W" + w + " " + y
			}
		}
		return s
	}
	return fmt.Sprint(v)
}

func groupHandler(w http.ResponseWriter, r *http.Request) {
	md := modelOr404(w, r)
	if md == nil {
		return
	}
	e := envOf(r)
	if deny(w, e.check(md, 0, "read")) {
		return
	}
	var exprs []string
	var fields []*Field
	var intervals []string
	for _, spec := range strings.Split(r.URL.Query().Get("groupby"), ",") {
		if spec == "" {
			continue
		}
		ex, f, iv, err := groupExpr(md, spec)
		if err != nil {
			jsonOut(w, 400, map[string]string{"error": err.Error()})
			return
		}
		exprs, fields, intervals = append(exprs, ex), append(fields, f), append(intervals, iv)
	}
	var measures []string
	for _, m := range strings.Split(r.URL.Query().Get("measures"), ",") {
		if f := findField(md, m); f != nil && !f.Computed && (f.Type == "float" || f.Type == "int") {
			measures = append(measures, m)
		}
	}
	where, args := listWhere(md, e, r)
	sel := []string{"COUNT(*)"}
	for _, m := range measures {
		sel = append(sel, "IFNULL(SUM("+m+"),0)")
	}
	for i, ex := range exprs {
		sel = append(sel, ex+" AS g"+fmt.Sprint(i))
	}
	q := "SELECT " + strings.Join(sel, ", ") + " FROM " + table(md.Name) + where
	if len(exprs) > 0 {
		var gs []string
		for i := range exprs {
			gs = append(gs, "g"+fmt.Sprint(i))
		}
		q += " GROUP BY " + strings.Join(gs, ", ") + " ORDER BY " + strings.Join(gs, ", ")
	}
	rows, err := db.Query(q, args...)
	if err != nil {
		jsonOut(w, 500, map[string]string{"error": err.Error()})
		return
	}
	defer rows.Close()
	out := []groupRow{}
	ids := map[string]map[int64]bool{} // many2one ids to label
	for rows.Next() {
		var count int
		sums := make([]sql.NullFloat64, len(measures))
		keys := make([]any, len(exprs))
		dest := []any{&count}
		for i := range sums {
			dest = append(dest, &sums[i])
		}
		for i := range keys {
			dest = append(dest, &keys[i])
		}
		if err := rows.Scan(dest...); err != nil {
			jsonOut(w, 500, map[string]string{"error": err.Error()})
			return
		}
		g := groupRow{Keys: keys, Labels: []string{}, Sums: map[string]float64{}, Count: count}
		for i, m := range measures {
			g.Sums[m] = sums[i].Float64
		}
		for i, f := range fields {
			if b, ok := keys[i].([]byte); ok {
				keys[i] = string(b)
			}
			if f.Type == "many2one" && keys[i] != nil {
				if ids[f.Relation] == nil {
					ids[f.Relation] = map[int64]bool{}
				}
				ids[f.Relation][asInt(keys[i])] = true
			}
		}
		out = append(out, g)
	}
	names := map[string]map[int64]string{}
	for rel, set := range ids {
		rm := findModel(rel)
		if rm == nil {
			continue
		}
		names[rel] = map[int64]string{}
		for id := range set {
			var n sql.NullString
			db.QueryRow("SELECT "+rm.NameField+" FROM "+table(rel)+" WHERE id=?", id).Scan(&n)
			names[rel][id] = n.String
		}
	}
	for i := range out {
		for j, f := range fields {
			out[i].Labels = append(out[i].Labels, groupLabel(f, intervals[j], out[i].Keys[j], names))
		}
	}
	jsonOut(w, 200, out)
}
