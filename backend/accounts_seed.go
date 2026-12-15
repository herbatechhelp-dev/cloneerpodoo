package main

// Chart of accounts read from the live instance (231 accounts): code | name | type | R = reconcilable.
const chartOfAccounts = `11110001|Kas|asset_cash|R
11110002|Cash|asset_cash|
11110010|Kas Kecil|asset_cash|R
11110012|Brankas Herbatech|asset_cash|
11110013|BMT Emas|asset_cash|
11110014|DOC|asset_cash|
11110015|BMT Emas Giro|asset_cash|
11110020|Cash in Hand|asset_cash|R
11120001|Bank Suspense|liability_current|R
11120002|Outstanding Receipts|asset_current|R
11120003|Outstanding Payments|asset_current|R
11120004|Bank Syariah Indonesia - Herbatech xxxxxx1187|asset_cash|R
11120005|Bank Muamalat-Herbatech xxxxxx0249|asset_cash|
11120006|Bank Suspense Account|asset_current|
11120007|Outstanding Receipts|asset_current|R
11120008|Outstanding Payments|asset_current|R
11120009|11110011|asset_cash|
11120010|DOC (copy)|asset_cash|
11120011|Outstanding Receipts|asset_current|R
11120012|Outstanding Payments|asset_current|R
11210010|Piutang Usaha|asset_receivable|R
11210011|Piutang Karyawan|asset_current|R
11210012|Piutang-BPJS TK|asset_current|
11210013|Piutang BPJS-Kesehatan|asset_current|
11210014|Piutang Lain-Lain|asset_receivable|R
11210015|Piutang Persediaan|asset_current|
11210020|Employee Liabilities|asset_current|R
11300101|Persediaan Barang Jadi|asset_current|
11300102|Persediaan Barang dalam Proses|asset_current|
11300103|Persediaan Bahan Baku|asset_current|
11300104|Persediaan Bahan Kemas|asset_current|
11300105|Persediaan Bahan Pembantu|asset_current|
11300110|Jasa Maklon|asset_current|
11300115|Persediaan Barang Retur|asset_current|
11300180|Persediaan Lain-Lain|asset_current|
11410010|Sewa Gedung Dibayar Di Muka|asset_current|
11410011|Software Subscription|asset_current|
11410012|Renovasi Bangunan Sewa|asset_current|
11410020|Asuransi Dibayar Di Muka|asset_current|
11410030|Prepaid Advertisement-Free|asset_prepayments|
11510010|Prepaid Tax PPh 21|asset_prepayments|
11510020|Pajak Dibayar Di Muka PPh 22|asset_prepayments|
11510030|Pajak Dibayar Di Muka PPh 23|asset_prepayments|
11510040|Pajak Dibayar Di Muka PPh 25|asset_prepayments|
11510050|Prepaid Tax Pph 28A|asset_prepayments|
11510060|Prepaid Tax 4 (2)|asset_prepayments|
11510070|Biaya Dibayar Di Muka|asset_current|
11800000|Uang Muka|asset_prepayments|
12210010|Bangunan|asset_fixed|
12210011|Bangunan Dalam Pelaksanaan|asset_fixed|
12210013|Instalasi Electrical|asset_current|
12210020|Kendaraan|asset_fixed|
12210025|Akumulasi Penyusutan Kendaraan|asset_non_current|
12210030|Peralatan Kantor|asset_fixed|
12210035|Akumulasi Penyusutan Peralatan Kantor|asset_non_current|
12210040|Inventaris Kantor|asset_fixed|
12210050|Mesin dan Inventaris Pabrik|asset_fixed|
12210055|Akumulasi Penyusutan Mesin dan Inventaris Pabrik|asset_non_current|
12210125|Logam Mulia|asset_current|
12281010|Akumulasi Penyusutan Bangunan|asset_non_current|
19999991|Liquidity Transfer|asset_current|R
21100010|Utang Usaha|liability_payable|R
21100015|Utang Retur Customer|liability_payable|R
21100020|Shareholder Deposit|liability_current|
21100030|Third-Party Deposit|liability_current|
21100040|Salary Deposit|liability_current|
21100050|Pendapatan Diterima Di Muka|liability_current|R
21210010|Utang PPh 21|liability_current|
21210020|Utang PPh 23|liability_current|
21210030|Utang PPh 25|liability_current|
21210040|Utang Pajak 4 Ayat (2)|liability_current|
21210050|Utang PPh 29|liability_current|
21221009|Utang PPN IN/OUT|liability_current|
21221010|PPN Masukan|liability_current|
21221020|PPN Keluaran|liability_current|
22110010|Pinjaman Bank|liability_current|
22110020|Leasing Deposit|liability_current|
25110010|Beban Listrik yang Masih Harus Dibayar|liability_current|
25110015|Biaya Yang Masih Harus Dibayar|liability_current|
25110020|Jamsostek yang Masih Harus Dibayar|liability_current|
25110030|Beban Air yang Masih Harus Dibayar|liability_current|
25110040|Telp & Internet yang Masih Harus Dibayar|liability_current|
25110050|Beban Keamanan yang Masih Harus Dibayar|liability_current|
25110060|Accrued Payable Bank|liability_current|
25110070|Accrued Payable PBB|liability_current|
25110080|Accrued Payable Business License|liability_current|
25110090|Asuransi yang Masih Harus Dibayar|liability_current|
25110100|Accrued Payable Education|liability_current|
25110110|Accrued Payable Health Insurance/BPJS|liability_current|
25110120|Gaji Yang Masih Harus Dibayar|liability_current|
25110125|Utang Gaji Tenaga Kerja Lepas|liability_current|
25110130|Utang THR|liability_current|
25110140|Utang ZIS|liability_current|
25110150|Utang Kompensasi|liability_current|
25110160|Pembiayaan BMT Karyawan|liability_current|
25110170|Utang BPJS-TK|liability_current|
25110175|Alokasi Selisih BPJS TK|liability_current|
25110180|Utang BPJS Kesehatan|liability_current|
25110185|Alokasi Selisih BPJS Kesehatan|liability_current|
25110190|Utang Karyawan|liability_payable|R
25110200|Utang Dividen|liability_current|
25110210|Utang Tantiem|liability_current|
25110220|Utang BAT|liability_current|
28110010|Uang Muka Penjualan|liability_current|
28110020|Customer Deposit|liability_current|
29000000|Interim Stock|liability_current|
31100010|Modal Awal/ Dasar|equity|
31100020|Modal Disetor|equity|
31100030|Modal yang Belum Disetor|equity|
31100040|Prive (Personal Retrieval)|equity|
31100050|Dividen|equity|
31100060|Tantiem|equity|
31210010|Capital Reserves|equity|
31510010|Past Profit & Loss|equity|
31510020|Ongoing Profit & Loss|equity|
39000000|Historical Balance|equity|R
41000010|Penjualan|income|
41000011|Penjualan Internal|income_other|
41000012|Penjualan Barang Rongsokan|income_other|
41000013|Pendapatan Lain-Lain|income_other|
42000060|Retur Penjualan|income|
42000070|Diskon Penjualan|income|
43000010|Pendapatan Jasa|income_other|
43000011|Pendapatan Bunga|income_other|
43000012|Pendapatan Rework|income_other|
43000013|Pendapatan Bagi Hasil Bank|income_other|
51000010|Harga Pokok Penjualan|expense_direct_cost|
51000020|Beban Alat-alat dan Perlengkapan Produksi|expense_direct_cost|
51000030|Biaya Sanitasi Produksi|expense_direct_cost|
51000040|Biaya Penyusutan Mesin & Inventaris Pabrik|expense_depreciation|
51000050|Biaya Perawatan Mesin dan Inventaris Produksi|expense_direct_cost|
51000060|Biaya Gaji Tenaga Kerja Langsung|expense_direct_cost|
51000070|Jasa Maklon 1|expense_direct_cost|
51000080|Biaya Sewa Mesin/ Peralatan|expense_direct_cost|
51000090|Biaya Solar Genset|expense_direct_cost|
51000100|Biaya Angkut Pembelian|expense_direct_cost|
51000110|Biaya Pengiriman Customer|expense_direct_cost|
51000120|Biaya Pengujian Produk|expense_direct_cost|
51000130|Penyesuaian Persediaan|expense_direct_cost|
51000140|Biaya Pemusnahan Barang|expense_direct_cost|
51000150|Biaya Loss Inventory (Damage Material)|expense_direct_cost|
51000160|Biaya Reject MO|expense_direct_cost|
51000170|Biaya Perbaikan Mesin dan Inventaris Produksi|expense_direct_cost|
51000180|Biaya Rework/ Reproses|expense_direct_cost|
51000190|Biaya Retur|expense_direct_cost|
61100010|Gaji Karyawan|expense|
61100011|Beban THR Karyawan|expense|
61100015|Upah Tenaga Kerja Lepas|expense|
61100020|Bonus Karyawan|expense|
61100025|Beban Alokasi BAT|expense|
61100030|Uang Lembur Karyawan|expense|
61100040|Biaya Mess/ Kos Karyawan|expense|
61100100|Pph 21 Benefit|expense|
63110010|Biaya Pemeliharaan dan Perbaikan Gedung Sewa|expense|
63110011|Biaya Renovasi & Instalasi Bangunan Sewa|expense|
63110012|Biaya Penyusutan Peralatan Kantor|expense_depreciation|
63110013|Biaya Penyusutan Kendaraann|expense_depreciation|
63110019|Biaya Konsumsi|expense|
63110020|Biaya Sewa Gedung|expense|
63110030|Biaya Software|expense|
63110040|Biaya Telekomunikasi|expense|
63110050|Biaya Listrik|expense|
63110060|Biaya Riset dan Pengembangan|expense|
63110070|Biaya Sample Riset dan Pengembangan|expense|
63110075|Biaya Sample Riset dan Pengembangan Eksternal|expense|
63110080|Biaya Registrasi dan Sertifikasi Produk|expense|
63110085|Biaya Audit dan Sertifikasi Perusahaan|expense|
63110100|Beban Lain-lain|expense|
63110110|Biaya Materai|expense|
63110120|Beban Alat-alat dan Perlengkapan|expense|
63110130|Biaya Sanitasi|expense|
63110140|Biaya Internet|expense|
63110150|Biaya Parsel Karyawan|expense|
63110160|Beban ATK|expense|
63110170|Biaya Perizinan Usaha|expense|
63110180|Beban P3K|expense|
63110190|Biaya Pengembangan Karyawan|expense|
63110200|Biaya PDAM|expense|
63110210|Biaya Akta Perusahaan|expense|
63110220|Beban Zakat Perusahaan|expense|
63110230|Biaya Recall & Complain|expense|
64110020|Post Necessities|expense|
65110010|Licensing Fees|expense|
65110020|Biaya Administrasi Bank|expense|
65110025|Biaya Transfer|expense|
65110030|Biaya Konsultasi|expense|
65110040|Biaya sewa|expense|
65110050|Beban Asuransi|expense|R
65110060|Biaya Pemeliharaan Gedung|expense|
65110070|Beban STNK|expense|
65110080|Biaya Pemeliharaan Aset|expense|
65110090|Biaya Pengiriman|expense|
65110100|Beban Pajak PPH 22|expense|
65110110|Beban PPh 4 Ayat (2)|expense|
65110111|Beban Denda Pajak|expense|
65110112|Beban Pajak Penghasilan Badan|expense|
65110130|Beban PPh 21|expense|
65110140|Beban Alokasi PPH 25|expense|
65110150|Beban PPh 23|expense|
66110010|Biaya Bahan Bakar|expense|
66110020|Beban Servis Kendaraan|expense|
66110030|Beban Parkir dan Tol|expense|
66110040|Pajak Kendaraan|expense|
66110050|Beban Asuransi Kendaraan|expense|
66110060|Biaya Transportasi|expense|
66110070|Fee Management|expense|
66110080|Biaya Servis Kantor|expense|
67100010|Office Building|expense_depreciation|
67100020|Vehicle|expense_depreciation|
67100030|Office Supplies|expense_depreciation|
69000000|Other Expenses|expense|
69000090|Biaya CSR|expense|
69000091|Beban Operasional Rumah Tangga|expense|
69000092|Biaya Perjalanan Dinas|expense|
69000093|Kegiatan Internal|expense|
69000094|Beban Sumbangan|expense|
81100010|Interest Income|income_other|
81100020|Deposit Income|income_other|
81100030|Foreign Exchange Gain|income_other|
81100040|Other Income|income_other|
81100050|Gain on Sale of Fixed Assets|income_other|
91100010|Interest Expense|expense|
91100020|Foreign Exchange Loss|expense|
91100030|Loss on Sale of Fixed Assets|expense|
99900001|Cash Difference Loss|expense|
99900002|Cash Difference Gain|income|
99900003|Cash Discount Loss|expense|
99900004|Cash Discount Gain|income_other|
99900005|Cash Difference Gain|income_other|
99900006|Cash Difference Loss|expense|
99999900|Undistributed Profits/Losses|equity_unaffected|`

// Journals: code, name, type, default account code, sequence prefix (%Y/%M replaced), padding.
var journalSeed = []struct {
	code, name, typ, account, prefix string
	pad                              int
}{
	{"INV", "Customer Invoices", "sale", "41000010", "INV-2/%Y/%M/", 5},
	{"BILL", "Vendor Bills", "purchase", "51000010", "BILL/%Y/%M/", 4},
	{"MISC", "Miscellaneous Operations", "general", "", "MISC/%Y/%M/", 4},
	{"EXCH", "Exchange Difference", "general", "", "EXCH/%Y/%M/", 4},
	{"CABA", "Cash Basis Taxes", "general", "", "CABA/%Y/%M/", 4},
	{"BSI", "Bank Syariah Indonesia - Herbatech xxxxxx1187", "bank", "11120004", "PBNK1/%Y/%M/", 5},
	{"CSH1", "Cash", "cash", "11110002", "CSH1/%Y/", 5},
	{"STJ", "Inventory Valuation", "general", "", "STJ/%Y/%M/", 4},
	{"SLR", "Salaries", "general", "", "SLR/%Y/%M/", 4},
	{"AMRT", "Amortization", "general", "", "AMRT/%Y/%M/", 4},
	{"CSH2", "Brankas Erdigma", "bank", "11110012", "CSH2/%Y/", 5},
	{"BMT1", "BMT Emas-Herbatech", "bank", "11110013", "BMT1/%Y/", 5},
	{"MMT", "Bank Muamalat-xxxxxx0249", "bank", "11120005", "MMT/%Y/", 5},
	{"PC", "Kas Kecil", "bank", "11110010", "PC/%Y/", 5},
	{"DOC", "DOC", "bank", "11110014", "DOC/%Y/", 5},
	{"AJP-I", "Adjustment Journal Inventory", "general", "", "AJP-I/%Y/%M/", 4},
	{"AJP-U", "Adjustment Journal Umum", "general", "", "AJP-U/%Y/%M/", 4},
	{"BMTG", "BMT-xxxxxx5701 (GIRO)", "bank", "11110015", "BMTG/%Y/", 5},
}
