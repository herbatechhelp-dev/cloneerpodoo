# Reporting: Pivot & Graph

Tiruan view `pivot` dan `graph` Odoo 19. Tersedia di semua model (tombol ▦ dan 📊 di samping List/Kanban) dan menjadi tampilan default menu Reporting.

## Backend: `GET /api/group/{model}`

Setara `read_group`: `groupby=field,date_field:month&measures=a,b` + filter list biasa (`q`, `f_<field>=...`).

- Group by field tersimpan: select, many2one, boolean, date/datetime (`:day`, `:week`, `:month`, `:quarter`, `:year`).
- Measure: field angka tersimpan, dijumlahkan (SUM), plus jumlah record. Probabilitas / harga satuan ditampilkan sebagai rata-rata.
- Access rights dan record rules sama dengan list (mis. sales hanya menghitung opportunity miliknya).

## Pivot

- Klik header baris/kolom: pilih field untuk expand (hanya header yang diklik yang terbuka, seperti Odoo); klik lagi untuk collapse.
- **Measures** (multi), **⇄ Flip axis**, **⤢ Expand all**, **⇩ Download** (CSV), urutkan dengan klik judul measure.
- Klik sel: drill-down ke list dengan filter grup tersebut (untuk grup non-tanggal).

## Graph

- Bar (stacked / berdampingan), Line, Pie; satu measure; maksimal dua group by (sumbu X + seri).
- Tooltip saat hover, legend untuk ≥ 2 seri, urutkan naik/turun, total di toolbar, klik batang/titik/irisan untuk drill-down.
- Palet kategorikal tetap (8 warna, divalidasi untuk latar hitam dan buta warna); seri ke-9 dst. digabung menjadi "Other".

## Default menu Reporting

| Menu | View | Default |
|---|---|---|
| CRM > Reporting > Pipeline | Graph bar | Stage × Count |
| CRM > Reporting > Leads | Pivot | Salesperson × Stage, Expected Revenue + Count |
| Sales > Reporting > Sales | Graph bar | Order Date: Month × Untaxed |
| Sales > Reporting > Salespersons | Graph bar | Salesperson × Untaxed |
| Sales > Reporting > Products | Pivot | Product, Quantity + Amount |
| Sales > Reporting > Customers | Pivot | Customer × Order Date: Month |
| Purchase > Reporting > Purchase | Graph bar | Order Deadline: Month × Untaxed |
| Accounting > Management > Invoice Analysis | Graph line | Invoice Date: Month × Untaxed |
| Inventory > Reporting > Moves Analysis | Pivot | Product × Status, Demand |
| Quality > Reporting | Graph pie / Pivot | Status; Team × Stage |
| Time Off > Reporting | Pivot / Graph pie | Employee × Type; Type, Days |
| Project > Tasks Analysis | Pivot | Project × Status |
| Maintenance > Requests Analysis | Graph bar | Stage |
| Employees > Reporting | Graph bar | Department |
