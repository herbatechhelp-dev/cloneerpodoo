# Sales Teams dashboard (seperti Odoo 19)

Menu **CRM › Sales › Teams** dan **Sales › Orders › Sales Teams** membuka route `v/sales-teams`. Isinya kanban satu kartu per tim (`crm.team`).

## Isi kartu

| Bagian | Isi | Klik membuka |
|---|---|---|
| Header | Nama tim, alias email, avatar anggota, menu ⋮ | Nama → pipeline tim |
| Tombol utama | **Pipeline** (atau **Quotations** bila tim tidak memakai pipeline) | Pipeline CRM dengan facet "Sales Team: …" |
| Open Opportunities | Jumlah dan total expected revenue peluang aktif yang belum won/lost | Pipeline tim + "Open Opportunities" |
| Overdue Opportunities | Peluang aktif dengan Expected Closing yang sudah lewat (merah bila > 0) | Pipeline tim + "Overdue Opportunities" |
| Unassigned Leads | Lead (type `lead`) tanpa salesperson; hanya tampil bila tim memakai Leads | List Leads tim |
| Quotations | SO draft/sent beserta total | List quotation tim |
| Orders to Invoice | SO dengan `invoice_status = to invoice` | List SO tim |
| Invoicing <bulan> | Invoice customer yang sudah *posted* bulan ini (untaxed, dikurangi credit note) dibandingkan `invoiced_target`, dalam progress bar | List invoice tim |
| Pipeline: New Opportunities | Grafik batang jumlah peluang baru per minggu, 5 minggu terakhir (Senin s.d. Minggu), dengan tooltip per batang. Bila semuanya kosong, ditampilkan sebagai "Sample data" abu-abu. | List peluang tim |

Menu ⋮ berisi:
- **View:** Pipeline, Leads, Quotations, Sales Orders, To Invoice.
- **Reporting:** Pipeline (graph), Sales (graph), Invoices.
- Pilihan warna kartu dan **Configuration** (form tim).

Target invoice dapat diubah langsung di kartu: klik angka target, atau "Click to define an invoicing target". Ini hanya tersedia untuk user yang punya hak tulis.

## Backend

- Endpoint `GET /api/team-dashboard` ada di `backend/sales_team.go`.
  - Setiap angka dihitung dengan **record rule pemanggil**, seperti `read_group` Odoo. Contoh: user "Sales: Own Documents" hanya menghitung peluang dan SO miliknya sendiri.
  - Model yang tidak boleh dibaca user tidak muncul di kartunya.
- `crm.team` mendapat field `alias_name`, `use_leads`, `use_opportunities`, `invoiced_target`, `color`, `sequence`, `active`, serta `member_ids` (o2m).
- Model baru `crm.team.member` (`crm_team_id`, `user_id`, `active`).
  - Hak akses: baca untuk internal user, tulis untuk Sales Administrator.
  - Menu: Configuration › Teams Members (mode debug).
- Invoice yang dibuat dari SO sekarang mewarisi `team_id` dari SO, seperti di Odoo.
- Seed:
  - Tim **Sales** (target Rp 25 juta) dan **Distribusi Apotek** (target Rp 15 juta), masing-masing dengan anggotanya.
  - Dua lead belum ter-assign.
  - Tanggal pembuatan peluang demo disebar ke beberapa minggu terakhir agar grafik terisi.

## Uji yang dilakukan

- **Endpoint per user:**
  - `admin` melihat angka penuh.
  - `sales` hanya melihat angka dari dokumennya sendiri.
  - `gudang` tidak mendapat statistik CRM (tidak punya akses `crm.lead`).
- **Invoice:** invoice dari SO1 yang diposting langsung menambah "Invoicing" tim Sales menjadi 17% dari target.
- **Hak akses target:** user `sales` ditolak saat mengubah `invoiced_target`.
- **Browser:**
  - Kartu, tooltip grafik, dan ubah target berjalan.
  - Tautan Open Opportunities membuka pipeline terfilter (2 peluang, Rp 415 juta, sesuai kartu).
  - Tautan Quotations membuka list terfilter.
