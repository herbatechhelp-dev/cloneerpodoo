# Replenishment (seperti Odoo 19)

Menu **Inventory › Operations › Procurement › Replenishment** (`v/replenishment`, khusus Inventory Administrator) menampilkan aturan stok min/max (`stock.warehouse.orderpoint`) dan langsung membuat RFQ atau MO.

## Layar

| Bagian | Isi |
|---|---|
| Filter | **To Reorder** (bawaan: perlu dipesan dan tidak di-snooze), Trigger: Manual, Trigger: Auto, Snoozed, All |
| Kolom | Product, Location, Route (Buy/Manufacture), Vendor (bisa dipilih dari daftar vendor produk), On Hand, Forecast, Min, Max, Multiple, To Order, Unit, Trigger |
| Forecast | Merah bila minus, kuning bila di bawah minimum. Arahkan kursor untuk melihat rinciannya (on hand + incoming − demand). |
| Edit langsung | Min, Max, Multiple, dan To Order. To Order yang diketik manual ditandai biru, dengan tooltip jumlah yang disarankan. Mengembalikan ke nilai saran menghapus nilai manual. |
| Tombol baris | **Order Once**, klik Trigger untuk Auto ↔ Manual, **💤 Snooze** (1 hari / 1 minggu / 1 bulan / Unsnooze) |
| Tombol atas | **Order** untuk baris terpilih, **Run Scheduler**, New |

Setelah memesan, muncul banner berisi tautan ke RFQ atau MO yang dibuat.

## Perhitungan (`backend/replenishment.go`)

- **On hand**: stok di semua lokasi internal, kecuali lokasi Reject.
- **Incoming**:
  - Baris RFQ/PO yang belum diterima (draft, sent, purchase).
  - MO terbuka untuk produk itu, termasuk draft, seperti *quantity in progress* di Odoo.
- **Demand**:
  - Komponen yang belum dikonsumsi oleh MO Confirmed / In Progress / To Close.
  - Pengiriman ke customer yang belum selesai.
- **Forecast** = on hand + incoming − demand.
- **To Order**: bila forecast < min, nilainya max − forecast.
  - Dibulatkan ke atas sesuai kelipatan (Multiple).
  - Untuk route Buy, minimal sebesar *Minimal Quantity* vendor.
  - Nilai yang diketik manual menggantikan saran.

## Aksi

- **Order Once, route Buy**:
  - Baris ditambahkan ke RFQ draft milik vendor yang sama dengan tujuan penerimaan gudang aturan itu. Bila produknya sudah ada di RFQ, jumlahnya ditambah. RFQ baru dibuat bila belum ada.
  - Harga diambil dari daftar harga vendor, pajak dari pajak pembelian produk, dan tanggal datang dari lead time vendor.
  - `origin` RFQ diisi nomor aturan (OP/xxxxx).
- **Order Once, route Manufacture**: membuat MO dari BoM produk lalu meng-Confirm-nya, sehingga komponen dan work order ikut terbentuk.
  - Akibatnya kebutuhan komponen naik, dan aturan untuk komponen itu bisa ikut meminta pemesanan.
- **Run Scheduler**: memesan semua aturan **Auto** yang tidak di-snooze dan berada di bawah minimum.
- **Aturan otomatis**: produk storable dengan forecast minus yang belum punya aturan otomatis dibuatkan aturan Manual (min 0 / max 0) saat Inventory Administrator membuka menu ini, seperti di Odoo.
- **Validasi**:
  - Max tidak boleh lebih kecil dari min.
  - Satu produk hanya boleh punya satu aturan per lokasi.
  - Gudang diisi otomatis dari lokasi.

## Model dan hak akses

- `product.supplierinfo` (Vendor Pricelists): vendor, kode produk vendor, minimal quantity, harga, dan lead time.
  - Tampil di tab Purchase pada form produk.
  - Menu Purchase › Configuration › Vendor Pricelists kini aktif.
- `stock.warehouse.orderpoint`:
  - Inventory Administrator: baca/tulis.
  - Inventory User dan Purchase User: hanya baca.
  - User lain ditolak.

## Data demo

- Vendor baru PT Kemasan Prima Plastindo.
- Daftar harga vendor untuk Susu, Gula, Sachet, dan Dusbox.
- 5 aturan:
  - Susu 800–1.500 kg (kelipatan 25).
  - Gula 300–600 kg.
  - Sachet 20.000–60.000.
  - Dusbox 6.000–12.000 (Auto).
  - Vitameal Active Balance 500–1.500 pcs (Manufacture).

## Uji yang dilakukan

- **API:**
  - Forecast Susu 700 + 200 − 210 = 690, sehingga perlu dipesan 825.
  - Order Once Susu digabung ke RFQ draft PO-001 (200 + 825). Gula membuat PO-002. Barang jadi membuat MO 1.200 yang langsung Confirmed.
  - MO tersebut menaikkan kebutuhan Dusbox, dan Run Scheduler memesannya (PO-003). Run kedua tidak memesan apa pun.
  - Snooze berjalan. Order pada aturan tanpa kebutuhan ditolak.
  - Min > max ditolak, dan aturan dobel ditolak.
  - User `sales` ditolak (403). User `gudang` hanya bisa membaca.
- **Browser, sebagai admin:**
  - Filter To Reorder menampilkan 4 produk.
  - To Order Gula diubah manual ke 500, lalu Order untuk 2 baris terpilih; banner menampilkan PO-002 dan PO-001, dan PO-002 berisi 500 kg.
  - Run Scheduler memesan Dusbox ke penerimaan Gudang Packaging Material.
  - Snooze 1 minggu membuat baris redup dengan label tanggal.
