# Project (seperti Odoo 19)

## Layar

| Menu | Route | Isi |
|---|---|---|
| Project › Projects | `v/projects` | Kanban proyek: bintang favorit (favorit di depan), warna, customer, tanggal, tag, jumlah task terbuka, status update (On Track / At Risk / Off Track / On Hold / Done), avatar manager. Ada menu ⋮ (Tasks, Tasks Analysis, Edit, pilih warna) dan quick create. |
| klik kartu proyek | `v/tasks?project=ID` | Kanban task per **stage proyek**: drag & drop, quick create (judul + assignee, Add/Edit), lipat kolom, tambah/edit/hapus stage, progress bar per state, bintang prioritas, bubble state (In Progress / Changes Requested / Approved / Done / Cancelled), jam alokasi, deadline (merah bila lewat), jam activity, dan avatar. |
| Project › Tasks › My Tasks | `v/tasks?mine=1` | Task milik user, dikelompokkan per **personal stage**: Inbox / Today / This Week / This Month / Later / Done / Cancelled. Task privat (tanpa proyek) ditandai 🔒. |
| Project › Tasks › All Tasks | `m/project.task` | List generik, termasuk pivot/graph. |
| Configuration › Task Stages | `m/project.task.type` | Hanya mode debug (group Technical). |

## Model

- `project.project`
  - Field baru: `is_favorite`, `color`, `sequence`, `tag_names`, `last_update_status`, `active`.
  - Field computed: `task_count` dan `open_task_count`.
  - Saat proyek dibuat, stage default otomatis dibuat: New, In Progress, Done (fold), Cancelled (fold).
- `project.task.type`
  - Stage per proyek (`project_id`), dengan `sequence` dan `fold`.
  - Di form task, statusbar hanya menampilkan stage milik proyek task itu (`Model.StageScope`).
- `project.task`
  - Field baru: `stage_id`, `personal_stage`, `color`, `sequence`, `parent_id`, `active`, `date_last_stage_update`, `date_end`, dan field cermin `activity_*`.
  - Write hook `taskSync` bekerja seperti Odoo:
    - Task yang pindah proyek, atau yang dibuat tanpa stage, masuk ke stage pertama proyeknya.
    - Task tanpa proyek tidak punya stage (task privat).
    - `date_last_stage_update` diperbarui setiap stage berganti.
    - State Done/Cancelled mengisi `date_end` dan memindahkan personal stage ke Done/Cancelled. Membuka task kembali mengosongkannya dan mengembalikannya ke Inbox.

## Akses

| Model | Project User (51) | Project Administrator (52) | Internal user (1) |
|---|---|---|---|
| project.project | r | rwcu | – |
| project.task.type | r | rwcu | r |
| project.task | rwcu (lewat group 1) | rwcu | rwcu |

Rule global "Project: private tasks of others": task tanpa proyek hanya terlihat oleh assignee-nya.

## Uji yang dilakukan

- **Proyek baru:** 4 stage default terbentuk. Task tanpa stage masuk ke New; setelah dipindah ke proyek lain, masuk ke New milik proyek itu.
- **Task Done:** `personal_stage` menjadi `done` dan `date_end` terisi. Di My Tasks, task pindah ke kolom Done yang terlipat.
- **Hak akses:** user `produksi` ditolak saat membuat proyek atau stage. User `purchase` hanya melihat task privat miliknya sendiri.
- **Browser:**
  - Kanban proyek, kanban task, drag antar-stage, menu state, quick create dan tambah stage berjalan.
  - Statusbar form hanya menampilkan stage proyek.
