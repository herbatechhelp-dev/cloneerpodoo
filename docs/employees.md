# Employees: kanban, hierarki, dan departemen (seperti Odoo 19)

Menu aplikasi **Employees** sekarang membuka layar khusus, bukan list generik:

| Menu | Route | Isi |
|---|---|---|
| Employees | `v/employees` | Kanban karyawan dengan panel Department di kiri, tombol New, serta beralih ke list atau hierarki |
| Directory | `v/employees?directory=1` | Layar yang sama, hanya baca (tanpa tombol New); bisa dibuka semua user internal |
| Departments | `v/departments` | Kanban departemen |

## Kanban karyawan

Kartu karyawan memuat:
- Avatar inisial dengan titik status kehadiran (`presence_state`):
  - hijau = Present (punya user);
  - oranye ✈ = Absent, sedang cuti yang sudah disetujui hari ini, dengan nama jenis cutinya;
  - abu-abu = belum diketahui.
- Nama, jabatan, tag (`category_names`), email, dan telepon kantor.
- Di kaki kartu: ikon ⛬ untuk membuka posisi karyawan itu di hierarki, dan avatar manajer.

Panel Department berupa pohon departemen dengan jumlah karyawan. Jumlah dan filter ikut mencakup sub-departemen. Memilih departemen menambah facet di kotak pencarian, dan karyawan baru otomatis diisi departemen itu.

## Hierarki

Tampilan ⛬ menunjukkan struktur organisasi dari puncak (karyawan tanpa manajer):
- Tombol "N reports" di sebuah kartu membuka bawahan langsungnya di baris berikutnya.
- Kartu yang sedang terbuka diberi garis tepi.
- Klik kartu untuk membuka form karyawan.

## Kanban departemen

Kartu departemen memuat:
- Departemen induk, tombol **N Employees** (membuka kanban karyawan yang terfilter), dan manajer.
- **Absent Today**: karyawan yang cuti hari ini.
- **Time Off Requests**: permintaan cuti yang menunggu persetujuan.
- Menu ⋮ untuk memilih warna kartu (warna tepi kiri, disimpan di `color`) dan membuka konfigurasi departemen.

## Backend

- `backend/hr.go`:
  - `computeEmployee` mengisi `presence_state`, `leave_type_today`, dan `child_count`.
  - `computeDepartment` mengisi `total_employee`, `absence_of_today`, dan `leave_to_approve_count`.
  - `seedOrganisation` membuat hierarki tiga tingkat, manajer tiap departemen, 7 karyawan fiktif tambahan, dan satu cuti hari ini.
- Field baru di `hr.employee`: `category_names`, `work_location_name`, `color`, dan field terhitung di atas. `hr.department.color` sekarang berupa angka (indeks warna Odoo).
- Hak akses tidak berubah. User non-officer, misalnya `sales`, hanya melihat menu Directory dan Departments.

## Uji yang dilakukan

- **API:**
  - Hierarki Administrator → 6 bawahan, dan Dewi → 3 bawahan.
  - Siti tercatat Absent (Paid Time Off).
  - Departemen Quality Control: Absent Today 1. Gudang: 1 permintaan cuti.
  - Menu user `sales`: Directory dan Departments.
- **Browser:**
  - Kanban dan filter Produksi (4 karyawan).
  - Hierarki dibuka dua tingkat.
  - Kanban departemen tampil; warna tersimpan setelah reload; tombol Employees membuka kanban yang terfilter.
