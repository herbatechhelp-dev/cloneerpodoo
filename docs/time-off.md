# Time Off: dashboard, alokasi, dan saldo (seperti Odoo 19)

## Menu

| Menu | Isi |
|---|---|
| My Time › Dashboard (`v/time-off`) | Kartu saldo per jenis cuti, panel Upcoming, dan kalender cuti karyawan |
| My Time › My Time Off / My Allocations | List cuti / alokasi milik user. Filter `employee_id=me` = karyawan yang terhubung ke user. |
| Management › Time Off / Allocations | Permintaan yang menunggu persetujuan |
| Reporting › Balance (`v/leave-balance`) | Saldo semua karyawan per jenis cuti, dengan ekspor CSV |
| Configuration › Accrual Plans / Public Holidays / Mandatory Days | Model baru: list dan form biasa |

## Dashboard

- **Kartu per jenis cuti**:
  - Untuk jenis yang butuh alokasi: angka besar **Days available**, yaitu alokasi − terpakai − direncanakan. Ada bilah terpakai/direncanakan, rincian allocated/taken/planned, dan tanggal berlaku alokasi.
  - Untuk jenis tanpa batas (Sick, Unpaid): jumlah hari yang diambil tahun ini.
  - Jenis yang butuh alokasi tetapi kosong bagi karyawan itu tidak ditampilkan, sama seperti di Odoo.
  - Tombol ＋ di kartu langsung mengajukan cuti jenis itu.
- **Upcoming**: hari libur nasional dan mandatory day berikutnya.
- **Kalender**: cuti karyawan, dengan hari libur diarsir dan mandatory day bergaris merah.
  - Penanda ini memakai prop baru `marks` di `CalendarView`, sehingga bisa dipakai kalender lain.
- **Tombol**: New Time Off dan New Allocation Request, dengan karyawan sudah terisi.
- **Untuk officer**: pemilih karyawan, serta pengingat "N time off to approve" dan "N allocations to approve".

## Aturan pengajuan cuti

Diperiksa di server sebelum disimpan, lewat mekanisme baru `constraints` di `backend/constraints.go`:

- **Durasi** = hari kerja (Senin–Jumat) dalam periode, dikurangi hari libur nasional. Periode tanpa hari kerja ditolak. Kolom Duration bersifat read-only.
- **Bentrok**: tanggal tidak boleh bertumpuk dengan cuti lain milik karyawan yang sama. Cuti yang ditolak atau dibatalkan tidak dihitung.
- **Mandatory day**: hanya Time Off Officer yang boleh mengajukan cuti di hari itu.
- **Saldo**: jenis yang butuh alokasi harus punya cukup saldo.
  - Saldo = alokasi yang disetujui dan berlaku pada tanggal mulai, dikurangi cuti yang menunggu persetujuan atau sudah disetujui.
  - Pesan penolakan menyebut jumlah yang tersedia dan yang diminta.
- Tanggal mulai harus sebelum tanggal selesai.

## Alokasi

- `hr.leave.allocation` punya dua tipe:
  - **Regular**: jumlah hari tetap.
  - **Accrual**: hari bertambah per bulan atau per tahun sesuai Accrual Plan, dengan batas maksimum, dihitung dari tanggal mulai sampai hari ini.
- Status: To Approve → Approved / Refused. Tombol Approve, Refuse, dan Reset hanya untuk Time Off Officer.
- Hak akses: karyawan bisa mengajukan dan melihat alokasinya sendiri; officer melihat semua.

## Data demo

- Cuti Tahunan 12 hari untuk semua karyawan tahun ini.
- Accrual 1 hari/bulan (maksimum 12) untuk karyawan trainee mulai Juni.
- Compensatory Days 2 hari untuk Production Staff, dan satu permintaan 3 hari yang menunggu persetujuan.
- Hari libur nasional dengan tanggal tetap (1 Jan, 1 Mei, 1 Jun, 17 Agu, 25 Des) untuk tahun ini dan tahun depan.
- Mandatory day "Stock Opname Akhir Tahun" 30–31 Des.
- Beberapa cuti yang sudah diambil.

## Uji yang dilakukan

- **API:**
  - Cuti di akhir pekan ditolak.
  - Cuti 24–28 Des dihitung 2 hari.
  - Cuti di mandatory day ditolak untuk karyawan, tetapi diizinkan untuk officer.
  - Saldo kurang ditolak.
  - Tanggal terbalik ditolak.
  - Accrual trainee menghasilkan 6 hari.
  - Karyawan ditolak saat meng-approve alokasinya sendiri; officer berhasil.
  - Alokasi 0 hari ditolak.
  - Balance karyawan hanya berisi dirinya sendiri.
- **Browser:**
  - Dashboard `produksi`: kartu, Upcoming, dan kalender dengan penanda tampil.
  - Form cuti 30 Des menampilkan pesan mandatory day; 21–22 Des tersimpan 2 hari dan aktivitas approval terbentuk.
  - Balance admin tampil.
  - Dashboard officer: pengingat persetujuan dan pemilih karyawan tampil.
