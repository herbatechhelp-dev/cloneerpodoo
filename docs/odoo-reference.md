# Referensi konfigurasi Odoo asli (dibaca read-only, 14 Des 2026)

Sumber: `get_views`, `fields_get`, `search_read` lewat sesi login pengguna. Dipakai untuk menyamakan field, penomoran, dan gudang di tiruan.

## Penomoran
| Dokumen | Format |
|---|---|
| Sales Order | `SO-00101/HERBATECH/MM/YYYY` (pad 5) |
| Purchase Order | `PO-001/HERBATECH/MM/YYYY` (pad 3) |
| Quality Check / Alert | `QC00001` / `QA00001` |
| MO | dari operation type: `PROD1/RUAHAN/YYYY/`, `PROD1/PRIMER/YYYY/`, `PROD1/SEKUNDER/YYYY/`, `WH/MO/` |
| Transfer | dari operation type, mis. `WHRM/IN/`, `WHPM/QCR/`, `WHFG/OUT/` |

## Gudang
WH (PT Herbatech Innopharma Industry), WHRM (Gudang Raw Material), WHPM (Gudang Packaging Material), WHFG (Gudang Finish Good), PROD1 (Produksi Utama), MIN (Machines & Inventory), GWE (Gudang Work Equipment), Retur (Gudang Return).

## Operation types penting
- Receipts WHRM: Vendors → WHRM/Karantina (`WHRM/IN/`); WHPM: Vendors → WHPM/Karantina (`WHPM/IN/`)
- QC Release (Karantina > Stock): WHRM (`WHRM/QCR/`), WHPM (`WHPM/QCR/`)
- Pindah ke REJECT, Retur ke Vendor Asal (WHRM/WHPM)
- WHRM/Stock > Ruahan&Primary, WHPM/Stock > Primary & Secondary (supply produksi)
- Manufacturing Ruahan: PROD1/Raw Material → PROD1/Manufacturing Ruahan
- Manufacturing Primary Packaging: PROD1/Manufacturing Ruahan → PROD1/Primary
- Manufacturing Secondary Packaging: PROD1/Primary → PROD1/Secondary
- PROD1/Sekunder > WHFG/Karantina, WHFG/Karantina > WHFG/Stock
- Delivery Orders: WH, WHFG, Retur, MIN

## Field kustom
- `stock.lot.x_status_qc` (Status QC): karantina = KARANTINA (menunggu QC), release = UNLOCKED (Release QC), reject = REJECT TOTAL (Fail QC)
- `stock.picking`: x_no_do, x_no_memo, x_no_bstb, x_shift (1/2/3); tab Additional Info (carrier, police no, driver); tab "Checklist Penerimaan Bahan" (11 butir Sesuai/Tidak Sesuai + Kesimpulan + Keterangan)
- `mrp.production`: x_studio_transfered/retained/sample/reject/previous; komponen: beginning, usage, loss, reject GA, reject sup., ending
- `sale.order.line.x_label` (Label)

## Lain-lain
- Status alert: New, Confirmed, Action Proposed, Solved. Tim: Main Quality Team.
- Tipe QC: Instructions, Take a Picture, Pass - Fail, Measure, Worksheet, Spreadsheet, dll.
- Payment terms: Immediate Payment, 15/21/30/45 Days, End of Following Month, dll. Pricelist: Default IDR pricelist. Sales team: Sales.
- Pajak penjualan/pembelian 11%, 12%, 0% (termasuk varian "Include").
- Kategori produk: Raw Materials, Packaging Materials, Finished Goods, Jasa Maklon, dll.
