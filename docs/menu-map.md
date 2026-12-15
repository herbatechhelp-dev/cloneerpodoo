# Peta menu Odoo 19.0+e (<database>)

Sumber: `/web/webclient/load_menus` dan `ir.ui.menu` (hanya baca). Total 631 entri menu termasuk Settings > Technical; semuanya ada di `backend/menus.go` beserta grupnya (lihat docs/security.md).
Tema: dark home screen, banner merah "Database neutralized for testing". Company: PT Herbatech Innopharma Industry.

## 24 aplikasi (urutan home screen)
Contacts, CRM, Time Off, Discuss, Calendar, Appointments,
Sales, To-do, Knowledge, Dashboards, Accounting, Project,
Planning, Surveys, Purchase, Inventory, Manufacturing, Shop Floor,
Quality, Maintenance, Sign, Employees, Apps, Settings

## Struktur per aplikasi (ringkas)
- **Discuss**: Channels; Config (Notifications, Voice & Video, Canned Responses, Roles)
- **Calendar**: Calendar, Appointments, Reporting, Config
- **Appointments**: Appointments, Shared Links, Schedule (Resources/Staff Bookings), Reporting (Bookings, Answers), Config (Reminders, Resources, Resource Leaves, Questions)
- **Knowledge**: Home, Articles
- **Contacts**: Contacts; Config (Tags, Industries, Localization: Countries/States/Country Group, Bank Accounts)
- **CRM**: Sales (My Pipeline, My Activities, My Quotations, Teams, Customers); Reporting (Forecast, Pipeline, Leads, Activities); Config (Teams, Activities, Pipeline: Tags/Lost Reasons, Lead Generation)
- **Sales**: Orders (Quotations, Orders, Teams, Customers); To Invoice; Products (Products, Variants, Pricelists); Reporting; Config (Headers/Footers, Tags, Attributes, Combo, Categories, Units, Payment Providers)
- **Dashboards**: Dashboards, Config
- **Accounting**: Dashboard; Customers (Invoices, Credit Notes, Payments, Products); Vendors (Bills, Refunds, Payments); Accounting (Journal Entries, Transfers, Analytic Items/Budget, Assets, Loans, Closing: Reconcile/Tax Returns/Lock Dates); Review (Journal Items, Audit, Inventory valuation, Regularization, Logs); Reporting (Balance Sheet, P&L, Cash Flow, General Ledger, Trial Balance, Partner Ledger, Aged Receivable/Payable, Tax Report, Management); Config (Chart of Accounts, Taxes, Journals, Currencies, Fiscal Positions, Payment Terms, Analytic)
- **Project**: Projects; Tasks (My/All); Reporting (Tasks Analysis, Customer Ratings); Config
- **Planning**: My Planning
- **Surveys**: Surveys, Participants, Questions & Answers
- **Purchase**: Orders (RFQ, Purchase Orders, Vendors); Products; Reporting; Config
- **Inventory**: Overview; Operations (Transfers: Receipts/Deliveries/Internal/Manufacturings, Adjustments, Procurement, "Status Batch QC (PRD)" = menu custom); Products (Lots/Serial); Reporting (Stock, Locations, Moves History); Config (Warehouses, Operation Types, Locations, Routes, Rules, Storage Categories, Putaway)
- **Manufacturing**: Overview; Operations (MO, Work Orders, Unbuild, Scrap); Planning (Gantt, MPS); Products (BoM); Reporting (OEE, Production Analysis); Config (Work Centers, Operations)
- **Shop Floor**: tablet UI untuk work order
- **Quality**: Overview; Quality Control (Control Points, Checks, Alerts); Reporting; Config (Teams, Worksheets)
- **Maintenance**: Requests Analysis; Config (Teams, Equipment Categories)
- **Sign**: Documents (My/All), Templates, Reports ("Green Savings"), Config
- **Employees**: Directory
- **Time Off**: My Time (Dashboard, Time Off, Allocations), Overview
- **Apps**: Modules
- **Settings**: General Settings, Users & Companies (Users, Companies)

Catatan: menu "Status Batch QC (PRD)" di Inventory kemungkinan kustom dari Herbatech (industri farmasi/herbal), perlu dicek.
