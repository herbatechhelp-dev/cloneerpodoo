# Shop Floor (seperti Odoo 19)

Aplikasi **Shop Floor** membuka route `v/shop-floor`, yaitu layar untuk operator di lini produksi. Aplikasi ini hanya tampil untuk grup Manufacturing / Shop Floor.

## Tampilan

| Bagian | Isi |
|---|---|
| Tab atas | **All**, **My** (work order milik operator aktif), lalu satu tab per work center beserta jumlah work order terbuka. Pilihan tab disimpan di browser. |
| Panel Operators | Operator yang sedang bertugas. Klik untuk menjadikannya operator aktif; "＋ Add operator" mengambil dari daftar karyawan. Bawaannya karyawan milik user yang login. |
| Kartu work order | MO, produk, jumlah dan satuan, jadwal mulai (merah bila terlambat), lot, langkah ke-*n* dari total, status, timer, dan operator |
| Timer | Durasi nyata (jj:mm:dd) dibanding durasi yang diharapkan, dengan bilah progres yang berubah merah bila melewati target. Waktu berjalan dihitung dari jam server, jadi tetap benar walau jam perangkat berbeda. |
| Peringatan | "Components not available" bila stok komponen di lokasi sumber kurang. Status ini sama dengan kolom Component Status di MO. |
| Tombol | **▶ Start** / **❚❚ Pause** dan **✓ Mark as Done**. Langkah yang masih menunggu langkah sebelumnya tampil redup dan tidak bisa dimulai. |

Data dimuat ulang setiap 30 detik.

Bila langkah terakhir sebuah MO selesai, muncul dialog **All operations done**:
- **Close Production** menjalankan *Produce All* pada MO.
- Untuk produk yang dilacak per lot, dialog meminta nomor lot produk jadi lalu menyimpannya ke MO sebelum produksi ditutup.
- Error dari aturan produksi tampil di dalam dialog, misalnya komponen yang dilacak per lot tetapi belum diberi nomor lot. Operator lalu bisa membuka MO lewat **Open Order**.

## Aturan backend (`backend/shopfloor.go`)

- **start**:
  - Hanya untuk work order Ready, atau In Progress yang sedang dijeda.
  - Ditolak bila langkah sebelumnya belum selesai, atau bila timer sudah berjalan.
  - Mengisi `date_start` (awal sesi kerja) dan `employee_id` (operator), lalu mengubah MO Confirmed menjadi In Progress.
- **pause**: menambahkan menit sesi berjalan ke `duration` dan mengosongkan `date_start`.
- **done**:
  - Menambahkan sesi berjalan ke `duration`, menyelesaikan work order, dan mengisi `date_finished`.
  - Langkah berikutnya menjadi Ready. Bila semua langkah selesai, MO menjadi **To Close**.
- **Produce All** di MO kini mempertahankan durasi nyata work order yang sudah dikerjakan. Hanya work order yang belum dikerjakan yang ditutup dengan durasi yang diharapkan.

Aksi yang sama juga tersedia sebagai tombol di form work order: Start, Pause, Mark as Done.

Endpoint:
- `GET /api/shop-floor` mengembalikan work center, work order terbuka, dan karyawan. Semua dibaca dengan record rule pemanggil.
- `POST /api/shop-floor/{id}/{start|pause|done}` dengan body `{"employee_id": n}` membutuhkan hak tulis pada `mrp.workorder`.

## Data demo

- BoM Ruahan punya dua langkah (Penimbangan Bahan, Mixing), BoM Primer dua langkah (Filling, Inspeksi Visual), dan BoM Sekunder satu langkah.
- MO Ruahan 00003: penimbangan sudah selesai (28 menit), dan Mixing sedang berjalan sejak 35 menit lalu oleh operator Agus Pratama.

## Uji yang dilakukan

- **API, sebagai `produksi`:**
  - Start, lalu Start kedua ditolak ("already running").
  - Pause, lalu Done; langkah berikutnya menjadi Ready.
  - Done pada langkah terakhir membuat MO To Close.
  - User `sales` ditolak saat Start (403).
- **Browser, sebagai `produksi`:**
  - Kartu dan timer berjalan; tombol langkah yang menunggu tampil redup.
  - Start Sekunder menjalankan timer dan menaikkan tab My menjadi 1. Pause mempertahankan durasi.
  - Done pada Mixing memunculkan dialog. Lot RUAH-2612T tersimpan di MO, dan durasi Mixing tercatat 35,5 menit.
  - Close Production menampilkan error lot komponen di dalam dialog.
