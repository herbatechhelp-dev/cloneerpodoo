# Roles, access rights dan record rules

Disalin dari Odoo 19 asli (`res.groups`, `res.groups.privilege`, `ir.model.access`, `ir.rule`, `ir.ui.menu.group_ids`), dibaca read-only.
ID grup sama dengan instance asli, sehingga menu, access rights dan rules bisa dicocokkan satu per satu.

## Cara kerja

| Lapisan | Odoo | Clone |
|---|---|---|
| Role per aplikasi | Users > Access Rights (privilege selector) | `res.users` tab **Access Rights**, satu pilihan per privilege, dikelompokkan per kategori |
| Grup turunan | `implied_ids` | `res.groups.implied_ids`; closure dihitung saat login/request |
| Hak model | `ir.model.access` (read/write/create/unlink) | sama; dicek di list/get/create/update/delete/aksi |
| Hak record | `ir.rule` (global di-AND, rule grup di-OR) | sama; domain Odoo diterjemahkan ke SQL (`=`, `!=`, `in`, `not in`, `child_of`, `like`, `|`, `&`, `!`, path `a.b`, `user.id`) |
| Menu | `group_ids` + hak baca model action | sama; menu tanpa anak/aksi yang terlihat disembunyikan |
| Tombol | atribut `groups` | `Button.Groups`, disembunyikan di UI dan ditolak di server |
| Developer mode | grup *Technical Features* (7) hanya aktif di debug | menu user > *Activate the developer mode* (header `X-Debug`) |

Grup *Internal User* (1) di instance asli meng-imply fitur: lots, multi-location, variants, UoM, routes, work orders, dll. Grup *Default access for new users* (107) menentukan role awal user baru (Administrator di semua aplikasi, sama seperti asli).

## Privilege (role per aplikasi)

| Kategori | Aplikasi | Pilihan (id grup) |
|---|---|---|
| Sales | Sales | User: Own Documents Only (21), User: All Documents (22), Administrator (23) |
| Services | Project | User (51), Administrator (52) |
| Services | Appointment | User (43), Administrator (44) |
| Supply Chain | Inventory | User (66), Administrator (67) |
| Supply Chain | Purchase | User (59), Administrator (60) |
| Supply Chain | Manufacturing | User (82), Administrator (83) |
| Supply Chain | Quality | User (89), Administrator (90) |
| Supply Chain | Maintenance | Equipment Manager (81) |
| Accounting | Accounting | Invoicing (26), Administrator (28) |
| Accounting | Bank | Validate bank account (33) |
| Human Resources | Employees | Officer (39), Administrator (40) |
| Human Resources | Time Off | Officer (105), Administrator (106) |
| Human Resources | Payroll | Officer (96), Administrator (97) |
| Human Resources | Planning | User (49), Administrator (50) |
| Marketing | Surveys | User (41), Administrator (42) |
| Marketing | Canned Responses | Administrator (100) |
| Productivity | Dashboard | Admin (34) |
| Productivity | Sign | User: Own Templates (47), Administrator (48) |
| Master Data | Products | Create (101) |
| Master Data | Contact | Creation (9) |
| Master Data | Export | Allowed (8) |
| Administration | Settings | Access Rights (2), Settings (4) |

Rantai penting: Manufacturing/User (82) → Quality/User (89) + Inventory/User (66); Accounting/Administrator (28) → Bookkeeper (27) → Invoicing (26) + Read-only (25).

## Record rules utama

| Rule | Model | Grup | Domain |
|---|---|---|---|
| Personal Orders | sale.order | 21 | salesperson = saya atau kosong |
| All Orders | sale.order | 22 | semua |
| Personal Invoices | account.move | 21 | invoice/credit note milik saya atau tanpa salesperson |
| All Invoices | account.move | 22 | semua invoice/credit note customer |
| Purchase User Account Move | account.move | 59 | hanya vendor bill/refund |
| Readonly Move | account.move | 25 | semua, **hanya baca** |
| All Journal Entries | account.move | 26 | semua |
| Time Off: own | hr.leave | 1 | cuti milik pegawai saya |
| Time Off: officer | hr.leave | 105 | semua |

Seluruh rule (termasuk portal) bisa dilihat/diubah di Settings > Technical > Security > Record Rules (developer mode).

## Akun demo (password `demo`)

| Login | Role | Yang terlihat |
|---|---|---|
| `admin` | Administrator semua aplikasi + Settings | semua menu (608 di developer mode) |
| `sales` | Sales: Own Documents Only | hanya SO/invoice miliknya; tanpa Reporting/Configuration |
| `salesmgr` | Sales: Administrator | semua SO, Reporting, Configuration |
| `purchase` | Purchase: User | RFQ/PO, vendor bill |
| `gudang` | Inventory: User | Inventory + Quality (implied); tidak bisa membuat SO |
| `produksi` | Manufacturing: User | Manufacturing, Shop Floor, Inventory, Quality |
| `qc` | Quality: Administrator | Quality; tidak bisa membuka Sales/Accounting |
| `finance` | Accounting: Administrator | Accounting, laporan, Inventory Valuation |
