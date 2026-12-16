# Unbuild Orders (seperti Odoo 19)

Menu **Manufacturing › Operations › Unbuild Orders** (`mrp.unbuild`) membongkar produk jadi kembali menjadi komponennya, misalnya bets yang batal dikemas.

## Cara pakai

- **Dari MO**: buka MO berstatus **Done** lalu klik **Unbuild**. Terbuka Unbuild Order draft yang sudah terisi:
  - produk, BoM, dan lot dari MO;
  - kuantitas = hasil MO dikurangi yang sudah pernah di-unbuild;
  - Source Location = lokasi hasil MO, Destination Location = lokasi komponen MO.
- **Dari menu**: klik New, lalu isi Manufacturing Order (atau Product saja), Quantity, dan lokasi bila perlu.
- Klik **Unbuild** untuk memprosesnya. Unbuild Order yang sudah Done terkunci.

## Yang terjadi (`backend/unbuild.go`)

- **Produk jadi** keluar dari Source Location ke Virtual Locations/Production.
- **Komponen** kembali dari Virtual Locations/Production ke Destination Location:
  - **Dengan MO**: sesuai yang benar-benar dikonsumsi MO, per lot, dikalikan kuantitas unbuild ÷ kuantitas MO.
  - **Tanpa MO**: dari BoM produk (komponen × kuantitas ÷ kuantitas BoM).
- Semua gerakan tercatat di tab **Product Moves**, beserta jurnalnya.
- **Valuasi** adalah kebalikan dari produksi:
  - Produk jadi keluar sebesar nilainya (Cr persediaan / Dr Interim Stock 29000000).
  - Komponen masuk dengan nilai yang sama, dibagi menurut harga pokok masing-masing (Dr persediaan / Cr Interim). Lapisan FIFO komponen ikut bertambah.

## Validasi

- MO yang dipilih harus berstatus Done, dan produknya harus produk MO tersebut.
- Total unbuild tidak boleh melebihi hasil MO. Pesannya menyebut sisa yang boleh di-unbuild.
- Kuantitas harus lebih dari 0.
- Produk yang dilacak per lot wajib punya Lot/Serial Number.
- Komponen yang dilacak per lot hanya bisa dikembalikan lewat MO. Tanpa MO, lotnya tidak diketahui.
- Stok di Source Location harus cukup, kecuali produk boleh minus (*Allow Negative Stock*).
- Bila semua hasil MO sudah di-unbuild, tombol Unbuild di MO menolak.

## Hak akses

| Grup | Hak |
|---|---|
| Manufacturing User | Baca, buat, ubah |
| Manufacturing Administrator | Semua, termasuk hapus |
| Inventory Administrator | Baca |
| Lainnya | Ditolak |

## Uji yang dilakukan

- **API**: MO Ruahan 100 kg (lot RUAH-2612T) diproduksi, lalu di-unbuild 40 kg.
  - Stok Ruahan tinggal 60. Susu SUSU-2611A kembali 28 dan Gula GULA-2611A kembali 12 ke PROD1/Raw Material.
  - Jurnalnya Rp 2.864.000 keluar dan masuk lewat Interim, sehingga seimbang.
  - Kuantitas 150 ditolak dengan pesan "100 left". Sisa 60 lalu di-unbuild, dan percobaan ketiga ditolak.
  - Penolakan lain:
    - MO yang belum Done.
    - Kuantitas 0.
    - Mengubah Unbuild Order yang sudah Done.
    - Stok kurang.
    - Barang jadi tanpa MO, karena komponen Primer dilacak per lot.
  - User `produksi` boleh membuat. `gudang` dan `sales` ditolak.
- **Browser (admin)**:
  - Tombol Unbuild di MO yang sudah Done membuka UB/00001 yang sudah terisi.
  - Kuantitas diubah ke 25, lalu Unbuild: tab Product Moves menampilkan Ruahan 25 keluar, serta Susu 17,5 dan Gula 7,5 masuk dengan lot asalnya.
  - Daftar Unbuild Orders menampilkannya dengan status Done.

Tidak ada data demo khusus, karena data demo belum punya MO yang sudah Done.
