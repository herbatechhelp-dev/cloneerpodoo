# Calendar view (seperti Odoo 19)

Calendar adalah tipe view generik, setara dengan list, kanban, pivot, dan graph. Model yang punya `Calendar` di metadata mendapat tombol 📅 di control panel. Menu dengan mode `calendar` langsung membuka tampilan ini.

| Menu | Model | Mulai / akhir | Warna & legend |
|---|---|---|---|
| Calendar › Calendar | `calendar.event` | `start` / `stop`, ditambah `allday` | Organizer (`user_id`) |
| Time Off › My Time › Dashboard dan Time Off › Overview | `hr.leave` | `request_date_from` / `request_date_to` (tanggal) | Time Off Type |
| Maintenance › Maintenance Calendar | `maintenance.request` | `schedule_date` + `duration` (jam) | Technician |
| CRM (tombol 📅 di list) | `crm.lead` | `date_deadline` | Salesperson |
| Project (tombol 📅 di list) | `project.task` | `date_deadline` | Project |

## Fitur

- **Skala Day / Week / Month**:
  - Tombol Today dan ‹ › untuk berpindah. Mode minggu menampilkan nomor minggu.
  - Skala terakhir yang dipakai diingat per model.
- **Week / Day**:
  - Grid jam dengan baris "All day" di atas.
  - Event yang tumpang-tindih dibagi kolom.
  - Garis merah menandai waktu sekarang.
  - Tampilan otomatis menggulir ke jam 07:00.
- **Month**:
  - Grid 6 minggu, maksimal 3 event per sel, lalu "+N more" yang membuka tampilan hari.
  - Klik tanggal untuk masuk ke tampilan hari.
- **Panel samping**:
  - Mini calendar: titik menandai hari yang ada event-nya, dan rentang yang sedang dilihat disorot.
  - Legend field warna dengan checkbox untuk menyembunyikan atau menampilkan.
  - Warna tetap melekat pada entitas: `id % 8` dari palet kategorikal yang sudah divalidasi untuk dark mode, jadi tidak berubah saat difilter.
- **Klik slot kosong**: membuka quick create (judul saja) bila judul adalah satu-satunya field wajib.
  - Di Month, event dibuat all-day.
  - Di Week/Day, event mulai di slot 30 menit yang diklik dan berdurasi 1 jam.
  - Model dengan field wajib lain (misalnya Time Off) membuka form baru yang sudah terisi tanggalnya. `?d=` di form sekarang boleh diulang.
- **Klik event**: popover berisi judul, waktu, beberapa field, serta tombol Edit dan Delete.
  - Untuk Time Off, judulnya nama karyawan dan deskripsi tampil sebagai keterangan.
- **Drag & drop**:
  - Memindah event ke hari lain (Month / All day) atau ke jam lain (Week / Day), dengan durasi tetap.
  - Hak akses dan lock state tetap dicek oleh backend. Misalnya, cuti yang sudah disetujui akan ditolak dan pesan error-nya ditampilkan.

## Backend

- `Model.Calendar = &CalSpec{Start, Stop, Duration, AllDay, Color, Mode}` ada di `registry.go`.
- `GET /api/models/{model}?cal_from=YYYY-MM-DD&cal_to=YYYY-MM-DD` mengembalikan record yang beririsan dengan jendela tersebut: `start < cal_to` dan `IFNULL(stop, start) >= cal_from`. Record rule tetap berlaku.
- `calendar.event`:
  - Field baru: `show_as`, `privacy`, `categ_names`.
  - Organizer default diisi user pembuat.
  - Write hook: event tanpa akhir diberi durasi 1 jam; event all-day dinormalisasi ke 00:00–23:59.
- Seed:
  - 10 meeting tersebar di sekitar hari ini dengan organizer berbeda-beda.
  - Maintenance request diberi jadwal dan durasi.

## Uji yang dilakukan

- **Filter rentang**: minggu ini mengembalikan 5 dari 10 event, dan cuti 22–23 Des muncul di jendela tanggal 23.
- **Event baru**: event yang dibuat user `sales` otomatis ber-organizer Sales Staff dengan stop +1 jam. Event all-day menjadi 00:00–23:59:59.
- **Browser**:
  - Tampilan minggu (auto-scroll, garis waktu sekarang, legend) dan tampilan bulan berjalan.
  - Popover, quick create all-day, dan drag event ke hari lain (jam tetap) berjalan.
  - Calendar Time Off dan Maintenance berjalan.
