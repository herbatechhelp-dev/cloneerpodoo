package main

// Menu tree mirrors the Odoo 19 instance (see docs/menu-map.md).
// Model is set only where a generic view is implemented; other items are placeholders.

type Menu struct {
	Name     string `json:"name"`
	Model    string `json:"model,omitempty"`
	Filter   string `json:"filter,omitempty"` // e.g. "state=draft,sent"
	View     string `json:"view,omitempty"`   // custom client view instead of list
	Icon     string `json:"icon,omitempty"`
	Color    string `json:"color,omitempty"`
	Children []Menu `json:"children,omitempty"`
}

func m(name string, children ...Menu) Menu { return Menu{Name: name, Children: children} }
func mm(name, model string) Menu           { return Menu{Name: name, Model: model} }
func mf(name, model, filter string) Menu   { return Menu{Name: name, Model: model, Filter: filter} }
func mv(name, view string) Menu            { return Menu{Name: name, View: view} }
func app(name, icon, color string, children ...Menu) Menu {
	return Menu{Name: name, Icon: icon, Color: color, Children: children}
}

var Menus = []Menu{
	app("Contacts", "👤", "#1f9e8c", mm("Contacts", "res.partner"),
		m("Configuration", m("Contact Tags"), m("Industries"), m("Localization", m("Countries"), m("Fed. States"), m("Country Group")), m("Bank Accounts", m("Banks"), m("Bank Accounts")))),
	app("CRM", "◆", "#17a398", m("Sales", m("My Pipeline"), m("My Activities"), m("My Quotations"), m("Teams"), m("Customers")),
		m("Reporting", m("Forecast"), m("Pipeline"), m("Leads"), m("Activities")),
		m("Configuration", m("Settings"), mm("Sales Teams", "crm.team"), m("Activities"), m("Pipeline"), m("Lead Generation"))),
	app("Time Off", "☂", "#e8833a", m("My Time", m("Dashboard"), m("My Time Off"), m("My Allocations")), m("Overview")),
	app("Discuss", "💬", "#ff6a3d", m("Discuss"), m("Channels"), m("Configuration", m("Notifications"), m("Voice & Video"), m("Canned Responses"), m("Roles"))),
	app("Calendar", "31", "#f3a712", m("Calendar"), m("Appointments"), m("Reporting"), m("Configuration")),
	app("Appointments", "31✓", "#3b6ea5", m("Appointments"), m("Shared Links"), m("Schedule", m("Resources Bookings"), m("Staff Bookings")),
		m("Reporting", m("Bookings"), m("Answers")), m("Configuration", m("Reminders"), m("Resources"), m("Resource Leaves"), m("Questions"))),
	app("Sales", "📊", "#e8a33a",
		m("Orders", mf("Quotations", "sale.order", "state=draft,sent,cancel"), mf("Orders", "sale.order", "state=sale"), mm("Sales Teams", "crm.team"), mm("Customers", "res.partner")),
		m("To Invoice", m("Orders to Invoice"), m("Orders to Upsell")),
		m("Products", mm("Products", "product.template"), m("Product Variants"), mm("Pricelists", "product.pricelist")),
		m("Reporting", m("Sales"), m("Salespersons"), m("Products"), m("Customers")),
		m("Configuration", m("Settings"), mm("Sales Teams", "crm.team"), m("Sales Orders", m("Headers/Footers"), m("Tags")), m("Products", m("Attributes"), m("Combo Choices"), mm("Categories", "product.category"), m("Product Tags"), mm("Units & Packagings", "uom.uom")), m("Online Payments"), m("Activities"))),
	app("To-do", "✔", "#1d7a8c"),
	app("Knowledge", "🔖", "#2a9d8f", m("Home"), m("Articles")),
	app("Dashboards", "▦", "#6c63ff", m("Dashboards"), m("Configuration", m("Dashboards"))),
	app("Accounting", "%", "#e76f51",
		mv("Dashboard", "accounting-dashboard"),
		m("Customers", mf("Invoices", "account.move", "move_type=out_invoice"), mf("Credit Notes", "account.move", "move_type=out_refund"),
			mf("Payments", "account.payment", "partner_type=customer"), mm("Products", "product.template"), mm("Customers", "res.partner")),
		m("Vendors", mf("Bills", "account.move", "move_type=in_invoice"), mf("Refunds", "account.move", "move_type=in_refund"),
			mf("Payments", "account.payment", "partner_type=supplier"), mm("Products", "product.template"), mm("Vendors", "res.partner")),
		m("Accounting", m("Transactions", mm("Journal Entries", "account.move"), mm("Journal Items", "account.move.line"), m("Transfers"), m("Analytic Items"), m("Analytic Budget")),
			m("Assets & Liabilities", m("Assets"), m("Loans")), m("Closing", m("Reconcile"), m("Tax Returns"), m("Lock Dates"))),
		m("Review", m("Control", mm("Journal Items", "account.move.line"), m("Journal Audit")), m("Audit"), m("Inventory", mv("Inventory Valuation", "stock-valuation-closing")), m("Regularization Entries"), m("Purchases"), m("Sales"), m("Logs")),
		m("Reporting", m("Statement Reports", mv("Balance Sheet", "report/balance-sheet"), mv("Profit and Loss", "report/profit-and-loss"), m("Cash Flow Statement")),
			m("Ledgers", mv("General Ledger", "report/general-ledger"), mv("Trial Balance", "report/trial-balance")),
			m("Partner Reports", mv("Partner Ledger", "report/partner-ledger"), mv("Aged Receivable", "report/aged-receivable"), mv("Aged Payable", "report/aged-payable")),
			m("Taxes & Fiscal", m("Tax Report")), m("Management")),
		m("Configuration", m("Settings"),
			m("Accounting", mm("Chart of Accounts", "account.account"), mm("Taxes", "account.tax"), mm("Journals", "account.journal"), m("Currencies"), m("Fiscal Positions")),
			m("Invoicing", mm("Payment Terms", "account.payment.term"), m("Follow-up Levels"), m("Incoterms")), m("Analytic Accounting"))),
	app("Project", "✓", "#e0457b", m("Projects"), m("Tasks", m("My Tasks"), m("All Tasks")), m("Reporting", m("Tasks Analysis"), m("Customer Ratings")),
		m("Configuration", m("Settings"), m("Projects"), m("Tags"), m("Activity Types"), m("Project Roles"))),
	app("Planning", "▤", "#2ec4b6", m("My Planning")),
	app("Surveys", "☰", "#3a86ff", m("Surveys"), m("Participants"), m("Questions & Answers", m("Questions"), m("Suggested Values"), m("Detailed Answers"))),
	app("Purchase", "💳", "#8e5ea2",
		m("Orders", mf("Requests for Quotation", "purchase.order", "state=draft,sent,cancel"), mf("Purchase Orders", "purchase.order", "state=purchase"), mm("Vendors", "res.partner")),
		m("Products", mm("Products", "product.template"), m("Product Variants")),
		m("Reporting", m("Purchase")), m("Configuration", m("Settings"), m("Vendor Pricelists"), m("Products"))),
	app("Inventory", "⬢", "#7b4ecb", mv("Overview", "inventory-overview"),
		m("Operations",
			m("Transfers", mf("Receipts", "stock.picking", "picking_type=incoming"), mf("Deliveries", "stock.picking", "picking_type=outgoing"), mf("Internal", "stock.picking", "picking_type=internal"), mm("Manufacturings", "mrp.production")),
			m("Adjustments", mm("Physical Inventory", "stock.quant"), mm("Scrap", "stock.scrap")),
			m("Procurement", m("Replenishment")),
			mf("Status Batch QC (PRD)", "stock.lot", "qc_state=pending,rejected")),
		m("Products", mm("Products", "product.template"), m("Product Variants"), mm("Lots / Serial Numbers", "stock.lot")),
		m("Reporting", mm("Stock", "stock.quant"), mm("Locations", "stock.location"), mf("Moves History", "stock.move", "state=done"), mm("Valuation", "stock.valuation.layer")),
		m("Configuration", m("Settings"), m("Warehouse Management", mm("Warehouses", "stock.warehouse"), mm("Operations Types", "stock.picking.type"), mm("Locations", "stock.location"), m("Routes"), m("Rules"), m("Storage Categories"), m("Putaway Rules")), m("Products", mm("Categories", "product.category"), m("Attributes"), mm("Units & Packagings", "uom.uom")))),
	app("Manufacturing", "🏭", "#2fa36b", mf("Overview", "mrp.production", "state=confirmed,progress"),
		m("Operations", mm("Manufacturing Orders", "mrp.production"), mm("Work Orders", "mrp.workorder"), m("Unbuild Orders"), mm("Scrap", "stock.scrap")),
		m("Planning", mm("Work Orders", "mrp.workorder"), m("MPS")),
		m("Products", mm("Products", "product.template"), m("Product Variants"), mm("Bills of Materials", "mrp.bom"), mm("Lots/Serial Numbers", "stock.lot")),
		m("Reporting", mm("Work Orders", "mrp.workorder"), m("Overall Equipment Effectiveness"), mf("Production Analysis", "mrp.production", "state=done")),
		m("Configuration", m("Settings"), mm("Work Centers", "mrp.workcenter"), mm("Operations", "mrp.routing.workcenter"))),
	app("Shop Floor", "▣", "#2d7dd2", m("Shop Floor")),
	app("Quality", "🔍", "#a23bb8", mf("Overview", "quality.check", "quality_state=none"),
		m("Quality Control", mm("Control Points", "quality.point"), mm("Quality Checks", "quality.check"), mm("Quality Alerts", "quality.alert")),
		m("Products", mm("Products", "product.template"), m("Product Variants"), mm("Lots/Serial Numbers", "stock.lot")),
		m("Reporting", mf("Quality Check Analysis", "quality.check", "quality_state=pass,fail"), mm("Quality Alerts Analysis", "quality.alert")),
		m("Configuration", mm("Quality Teams", "quality.alert.team"), m("Quality Worksheets"))),
	app("Maintenance", "🔧", "#3b6fb6", m("Requests Analysis"), m("Configuration", m("Settings"), m("Maintenance Teams"), m("Equipment Categories"))),
	app("Sign", "✍", "#4a6fa5", m("Documents", m("My Documents"), m("All Documents")), m("Templates"), m("Reports"), m("Configuration", m("Settings"), m("Tags"))),
	app("Employees", "👥", "#8f5fe8", m("Directory")),
	app("Apps", "◍", "#e63946", m("Apps", m("Modules"))),
	app("Settings", "⚙", "#f4a261", m("General Settings"), m("Users & Companies", mm("Users", "res.users"), mm("Companies", "res.company"))),
}
