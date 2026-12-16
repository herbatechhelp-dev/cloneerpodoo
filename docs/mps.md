# Master Production Schedule (seperti Odoo 19)

Menu **Manufacturing › Planning › Master Production Schedule** dan **Inventory › Operations › Procurement › Master Production Schedule** (`v/mps`, khusus Manufacturing Administrator, sama seperti di instance asli) menampilkan rencana produksi dan pembelian per periode.

## Layar

- **Satu blok per produk dan gudang.** Judul blok memuat:
  - produk, gudang, route (Buy/Manufacture), lead time, trigger (Manual/Automated/Never);
  - Safety Stock Target, Min, Max, dan vendor;
  - tombol **Replenish** dan ⚙ untuk membuka form pengaturan.
- **Kolom periode**: **Month** (12 bulan, bawaan), **Week** (12 minggu ISO), atau **Day** (14 hari). Pilihan disimpan di browser.
- **Baris per blok** (sembunyikan atau tampilkan lewat **Rows ▾**):

| Baris | Isi |
|---|---|
| Starting Inventory | Periode pertama: stok di tangan (lokasi internal, kecuali Reject). Periode berikutnya: Forecasted Inventory periode sebelumnya. |
| − Forecasted Demand | **Diisi planner** (bisa diedit) |
| − Indirect Demand Forecast | Kebutuhan komponen dari rencana produk induk yang belum diluncurkan, dihitung lewat BoM. Tooltip menyebut produk induknya. |
| Actual Demand | Komponen MO yang sudah Confirmed/In Progress/To Close (menurut tanggal mulai MO) dan pengiriman yang belum selesai. Yang terlambat dihitung di periode pertama. |
| + Suggested Replenishment | Saran sistem, **bisa diedit**. Nilai ketikan ditandai biru; ↺ mengembalikan ke saran. |
| Actual Replenishment | RFQ/PO terbuka (menurut tanggal kedatangan) dan MO terbuka (menurut tanggal mulai) |
| = Forecasted Inventory | Starting − demand + Suggested Replenishment. Merah bila minus, kuning bila di bawah target. |

- **Warna sel Suggested Replenishment** (hanya untuk periode dalam lead time):

| Warna | Arti |
|---|---|
| Hijau | Belum diluncurkan |
| Oranye | Sebagian sudah diluncurkan |
| Merah | Yang diluncurkan lebih banyak dari saran |
| Abu-abu | Sudah diluncurkan |

- **Filter To Replenish**: hanya produk yang masih perlu diluncurkan.
- **Tombol atas**:
  - **Replenish**: untuk produk yang dicentang, atau semua bila tidak ada yang dicentang.
  - **Add a Product**: membuka form baru.

## Perhitungan (`backend/mps.go`)

- **Demand** = max(Forecasted, Actual) + Indirect. Forecast "terpakai" oleh order nyata, sehingga tidak dihitung dua kali.
- **Suggested Replenishment**:
  - Rumusnya: target − (starting − demand).
  - Bila hasilnya ≤ 0, saran = 0.
  - Bila lebih kecil dari Minimum to Replenish, dinaikkan ke minimum. Bila lebih besar dari maksimum, dipotong di maksimum.
  - Trigger *Never* selalu 0. Nilai yang diketik planner menggantikan saran.
- **Indirect demand**: rasio komponen BoM × (saran produk induk − yang sudah diluncurkan untuk produk induk). Setelah MO induk dibuat, kebutuhannya pindah ke Actual Demand lewat komponen MO, jadi tidak terhitung dua kali.
  - Produk dihitung dari induk ke komponen. Rantai demo: Vitameal → Primer → Ruahan → Susu/Gula, plus Sachet dan Dusbox.
- **Lead time**:
  - Produk beli: lead time di daftar harga vendor.
  - Produk manufaktur: *Manufacturing Lead Time* di BoM.
  - Periode pertama selalu termasuk lead time.
- **Forecast bulan berjalan**: di tampilan Week/Day dihitung di periode pertama. Mengedit sel periode pertama mengganti seluruh forecast bulan berjalan dengan nilai baru.

## Replenish

- Untuk setiap periode dalam lead time yang berwarna hijau atau oranye, yang dipesan adalah **saran − yang sudah diluncurkan**.
- **Produk Buy**: baris ditambahkan ke RFQ draft vendor untuk penerimaan gudang tersebut.
  - RFQ yang dipakai ulang hanya yang tanggal kedatangannya di periode yang sama. Bila tidak ada, RFQ baru dibuat.
  - Tanggal kedatangan = awal periode, atau hari ini + lead time bila lebih lambat.
  - Origin = `MPS`.
- **Produk Manufacture**: MO dibuat dari BoM, mulai di awal periode (atau sekarang), lalu langsung di-Confirm.
- Grid dihitung ulang setelah tiap produk. Akibatnya komponen langsung melihat MO yang baru dibuat.
- Produk dengan trigger **Automated** ikut dipesan oleh **Run Scheduler** di Inventory › Replenishment, untuk periode bulanan dalam lead time.

Kode pembuatan RFQ/MO sekarang dipakai bersama oleh Replenishment dan MPS (`procure()` di `backend/replenishment.go`).

## Model dan hak akses

- `mrp.production.schedule`: produk, gudang, route, vendor, Safety Stock Target, Minimum/Maximum to Replenish, Replenish Trigger.
  - Validasi: maksimum ≥ minimum, target tidak minus, satu produk per gudang.
  - Route terisi otomatis: Manufacture bila produk punya BoM, selain itu Buy.
- `mrp.product.forecast`: tanggal, Demand Forecast, To Replenish, dan penanda "diubah manual".
- **Hak akses**:
  - Manufacturing Administrator dan Inventory Administrator: baca/tulis.
  - Manufacturing User dan Inventory User: hanya baca (API).
  - User lain ditolak.

## Data demo

- 7 produk: Vitameal Active Balance, Primer, Ruahan, Susu, Gula, Sachet, dan Dusbox. Dusbox memakai trigger Automated.
- Forecast Vitameal per bulan: 1.500, 2.000, 2.000, 2.500, 2.500, 3.000 box.
- Manufacturing Lead Time di BoM: Ruahan 2 hari, Primer 3 hari, Vitameal 2 hari.

## Uji yang dilakukan

- **API**:
  - Desember Vitameal: start 300, demand 1.500, target 300 → saran 1.500. Sudah ada MO 100 → oranye.
  - Primer: indirect 10 × (1.500 − 100) = 14.000, ditambah actual 1.000 dan target 2.000 → 17.000.
  - Ruahan: 0,03 × 16.000 = 480. Susu: 0,7 × 60 = 42.
  - Forecast Januari diubah ke 2.600: saran Januari untuk Primer, Ruahan, Susu, Gula, Sachet, dan Dusbox ikut naik.
  - Saran Sachet diubah manual ke 30.000: saran Januari turun ke 10.000.
  - **Replenish**:
    - Vitameal membuat MO 1.400, sehingga selnya abu-abu.
    - Replenish semua membuat MO Primer dan Ruahan, menambah Susu ke RFQ yang ada, membuat RFQ Gula, dan menggabungkan Sachet ke RFQ vendor kemasan.
    - Klik kedua tidak membuat apa pun.
  - Run Scheduler memesan Dusbox lewat aturan Replenishment. MPS Dusbox lalu merah, karena yang dipesan melebihi saran.
  - Validasi menolak produk dobel, max < min, dan nilai minus.
  - `sales` ditolak. `produksi` dan `gudang` hanya bisa membaca dan tidak melihat menunya.
- **Browser (admin)**:
  - Grid bulanan tampil.
  - Edit forecast Januari langsung menaikkan indirect demand Primer ke 26.000.
  - Replenish per produk menampilkan banner dengan tautan ke MO.
  - Edit manual dan reset ↺ berjalan.
  - Tampilan Week, lalu Replenish semua, membuat 2 MO dan 4 RFQ.
