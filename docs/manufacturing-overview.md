# Manufacturing Overview (seperti Odoo 19)

Menu **Manufacturing › Overview** membuka route `v/mrp-overview`. Isinya satu kartu per operation type manufaktur (`stock.picking.type` dengan `code = mrp_operation`), mengikuti dashboard operation type di Odoo.

## Isi kartu

| Bagian | Isi | Klik membuka |
|---|---|---|
| Header | Nama operation type dan warehouse | Semua MO operation type itu |
| Tombol utama | **N To Process**: MO berstatus Confirmed, In Progress, atau To Close | List MO tersebut |
| Waiting | MO terbuka yang komponennya *Not Available* di lokasi sumber | List MO tersebut |
| Late | MO Confirmed yang planned start-nya sudah lewat tetapi belum dimulai | List MO tersebut |
| In Progress / To Close / Draft | Jumlah per status, hanya tampil bila ada | List MO tersebut |
| Grafik "Orders by planned start" | MO terbuka per kelompok Before, Yesterday, Today, Tomorrow, After | List MO kelompok itu |

Warna batang grafik:
- **Merah** hanya bila kelompok itu berisi MO yang terlambat, dan label sumbunya ikut merah. MO yang sedang berjalan tidak dianggap terlambat.
- **Biru** untuk kelompok lainnya.
- Arahkan kursor ke batang untuk melihat tooltip jumlahnya.

Menu ⋮ berisi:
- **View:** All, To Process, Waiting, Late, In Progress.
- **New:** Manufacturing Order, dengan operation type sudah terisi.
- **Reporting:** pivot Production Analysis (produk × status) dan grafik MO per minggu.

List yang dibuka dari angka memakai facet bernama sesuai angkanya, misalnya "Late". Facet ini memfilter `id` MO yang sama persis dengan yang dihitung, jadi isi list selalu cocok dengan angka di kartu.

## Backend

- Endpoint `GET /api/mrp-overview` ada di `backend/mrp_overview.go`.
  - Operation type dan MO dibaca dengan record rule pemanggil.
  - Status komponen memakai `componentStatus` yang sama dengan kolom Component Status di list MO.
- Seed `seedManufacturing` menambah 5 MO dan menjalankan aksi `moConfirm` / `moStart` yang asli, sehingga komponen dan work order ikut terbentuk:
  - Ruahan: 1 terlambat, 1 sedang berjalan, 1 draft.
  - Primary Packaging: 1 hari ini.
  - Secondary Packaging: 1 besok.
  - MO packaging menunggu komponen dari tahap sebelumnya.

## Uji yang dilakukan

- **Endpoint (admin):**
  - Ruahan: To Process 2, Late 1, In Progress 1, Draft 2.
  - Primary dan Secondary Packaging: masing-masing To Process 1 dan Waiting 1.
  - User `produksi` mendapat angka yang sama.
- **Browser:**
  - Kartu dan grafik tampil; batang Yesterday (MO yang sedang berjalan) berwarna biru, bukan merah.
  - Tautan Late membuka list berisi tepat 1 MO dengan facet "Late".
