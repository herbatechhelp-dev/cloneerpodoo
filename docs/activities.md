# Activities (mail.activity)

Aktivitas terjadwal seperti di Odoo 19, berlaku untuk semua dokumen yang punya chatter.

## Di mana

- **Chatter > Activity**: dialog *Schedule Activity* (tipe, Due Date, Assigned to, Summary, catatan). Due Date otomatis dari *Schedule* tipe aktivitas (mis. Call +2 hari, To-Do +5 hari). Tombol *Schedule*, *Mark as Done*, *Discard*.
- **Planned Activities** di atas thread: label *Today / Due in N days / N days overdue* berwarna, info, *Mark Done* (dengan feedback, atau *Done & Schedule Next*), *Edit*, *Cancel*.
- Selesai = pesan "✓ <tipe> done: <summary>" + feedback di chatter atas nama user yang menyelesaikan, lalu aktivitas dihapus (sama seperti Odoo).
- **Jam di navbar**: jumlah aktivitas saya yang late + today, dropdown per model (Late / Today / Future).
- **Activity view** (`/v/activities`): matriks dokumen × tipe aktivitas, sel berwarna sesuai status, Mark Done / Edit dari sel, `+` untuk menjadwalkan. Dibuka dari jam navbar, *CRM > Sales > My Activities*, *CRM > Reporting > Activities* dan *Settings > Technical > Activity Overview*.
- **CRM pipeline**: ikon jam di kartu memakai aktivitas sebenarnya; kolom `activity_*` di crm.lead adalah cermin aktivitas terdekat (untuk progress bar dan filter).

## Otomatis

- **Time Off**: permintaan baru (To Approve) membuat aktivitas *Time Off Approval* untuk Time Off officer (admin). *Approve* menandai selesai, *Refuse* membatalkan, *Reset to Draft* membuat lagi.

## Tipe aktivitas

Email, Call, Meeting, To-Do, Upload Document, Request Signature, Exception, plus tipe khusus model: Time Off Approval (`hr.leave`), Allocation Approval, Maintenance Request, Order Upsell (`sale.order`). Tipe dengan *Model* hanya muncul di dokumen model tersebut.

## Hak akses

Menjadwalkan / menyelesaikan aktivitas memerlukan akses baca ke dokumennya (aturan record dokumen tetap berlaku). Daftar `mail.activity` generik untuk user biasa hanya berisi aktivitas yang ditugaskan ke atau dibuat oleh dirinya; Settings (grup 4) melihat semua.

Catatan: konfigurasi activity di instance sumber belum dibaca ulang untuk fitur ini (ekstensi browser tidak tersambung); tipe aktivitas mengikuti seed sebelumnya dan default Odoo 19.
