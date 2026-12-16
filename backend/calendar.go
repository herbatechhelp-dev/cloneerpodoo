package main

// Calendar (Odoo calendar.event): meeting defaults and demo meetings spread around today so the
// calendar view has something to show in every scale.

import (
	"database/sql"
	"fmt"
	"time"
)

func init() {
	writeHooks["calendar.event"] = eventSync
}

// at: a datetime n days from today at hour h (half hours with h like 9.5).
func at(days int, h float64) string {
	d := time.Now().AddDate(0, 0, days)
	t := time.Date(d.Year(), d.Month(), d.Day(), int(h), int((h-float64(int(h)))*60), 0, 0, time.Local)
	return t.Format("2006-01-02 15:04:05")
}

// eventSync: an event without an end lasts one hour; an all-day event spans whole days.
func eventSync(id int64, _, _ map[string]any) {
	var start, stop string
	var allday bool
	db.QueryRow("SELECT IFNULL(start,''), IFNULL(stop,''), IFNULL(allday,0) FROM calendar_event WHERE id=?", id).Scan(&start, &stop, &allday)
	if start == "" {
		return
	}
	s, err := time.ParseInLocation("2006-01-02 15:04:05", pad(start), time.Local)
	if err != nil {
		return
	}
	e, err := time.ParseInLocation("2006-01-02 15:04:05", pad(stop), time.Local)
	if stop == "" || err != nil || !e.After(s) {
		e = s.Add(time.Hour)
		if allday {
			e = s
		}
	}
	if allday {
		s = time.Date(s.Year(), s.Month(), s.Day(), 0, 0, 0, 0, time.Local)
		e = time.Date(e.Year(), e.Month(), e.Day(), 23, 59, 59, 0, time.Local)
	}
	db.Exec("UPDATE calendar_event SET start=?, stop=? WHERE id=?", s.Format("2006-01-02 15:04:05"), e.Format("2006-01-02 15:04:05"), id)
}

// pad accepts "YYYY-MM-DD", "YYYY-MM-DDTHH:MM" and "YYYY-MM-DD HH:MM" from the UI.
func pad(s string) string {
	if len(s) >= 10 && len(s) < 19 {
		if len(s) == 10 {
			s += " 00:00"
		}
		s = s[:10] + " " + s[11:]
		if len(s) == 16 {
			s += ":00"
		}
	}
	return s
}

func seedCalendar(tx *sql.Tx) {
	type ev struct {
		name     string
		day      int
		from, to float64
		user     int
		loc      string
		allday   bool
		tags     string
	}
	evs := []ev{
		{"Rapat produksi mingguan", 0, 9, 10, 1, "Ruang Meeting", false, "Internal"},
		{"Audit internal CPOTB", 2, 13, 16, 1, "Pabrik", false, "Audit"},
		{"Presentasi produk ke apotek mitra", 1, 10, 11.5, 3, "Kantor Pelanggan", false, "Customer Meeting"},
		{"Negosiasi harga bahan baku", -1, 14, 15, 4, "Online", false, "Vendor"},
		{"Review jadwal produksi", 3, 8, 9, 6, "Ruang Produksi", false, "Internal"},
		{"Kunjungan distributor", -3, 9, 12, 8, "Surabaya", false, "Customer Meeting"},
		{"Training GMP karyawan baru", 5, 0, 0, 1, "Aula", true, "Training"},
		{"Rapat target penjualan Q1", 7, 15, 16.5, 8, "Ruang Meeting", false, "Internal"},
		{"Follow up klinik kecantikan", -6, 11, 11.5, 3, "Telepon", false, "Customer Meeting"},
		{"Stock opname bulanan", 10, 0, 0, 6, "Gudang", true, "Internal"},
	}
	for _, e := range evs {
		start, stop := at(e.day, e.from), at(e.day, e.to)
		if e.allday {
			start, stop = at(e.day, 0), at(e.day, 23.99)
		}
		if _, err := tx.Exec(`INSERT INTO calendar_event(name,start,stop,allday,user_id,location,show_as,privacy,categ_names) VALUES(?,?,?,?,?,?,'busy','public',?)`,
			e.name, start, stop, e.allday, e.user, e.loc, e.tags); err != nil {
			panic(fmt.Sprintf("seed calendar: %v", err))
		}
	}
}
