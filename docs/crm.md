# CRM Pipeline

Tiruan `crm` Odoo 19: **CRM > Sales > My Pipeline** (kanban), **Reporting > Forecast / Pipeline**, form opportunity, dan konfigurasi Stages / Lost Reasons.

## Konfigurasi (sama dengan instance sumber)

| Stage | Sequence | Is Won |
|---|---|---|
| New | 1 | |
| Qualified | 2 | |
| Proposition | 3 | |
| Won | 70 | ✓ |

Lost reasons: *Too expensive*, *We don't have people/skills*, *Not enough stock*. Fitur Leads (`group_use_lead`) mati, sama seperti sumber, jadi menu Leads hanya muncul untuk grup *Show Lead Menu*. Opportunity contoh adalah data demo (database sumber belum punya lead).

## Kanban

- Kolom per stage (urut `sequence`), jumlah kartu, total *Expected Revenue*, dan progress bar aktivitas (hijau = planned, kuning = today, merah = overdue). Klik segmen untuk memfilter kolom.
- Drag & drop kartu antar kolom mengubah `stage_id`; di Forecast mengubah *Expected Closing* ke akhir bulan kolom tujuan; di group by Salesperson mengubah `user_id`.
- Quick create (`+`): Organization/Contact, Opportunity, Email, Phone, Expected Revenue, Priority. Tombol *Edit* membuka form.
- Kartu: nama, revenue, customer, tag, bintang prioritas (bisa diklik), jam aktivitas (popover Mark Done), deadline, avatar salesperson, garis warna.
- Lipat kolom (klik judul), tambah / edit / hapus stage untuk Sales Administrator.
- Pencarian dengan filter *My Pipeline* (default), Unassigned, Open, Won, Lost, aktivitas Late/Today/Future, dan group by Stage / Salesperson / Expected Closing.

## Form & tombol

- Statusbar stage yang bisa diklik, ribbon **WON** / **LOST**.
- **New Quotation**: membuat quotation draft yang tertaut (`opportunity_id`); bila belum ada contact, customer dibuat dari Company Name / Contact Name. Smart button Quotations / Orders.
- **Won**: pindah ke stage won pertama, probabilitas 100 %, `date_closed`.
- **Lost**: wizard *Lost Reason* + *Closing Note*; opportunity diarsipkan (`active = False`), probabilitas 0.
- **Restore**: aktif kembali, status pending, probabilitas dihitung ulang.

## Probabilitas otomatis

Odoo memakai *Predictive Lead Scoring* (naive Bayes atas stage, negara, bahasa, dll.). Clone ini memakai pendekatan yang lebih sederhana per stage:

`p = (won + 2·p0) / (closed_reached + 2)`, dengan `p0 = posisi stage / (jumlah stage + 1)`

`won` = jumlah opportunity menang, `closed_reached` = yang sudah ditutup (menang, atau kalah di stage ini atau sesudahnya). Probabilitas manual tetap dipakai sampai user mengembalikannya ke nilai otomatis.

## Hak akses (sama dengan sumber)

| Model | Own Documents (21) | All Documents (22) | Administrator (23) |
|---|---|---|---|
| crm.lead | baca/tulis/buat | (mewarisi 21) | penuh |
| crm.stage | baca (semua internal user) | | penuh |
| crm.lost.reason | baca | | penuh |
| crm.tag | baca/tulis/buat | | penuh |

Record rule *Personal Leads* (grup 21): `['|',('user_id','=',user.id),('user_id','=',False)]`; *All Leads* (grup 22): semua.
