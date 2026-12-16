package main

import (
	"fmt"
	"log"
	"os"
	"strings"
)

// seed loads configuration mirrored from the live instance plus a small demo dataset.
func seed() {
	var n int
	db.QueryRow("SELECT COUNT(*) FROM res_users").Scan(&n)
	if n > 0 {
		return
	}
	seedAccounting()
	q := func(s string) {
		if _, err := db.Exec(s); err != nil {
			log.Fatalf("seed: %v\n%s", err, s)
		}
	}
	list := func(tbl, col string, vals ...string) {
		var rows []string
		for _, v := range vals {
			rows = append(rows, "('"+strings.ReplaceAll(v, "'", "''")+"')")
		}
		q("INSERT INTO " + tbl + "(" + col + ") VALUES " + strings.Join(rows, ","))
	}

	seedUsers()
	if tx, err := db.Begin(); err == nil {
		seedSecurity(tx)
		seedExtra(tx)
		seedCRM(tx)
		if err := tx.Commit(); err != nil {
			log.Fatal(err)
		}
	}
	q(`INSERT INTO crm_team(id,name,user_id,alias_name,use_leads,use_opportunities,invoiced_target,color,sequence,active) VALUES
		(1,'Sales',1,'sales',1,1,25000000,0,1,1),(2,'Distribusi Apotek',8,'apotek',0,1,15000000,4,2,1)`)
	q(`INSERT INTO crm_team_member(crm_team_id,user_id,active) VALUES (1,1,1),(1,3,1),(2,8,1),(2,3,1)`)
	// company settings as on the live instance: periodic valuation, anglo-saxon, STJ journal
	db.Exec(`INSERT INTO res_company(id,name,inventory_valuation,inventory_period,anglo_saxon_accounting,account_stock_journal_id,account_stock_valuation_id)
		VALUES (1,'PT Herbatech Innopharma Industry','periodic','manual',1,?,?)`, journalStock, accID(db, "11300180"))
	q(`INSERT INTO product_pricelist(id,name,currency) VALUES (1,'Default IDR pricelist','IDR')`)
	q(`INSERT INTO account_payment_term(name,days) VALUES ('Immediate Payment',0),('15 Days',15),('21 Days',21),('30 Days',30),('45 Days',45),
		('End of Following Month',60),('10 Days after End of Next Month',70),('30% Now, Balance 60 Days',60),('2/7 Net 30',30),('90 days, on the 10th',90)`)
	q(`INSERT INTO account_tax(id,name,type_tax_use,amount,price_include) VALUES
		(1,'11%','purchase',11,0),(2,'0%','sale',0,0),(3,'0% EXEMPT','sale',0,0),(4,'0% EXEMPT','purchase',0,0),(5,'0%','purchase',0,0),
		(6,'Include 11%','sale',11,1),(7,'Include 11%','purchase',11,1),(8,'Include 12%','purchase',12,1),
		(9,'12% (Non-Luxury Good)','sale',11,0),(10,'12% (Non-Luxury Good)','purchase',11,0),(11,'12% Pemungut PPN (Non-Luxury Good)','sale',11,0),
		(12,'12% Pemungut PPN','sale',12,0),(13,'20% Pemungut PPN (STLG)','sale',20,0),(14,'0% EXPORT','sale',0,0),(15,'20% (STLG)','purchase',20,0),
		(16,'12% NCR','purchase',0,0),(17,'12% IM','purchase',11,0)`)
	list("uom_uom", "name", "Minutes", "mm", "ml", "g", "cm", "in³", "in", "fl oz (US)", "oz", "ft²", "Hours", "ft", "lb", "yd", "qt (US)", "Days",
		"Units", "Pcs", "m", "m²", "Liter", "kg", "Botol", "Roll", "KWH", "gal (US)", "Pack of 6", "km", "mi", "m³", "ft³", "t", "Dozens")
	list("product_category", "name", "All", "All / Expenses", "All / Saleable", "All / Saleable / Booking Fees", "All / WIP", "All/ Opex", "FG Retur",
		"Finished Goods", "Goods", "Jasa Maklon", "Manufacture Equipment", "Office Equipment", "Packaging Materials", "Raw Materials", "Services", "Spare Part")
	// costing config read from the live instance: name, method, stock, income, expense, production accounts
	for _, c := range [][6]string{
		{"All", "standard", "11300180", "63110120", "63110120", ""},
		{"All / Expenses", "standard", "11300180", "41000010", "51000010", ""},
		{"All / Saleable", "standard", "11300180", "41000010", "51000010", ""},
		{"All / Saleable / Booking Fees", "standard", "11300180", "41000010", "51000010", ""},
		{"All / WIP", "fifo", "11300102", "41000010", "51000010", ""},
		{"All/ Opex", "standard", "11300180", "43000010", "63110070", ""},
		{"FG Retur", "fifo", "11300115", "51000010", "51000010", ""},
		{"Finished Goods", "fifo", "11300101", "41000010", "51000010", "11300101"},
		{"Goods", "standard", "11300180", "41000010", "51000010", ""},
		{"Jasa Maklon", "fifo", "11300110", "41000010", "51000010", ""},
		{"Manufacture Equipment", "standard", "11300180", "12210050", "12210050", ""},
		{"Office Equipment", "standard", "11300180", "12210030", "12210030", ""},
		{"Packaging Materials", "fifo", "11300104", "41000010", "11300104", "11300104"},
		{"Raw Materials", "fifo", "11300103", "41000010", "51000010", "11300103"},
		{"Services", "standard", "11300180", "41000010", "51000010", ""},
		{"Spare Part", "standard", "11300180", "51000050", "51000050", ""},
	} {
		acc := func(code string) any {
			if code == "" {
				return nil
			}
			return accID(db, code)
		}
		db.Exec(`UPDATE product_category SET property_cost_method=?,property_valuation='real_time',property_stock_valuation_account_id=?,
			property_account_income_categ_id=?,property_account_expense_categ_id=?,property_stock_account_production_cost_id=? WHERE name=?`,
			c[1], acc(c[2]), acc(c[3]), acc(c[4]), acc(c[5]), c[0])
	}
	q(`INSERT INTO stock_warehouse(id,name,code) VALUES (1,'PT Herbatech Innopharma Industry','WH'),(2,'Gudang Raw Material','WHRM'),
		(3,'Gudang Packaging Material','WHPM'),(4,'Gudang Finish Good','WHFG'),(5,'Produksi Utama','PROD1'),(6,'Machines & Inventory','MIN'),
		(7,'Gudang Work Equipment','GWE'),(8,'Gudang Return','Retur')`)
	q(`INSERT INTO stock_location(id,name,usage,warehouse_id) VALUES
		(1,'WH/Stock','internal',1),(2,'Partners/Vendors','supplier',NULL),(3,'Partners/Customers','customer',NULL),
		(4,'Virtual Locations/Inventory adjustment','inventory',NULL),(5,'Virtual Locations/Production','production',NULL),
		(6,'WHRM/Karantina','internal',2),(7,'WHRM/Stock','internal',2),(8,'WHRM/Reject','internal',2),
		(9,'WHPM/Karantina','internal',3),(10,'WHPM/Stock','internal',3),(11,'WHPM/Reject','internal',3),
		(12,'WHFG/Karantina','internal',4),(13,'WHFG/Stock','internal',4),(14,'WHFG/DO2','internal',4),(15,'QC/STOCK','internal',NULL),
		(16,'PROD1/Raw Material','internal',5),(17,'PROD1/Manufacturing Ruahan','internal',5),(18,'PROD1/Primary','internal',5),
		(19,'PROD1/Secondary','internal',5),(20,'PROD1/Reject','internal',5),(21,'PROD1/Produksi Primary & Secondary','internal',5),
		(22,'PROD1/Produksi Ruahan & Primary','internal',5),(23,'Retur/Karantina','internal',8),(24,'Retur/Stock','internal',8),
		(25,'Retur/FG Stock','internal',8),(26,'MIN/Stock','internal',6),(27,'Physical Locations/Subcontracting Location','internal',NULL)`)
	// virtual scrap locations with their valuation accounts, and the production location on Interim Stock (as on the live instance)
	for _, l := range []struct {
		id        int
		name, acc string
	}{{28, "Virtual Locations/Scrap/ MO", "51000120"}, {29, "Virtual Locations/Scrap/ Sample Produk QC", "51000120"},
		{30, "Virtual Locations/Scrap/ Sample Produk R&D", "63110070"}, {31, "Virtual Locations/Scrap/ Loss Inventory", "51000150"}} {
		db.Exec("INSERT INTO stock_location(id,name,usage,scrap_location,valuation_account_id) VALUES(?,?,'inventory',1,?)", l.id, l.name, accID(db, l.acc))
	}
	db.Exec("UPDATE stock_location SET valuation_account_id=? WHERE id=?", accID(db, accInterim), locProd)

	// 42 operation types, same order as the live instance: code, name, warehouse, src, dst, sequence prefix
	types := []struct {
		code, name   string
		wh, src, dst int
		prefix       string
	}{
		{"internal", "Internal Transfers", 1, 1, 1, "WH/INT/WHRM/"},
		{"internal", "WHPM/Karantina > QC/Stock", 3, 9, 15, "WHPM/INT/"},
		{"internal", "PROD1/Sekunder >WHFG/Karantina", 5, 18, 12, "WHFG/IN/"},
		{"incoming", "Receipts", 2, 2, 6, "WHRM/IN/"},
		{"incoming", "Receipts", 1, 2, 1, "WH/IN/"},
		{"incoming", "Receipts", 3, 2, 9, "WHPM/IN/"},
		{"internal", "FG Retur Karantina to Retur Stock", 8, 23, 24, "WH/INT-RET-Karantina to Stock/"},
		{"outgoing", "Delivery Orders", 1, 1, 3, "WH/OUT/"},
		{"internal", "WHPM/Karantina > Vendor", 3, 10, 2, "WHPM/INT/"},
		{"internal", "Supply FG Rework", 8, 24, 17, "WH/FG Ret-Prod/"},
		{"mrp_operation", "Manufacturing", 1, 1, 1, "WH/MO/"},
		{"internal", "WHPM/Karantina >WHPM/Stock", 3, 9, 10, "WHPM/INT/"},
		{"internal", "FG Rework to FG Stock", 8, 19, 25, "Retur/FG Rework-Stock/"},
		{"outgoing", "Resupply Subcontractor", 1, 1, 27, "WH/RES/"},
		{"internal", "WHPM/Stock > WHPM/Karantina", 3, 10, 9, "WHPM/INT/"},
		{"outgoing", "Delivery Orders", 8, 24, 3, "Retur/OUT/"},
		{"internal", "WHPM/Stock >Primary & Secondary", 3, 10, 21, "WHPM/INT/"},
		{"internal", "Internal Transfers", 8, 24, 24, "Retur/INT/"},
		{"incoming", "Receipts", 2, 2, 6, "WHRM/IN/"},
		{"outgoing", "Delivery Orders", 4, 13, 3, "WHFG/OUT/"},
		{"incoming", "Receipts", 6, 2, 26, "MIN/IN/"},
		{"internal", "Internal Transfers", 6, 26, 26, "MIN/INT/"},
		{"outgoing", "Delivery Orders", 6, 26, 3, "MIN/OUT/"},
		{"internal", "WHRM/Karantina > QC/Stock", 2, 6, 15, "WH/INT/WHRM/"},
		{"internal", "WHRM/Karantina > Vendor", 2, 7, 2, "WH/INT/WHRM/"},
		{"internal", "WHRM/Karantina >WHRM/Stock", 2, 6, 7, "WHPM/INT/"},
		{"internal", "WHRM/Stock > WHRM/Karantina", 2, 7, 6, "WHPM/INT/"},
		{"internal", "WHRM/Stock > Ruahan&Primary", 2, 7, 22, "WHPM/INT/"},
		{"internal", "WHFG/Karantina >WHFG/Stock", 4, 12, 13, "WHFG/INT/"},
		{"internal", "WHFG/Karantina >PROD/Secondary", 4, 12, 19, "WHFG/INT/"},
		{"mrp_operation", "Manufacturing - Ruahan", 5, 16, 17, "PROD1/RUAHAN/%Y/"},
		{"mrp_operation", "Manufacturing - Secondary Packaging", 5, 18, 19, "PROD1/SEKUNDER/%Y/"},
		{"mrp_operation", "Manufacturing - Primary Packaging", 5, 17, 18, "PROD1/PRIMER/%Y/"},
		{"internal", "PROD1/Primary >WHPM/Stock", 5, 18, 10, "WHFG/INT/"},
		{"internal", "PROD1/Primary > Reject", 5, 18, 20, "WHFG/INT/"},
		{"internal", "WHFG/STOCK > WHFG/DO2", 4, 13, 14, "WHFG/INT/"},
		{"internal", "QC Release (Karantina > Stock)", 2, 6, 7, "WHRM/QCR/"},
		{"internal", "QC Release (Karantina > Stock)", 3, 9, 10, "WHPM/QCR/"},
		{"internal", "Pindah ke REJECT (Reject Parsial)", 2, 7, 8, "WHRM/RJT/"},
		{"internal", "Pindah ke REJECT (Reject Parsial)", 3, 10, 11, "WHPM/RJT/"},
		{"outgoing", "Retur ke Vendor Asal", 2, 8, 2, "WHRM/RTV/"},
		{"outgoing", "Retur ke Vendor Asal", 3, 11, 2, "WHPM/RTV/"},
	}
	whName := map[int]string{1: "PT Herbatech Innopharma Industry", 2: "Gudang Raw Material", 3: "Gudang Packaging Material", 4: "Gudang Finish Good",
		5: "Produksi Utama", 6: "Machines & Inventory", 7: "Gudang Work Equipment", 8: "Gudang Return"}
	for i, t := range types {
		db.Exec(`INSERT INTO stock_picking_type(id,name,complete_name,code,warehouse_id,default_location_src_id,default_location_dest_id,sequence_prefix)
			VALUES(?,?,?,?,?,?,?,?)`, i+1, t.name, whName[t.wh]+": "+t.name, t.code, t.wh, t.src, t.dst, t.prefix)
	}

	wcs := []string{"Mixing Eyebost", "Filling Eyebost", "Sekunder Eyebost", "Mixing Waji Herbal Oil", "Filling Waji Herbal Oil", "Sekunder Waji Herbal Oil",
		"Mixing Vitameal", "Filling Vitameal", "Sekunder Vitameal", "Mixing Diabalance", "Mixing Eyebost Pro", "Mixing Vitameal Less Sugar", "Filling Vitummy",
		"Mixing Vitummy", "Mixing VITASMA KIDS", "Filling VITASMA KIDS", "Mixing Vitasma", "Filling Vitasma", "Filling Diabalance", "Sekunder Diabalance",
		"Sekunder Vitasma", "Sekunder VITASMA KIDS", "Sekunder Vitummy", "Filling Vitameal Less Sugar", "Sekunder Vitameal Less Sugar",
		"Mixing Waji Herbal Oil Travel Size", "Filling Waji Herbal Oil Travel Size", "Sekunder Waji Herbal Oil Travel Size",
		"Mixing Vitameal Active Balance", "Filling Vitameal Active Balance", "Sekunder Vitameal Active Balance"}
	for _, w := range wcs {
		db.Exec("INSERT INTO mrp_workcenter(name,time_efficiency) VALUES(?,100)", w)
	}
	q(`INSERT INTO quality_alert_team(id,name) VALUES (1,'Main Quality Team')`)

	// ---- demo data ----
	q(`INSERT INTO res_partner(id,company_type,name,email,phone,city,country,vat,l10n_id_pkp,parent_id) VALUES
		(1,'company','PT Herbatech Innopharma Industry','info@herbatech.example','021-555-0100','Jakarta','Indonesia','01.234.567.8-901.000',1,NULL),
		(2,'company','Apotek Sehat Sentosa','order@sehat.example','022-555-0111','Bandung','Indonesia','',0,NULL),
		(3,'person','Budi Santoso','budi@example.com','0812-0000-0001','Bandung','Indonesia','',0,2),
		(4,'company','CV Tani Rempah Nusantara','sales@tanirempah.example','0274-555-0123','Yogyakarta','Indonesia','',1,NULL),
		(5,'company','PT Susu Murni Indonesia','sales@susumurni.example','031-555-0190','Surabaya','Indonesia','',1,NULL)`)
	// uom ids: g 4, Units 17, Pcs 18, kg 22; categories: WIP 5, Finished Goods 8, Jasa Maklon 10, Packaging 13, Raw 14
	q(`INSERT INTO product_template(id,name,default_code,type,is_storable,tracking,categ_id,uom_id,list_price,standard_price,taxes_id,supplier_taxes_id,sale_ok,purchase_ok,use_expiration_date) VALUES
		(1,'Vitameal Active Balance','FG-VAB','consu',1,'lot',8,18,85000,42000,9,NULL,1,0,1),
		(2,'Vitameal Active Balance Ruahan','WIP-VAB-R','consu',1,'lot',5,22,0,60000,NULL,NULL,0,0,1),
		(3,'Vitameal Active Balance Primer','WIP-VAB-P','consu',1,'lot',5,18,0,3500,NULL,NULL,0,0,1),
		(4,'Susu Bubuk Full Cream','RM-SUSU','consu',1,'lot',14,22,0,95000,NULL,1,0,1,1),
		(5,'Gula Pasir','RM-GULA','consu',1,'lot',14,22,0,17000,NULL,1,0,1,1),
		(6,'Sachet Vitameal 30g','PM-SCH-30','consu',1,'none',13,18,0,250,NULL,1,0,1,0),
		(7,'Dusbox Vitameal','PM-DUS-VAB','consu',1,'none',13,18,0,1800,NULL,1,0,1,0),
		(8,'Jasa Maklon','SRV-MAKLON','service',0,'none',10,17,15000000,0,9,NULL,1,0,0)`)
	// BoMs: Ruahan (type 31) -> Primer (type 33) -> Finished good (type 32)
	q(`INSERT INTO mrp_bom(id,product_tmpl_id,product_qty,product_uom_id,code,type,picking_type_id,consumption,produce_delay) VALUES
		(1,2,100,22,'BOM-VAB-RUAHAN','normal',31,'warning',2),(2,3,1000,18,'BOM-VAB-PRIMER','normal',33,'warning',3),(3,1,100,18,'BOM-VAB','normal',32,'warning',2)`)
	q(`INSERT INTO mrp_bom_line(bom_id,product_id,product_qty,product_uom_id) VALUES
		(1,4,70,22),(1,5,30,22),(2,2,30,22),(2,6,1000,18),(3,3,1000,18),(3,7,100,18)`)
	q(`INSERT INTO mrp_routing_workcenter(bom_id,name,workcenter_id,time_cycle) VALUES
		(1,'Penimbangan Bahan',29,30),(1,'Mixing',29,120),(2,'Filling',30,240),(2,'Inspeksi Visual',30,30),(3,'Sekunder',31,60)`)
	q(`INSERT INTO stock_lot(name,product_id,x_status_qc,expiration_date,create_date) VALUES
		('SUSU-2611A',4,'release','2027-11-01','2026-11-20 09:00:00'),('GULA-2611A',5,'release','2028-05-01','2026-11-20 09:05:00'),
		('SUSU-2612Q',4,'karantina','2027-12-01','2026-12-12 10:00:00'),('VAB-2611A',1,'release','2028-11-01','2026-11-28 14:00:00')`)
	// locations: 6 WHRM/Karantina, 7 WHRM/Stock, 10 WHPM/Stock, 13 WHFG/Stock, 16 PROD1/Raw Material, 17 PROD1/Manufacturing Ruahan, 18 PROD1/Primary
	q(`INSERT INTO stock_quant(product_id,location_id,lot_name,quantity) VALUES
		(4,7,'SUSU-2611A',360),(5,7,'GULA-2611A',240),(4,6,'SUSU-2612Q',200),(4,16,'SUSU-2611A',140),(5,16,'GULA-2611A',60),
		(6,17,'',5000),(7,18,'',1000),(1,13,'VAB-2611A',300),(6,10,'',20000),(7,10,'',5000)`)

	y := fmt.Sprint(2026)
	q(`INSERT INTO sale_order(id,name,create_date,partner_id,date_order,pricelist_id,payment_term_id,user_id,team_id,warehouse_id,picking_policy,
		amount_untaxed,amount_tax,amount_total,state,invoice_status) VALUES
		(1,'SO-00001/HERBATECH/12/` + y + `','2026-12-10 10:02:00',2,'2026-12-10 10:10:00',1,1,3,1,4,'direct',4250000,467500,4717500,'sale','to invoice'),
		(2,'SO-00002/HERBATECH/12/` + y + `','2026-12-12 09:14:00',3,'2026-12-12 09:14:00',1,4,8,2,4,'direct',850000,93500,943500,'draft','no')`)
	q(`INSERT INTO sale_order_line(order_id,product_id,name,product_uom_qty,qty_delivered,qty_invoiced,product_uom_id,price_unit,tax_id,price_subtotal,price_tax) VALUES
		(1,1,'Vitameal Active Balance',50,0,0,18,85000,9,4250000,467500),(2,1,'Vitameal Active Balance',10,0,0,18,85000,9,850000,93500)`)
	q(`INSERT INTO stock_picking(id,name,picking_type_id,picking_type_code,partner_id,location_id,location_dest_id,scheduled_date,origin,state,priority,move_type) VALUES
		(1,'WHFG/OUT/00001',20,'outgoing',2,13,3,'2026-12-11 08:00:00','SO-00001/HERBATECH/12/` + y + `','assigned','0','direct')`)
	q(`INSERT INTO stock_move(picking_id,product_id,name,lot_name,product_uom_qty,quantity,product_uom,location_id,location_dest_id,state) VALUES
		(1,1,'Vitameal Active Balance','VAB-2611A',50,0,18,13,3,'assigned')`)
	q(`INSERT INTO purchase_order(id,priority,name,partner_id,date_order,date_planned,picking_type_id,user_id,amount_untaxed,amount_tax,amount_total,state,invoice_status) VALUES
		(1,'0','PO-001/HERBATECH/12/` + y + `',5,'2026-12-13 11:00:00','2026-12-20 09:00:00',4,1,19000000,2090000,21090000,'draft','no')`)
	q(`INSERT INTO purchase_order_line(order_id,product_id,name,product_qty,qty_received,qty_invoiced,product_uom_id,price_unit,tax_id,price_subtotal,price_tax) VALUES
		(1,4,'Susu Bubuk Full Cream',200,0,0,22,95000,1,19000000,2090000)`)
	q(`INSERT INTO mrp_production(id,priority,name,date_start,product_id,product_qty,product_uom_id,bom_id,picking_type_id,location_src_id,location_dest_id,user_id,state) VALUES
		(1,'0','PROD1/RUAHAN/` + y + `/00001','2026-12-15 08:00:00',2,100,22,1,31,16,17,1,'draft')`)
	q(`INSERT INTO quality_point(name,title,product_id,picking_type_id,user_id,measure_on,test_type,norm,norm_unit,tolerance_min,tolerance_max,team_id,note) VALUES
		('QCP00001','Uji Organoleptik Bahan Baku',NULL,4,1,'operation','passfail',NULL,'',NULL,NULL,1,'Cek warna, bau, dan kemasan sesuai spesifikasi.'),
		('QCP00002','Kadar Air Ruahan',2,31,1,'operation','measure',5,'%',0,7,1,'Moisture analyzer, maksimum 7%.'),
		('QCP00003','Uji Mikrobiologi Produk Jadi',NULL,32,1,'operation','passfail',NULL,'',NULL,NULL,1,'ALT dan kapang/khamir sesuai standar BPOM.')`)
	seedOpeningValuation()
	seedManufacturing()
	seedActivities()
}

// seedUsers: the administrator (all apps as Administrator, like the live admin) and one demo
// user per role. Demo password: "demo"; admin password: ADMIN_PASSWORD or "admin".
func seedUsers() {
	adminPw := os.Getenv("ADMIN_PASSWORD")
	if adminPw == "" {
		adminPw = "admin"
	}
	type demo struct {
		id                 int
		name, login, roles string
	}
	all := "role_sales=23 role_project=52 role_appointment=44 role_inventory=67 role_purchase=60 role_mrp=83 role_quality=90 role_maintenance=1 " +
		"role_accounting=28 role_bank=1 role_employees=40 role_timeoff=106 role_payroll=97 role_planning=50 role_surveys=42 role_canned=1 " +
		"role_dashboard=1 role_sign=48 role_products=1 role_contact=1 role_export=1 role_admin=4 x_multi_company=1"
	users := []demo{
		{1, "Administrator", "admin", all},
		{2, "Finance Officer", "finance", "role_accounting=28 role_bank=1 role_contact=1 role_export=1"},
		{3, "Sales Staff", "sales", "role_sales=21 role_contact=1"},
		{4, "Purchasing Staff", "purchase", "role_purchase=59 role_contact=1"},
		{5, "Warehouse Staff", "gudang", "role_inventory=66"},
		{6, "Production Staff", "produksi", "role_mrp=82"},
		{7, "QC Analyst", "qc", "role_quality=90"},
		{8, "Sales Manager", "salesmgr", "role_sales=23 role_contact=1 role_export=1"},
	}
	for _, u := range users {
		pw := "demo"
		if u.id == 1 {
			pw = adminPw
		}
		cols := []string{"id", "name", "login", "email", "user_type", "active", "password"}
		vals := []any{u.id, u.name, u.login, u.login + "@herbatech.example", "internal", 1, hashPassword(pw)}
		for _, kv := range strings.Fields(u.roles) {
			k, v, _ := strings.Cut(kv, "=")
			cols = append(cols, k)
			vals = append(vals, v)
		}
		ph := strings.TrimRight(strings.Repeat("?,", len(cols)), ",")
		if _, err := db.Exec("INSERT INTO res_users("+strings.Join(cols, ",")+") VALUES("+ph+")", vals...); err != nil {
			log.Fatal(err)
		}
	}
}
