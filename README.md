# Clone ERP Odoo (Go + Vue 3)

Tiruan Odoo 19 (CRM, Sales, Purchase, Inventory, Manufacturing, Quality, Accounting) dengan backend Go dan frontend Vue 3 + TypeScript.

## Menjalankan (dev)

```powershell
cd backend; go build -o erp.exe .; $env:PORT="8090"; .\erp.exe
```

```powershell
cd frontend; npm install; npm run dev
```

Buka http://localhost:5173 dan login `admin` / `admin` (hanya untuk dev; ganti lewat env `ADMIN_PASSWORD`).

Akun demo per role (password `demo`): `sales`, `salesmgr`, `purchase`, `gudang`, `produksi`, `qc`, `finance`.
Detail role, access rights dan record rules: [docs/security.md](docs/security.md). CRM pipeline: [docs/crm.md](docs/crm.md). Activities: [docs/activities.md](docs/activities.md). Pivot & Graph: [docs/reporting.md](docs/reporting.md). Project: [docs/project.md](docs/project.md). Sales Teams: [docs/sales-teams.md](docs/sales-teams.md). Calendar: [docs/calendar.md](docs/calendar.md). Manufacturing Overview: [docs/manufacturing-overview.md](docs/manufacturing-overview.md). Employees: [docs/employees.md](docs/employees.md). Shop Floor: [docs/shop-floor.md](docs/shop-floor.md). Time Off: [docs/time-off.md](docs/time-off.md). Replenishment: [docs/replenishment.md](docs/replenishment.md). Master Production Schedule: [docs/mps.md](docs/mps.md). Unbuild Orders: [docs/unbuild.md](docs/unbuild.md). Tekan `Ctrl+K` untuk mencari menu.
Database SQLite `backend/erp.db` dibuat dan diisi data contoh otomatis saat pertama jalan.

Catatan: konfigurasi (akun, jurnal, gudang, operation type) mengikuti instance Odoo sumber; nomor rekening bank disamarkan.
