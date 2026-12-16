package main

// Menu tree mirrors the live Odoo 19 instance (ir.ui.menu, 631 entries incl. Settings > Technical),
// in the home-screen order of the live user. Groups are the menu's group_ids (same ids as res.groups):
// a menu is shown when the user has one of them and can read its model.
// Res is the Odoo model behind a menu the clone does not implement yet (shown as a placeholder).

type Menu struct {
	Name     string `json:"name"`
	Model    string `json:"model,omitempty"`
	Filter   string `json:"filter,omitempty"` // e.g. "state=draft,sent"
	View     string `json:"view,omitempty"`   // custom client view instead of list
	Mode     string `json:"mode,omitempty"`   // default view of the action: pivot / graph
	Ctx      string `json:"ctx,omitempty"`    // pivot/graph defaults: rows=..&cols=..&measures=..&chart=bar
	Res      string `json:"res,omitempty"`    // Odoo model of a not-yet-implemented menu
	Icon     string `json:"icon,omitempty"`
	Color    string `json:"color,omitempty"`
	Groups   []int  `json:"-"`
	Children []Menu `json:"children,omitempty"`
}

func m(name string, children ...Menu) Menu { return Menu{Name: name, Children: children} }
func mm(name, model string) Menu           { return Menu{Name: name, Model: model} }
func mf(name, model, filter string) Menu   { return Menu{Name: name, Model: model, Filter: filter} }
func mv(name, view string) Menu            { return Menu{Name: name, View: view} }
func x(name, res string) Menu              { return Menu{Name: name, Res: res} }
func app(name, icon, color string, children ...Menu) Menu {
	return Menu{Name: name, Icon: icon, Color: color, Children: children}
}
func (mn Menu) G(groups ...int) Menu { mn.Groups = groups; return mn }

// P / Gr open the action in pivot / graph view with the given defaults (Odoo view_mode + context).
func (mn Menu) P(ctx string) Menu  { mn.Mode, mn.Ctx = "pivot", ctx; return mn }
func (mn Menu) Gr(ctx string) Menu { mn.Mode, mn.Ctx = "graph", ctx; return mn }
func (mn Menu) Cal() Menu          { mn.Mode = "calendar"; return mn }

// group ids used below (see security.go)
const (
	gUser, gAccessRights, gSettings, gTechnical        = 1, 2, 4, 7
	gSaleOwn, gSaleAll, gSaleAdmin                     = 21, 22, 23
	gAccReadonly, gInvoicing, gBookkeeper, gAccAdmin   = 25, 26, 27, 28
	gInvBanks                                          = 102
	gPurchUser, gPurchAdmin                            = 59, 60
	gStockUser, gStockAdmin                            = 66, 67
	gMrpUser, gMrpAdmin                                = 82, 83
	gQcUser, gQcAdmin                                  = 89, 90
	gMultiLoc, gLots, gRoutes, gPackages, gOwners      = 64, 68, 72, 71, 73
	gVariants, gPricelist, gUom, gAnalytic, gMultiCur  = 19, 16, 12, 15, 6
	gWorkorders, gShopFloor, gMaintenance              = 84, 99, 81
	gEmpOfficer, gEmpAdmin, gEmpManager                = 39, 40, 93
	gLeaveResp, gLeaveOfficer, gLeaveAdmin             = 104, 105, 106
	gPayOfficer, gPayAdmin                             = 96, 97
	gProjUser, gProjAdmin, gProjStages                 = 51, 52, 54
	gPlanUser, gPlanAdmin                              = 49, 50
	gApptUser, gApptAdmin                              = 43, 44
	gSurveyUser, gSignUser, gSignAdmin, gContactCreate = 41, 47, 48, 9
	gQuotationTpl, gCashRounding, gFiscalYears         = 38, 30, 63
	gInalterability, gLeadMenu, gRecurring             = 103, 110, 111
)

func settingsMenu() Menu { return mm("Settings", "res.company").G(gSettings) }

var Menus = []Menu{
	app("Contacts", "👤", "#1f9e8c", mm("Contacts", "res.partner"),
		m("Configuration",
			mm("Contact Tags", "res.partner.category"), mm("Industries", "res.partner.industry"),
			m("Localization", mm("Countries", "res.country"), mm("Fed. States", "res.country.state"), mm("Country Group", "res.country.group")),
			m("Bank Accounts", mm("Banks", "res.bank"), mm("Bank Accounts", "res.partner.bank"))).G(gSaleAdmin, gSettings)).G(gContactCreate, gUser),

	app("CRM", "◆", "#17a398",
		m("Sales", mv("My Pipeline", "crm-pipeline"), mv("My Activities", "activities?model=crm.lead").G(gSaleOwn), mf("My Quotations", "sale.order", "state=draft,sent"),
			mv("Teams", "sales-teams"), mm("Customers", "res.partner")),
		mf("Leads", "crm.lead", "type=lead").G(gLeadMenu),
		m("Reporting", mv("Forecast", "crm-pipeline?group=forecast"), mf("Pipeline", "crm.lead", "type=opportunity").Gr("rows=stage_id&measures=__count&chart=bar"), mm("Leads", "crm.lead").P("rows=user_id&cols=stage_id&measures=expected_revenue,__count"),
			mv("Activities", "activities?model=crm.lead&all=1")).G(gSaleOwn),
		m("Configuration", settingsMenu(),
			mm("Sales Teams", "crm.team"), mm("Teams Members", "crm.team.member").G(gTechnical),
			m("Activities", mm("Activity Types", "mail.activity.type"), x("Activity Plans", "mail.activity.plan").G(gSaleAdmin)),
			x("Recurring Plans", "crm.recurring.plan").G(gRecurring),
			m("Pipeline", mm("Stages", "crm.stage").G(gTechnical), mm("Tags", "crm.tag"), mm("Lost Reasons", "crm.lost.reason")).G(gSaleAdmin),
			m("Lead Generation", x("Lead Mining Requests", "crm.iap.lead.mining.request"))).G(gSaleAdmin)).G(gSaleOwn, gSaleAdmin),

	app("Time Off", "☂", "#e8833a",
		m("My Time", mm("Dashboard", "hr.leave").Cal(), mm("My Time Off", "hr.leave"), x("My Allocations", "hr.leave.allocation")),
		mm("Overview", "hr.leave").Cal(),
		m("Management", mf("Time Off", "hr.leave", "state=confirm"), x("Allocations", "hr.leave.allocation")).G(gLeaveResp),
		m("Reporting", mm("by Employee", "hr.leave").P("rows=employee_id&cols=holiday_status_id&measures=number_of_days"), mm("by Type", "hr.leave").Gr("rows=holiday_status_id&measures=number_of_days&chart=pie"), x("Balance", "hr.leave.employee.type.report").G(gLeaveAdmin)).G(gLeaveOfficer),
		m("Configuration", mm("Time Off Types", "hr.leave.type"), x("Accrual Plans", "hr.leave.accrual.plan"), x("Public Holidays", "resource.calendar.leaves"),
			x("Mandatory Days", "hr.leave.mandatory.day"), mm("Activity Types", "mail.activity.type").G(gTechnical)).G(gLeaveAdmin)).G(gUser),

	app("Discuss", "💬", "#ff6a3d", x("Discuss", "discuss.channel"), x("Channels", "discuss.channel"),
		m("Configuration", x("Notifications", "res.users.settings"), x("Voice & Video", "res.users.settings"), x("Canned Responses", "mail.canned.response"), x("Roles", "res.role")),
		m("Technical", x("Call History", "discuss.call.history")).G(gTechnical)).G(gUser),

	app("Calendar", "31", "#f3a712", mm("Calendar", "calendar.event").Cal().G(gUser), x("Appointments", "appointment.type"), mm("Reporting", "calendar.event"),
		m("Configuration", settingsMenu(), x("Reminders", "calendar.alarm").G(gTechnical)).G(gSettings, gTechnical)).G(gUser),

	app("Appointments", "31✓", "#3b6ea5", x("Appointments", "appointment.type"), x("Shared Links", "appointment.invite").G(gApptUser),
		m("Schedule", x("Resources Bookings", "appointment.type").G(gApptAdmin), x("Staff Bookings", "appointment.type").G(gApptAdmin)).G(gApptUser),
		m("Reporting", mm("Bookings", "calendar.event"), x("Answers", "appointment.answer.input")),
		m("Configuration", x("Reminders", "calendar.alarm").G(gApptAdmin), x("Resources", "appointment.resource").G(gApptAdmin),
			x("Resource Leaves", "resource.calendar.leaves").G(gApptAdmin), x("Questions", "appointment.question").G(gApptUser)).G(gApptUser)).G(gUser),

	app("Sales", "📊", "#e8a33a",
		m("Orders", mf("Quotations", "sale.order", "state=draft,sent,cancel").G(gSaleOwn), mf("Orders", "sale.order", "state=sale").G(gSaleOwn),
			mv("Sales Teams", "sales-teams").G(gSaleAdmin), mm("Customers", "res.partner").G(gSaleOwn)),
		m("To Invoice", mf("Orders to Invoice", "sale.order", "invoice_status=to invoice"), mf("Orders to Upsell", "sale.order", "invoice_status=upselling")).G(gSaleOwn),
		m("Products", mm("Products", "product.template"), mm("Product Variants", "product.template").G(gVariants), mm("Pricelists", "product.pricelist").G(gPricelist)).G(gSaleOwn),
		m("Reporting", mf("Sales", "sale.order", "state=sale").Gr("rows=date_order:month&measures=amount_untaxed&chart=bar"), mf("Salespersons", "sale.order", "state=sale").Gr("rows=user_id&measures=amount_untaxed&chart=bar"), mm("Products", "sale.order.line").P("rows=product_id&measures=product_uom_qty,price_subtotal"), mf("Customers", "sale.order", "state=sale").P("rows=partner_id&cols=date_order:month&measures=amount_untaxed")).G(gSaleAdmin),
		m("Configuration", settingsMenu(), mm("Sales Teams", "crm.team"),
			m("Sales Orders", x("Quotation Templates", "sale.order.template").G(gQuotationTpl), x("Headers/Footers", "quotation.document"), mm("Tags", "crm.tag")),
			m("Products", mm("Attributes", "product.attribute").G(gVariants), x("Combo Choices", "product.combo"), mm("Categories", "product.category"),
				mm("Product Tags", "product.tag"), mm("Units & Packagings", "uom.uom").G(gUom)),
			m("Online Payments", x("Payment Providers", "payment.provider"), x("Payment Methods", "payment.method"),
				x("Payment Tokens", "payment.token").G(gTechnical), x("Payment Transactions", "payment.transaction").G(gTechnical)).G(gSettings),
			m("Activities", mm("Activity Types", "mail.activity.type").G(gTechnical), x("Activity Plans", "mail.activity.plan").G(gSaleAdmin))).G(gSaleAdmin)),

	app("To-do", "✔", "#1d7a8c", mm("To-do", "project.task")),

	app("Knowledge", "🔖", "#2a9d8f", mm("Home", "knowledge.article"), mm("Articles", "knowledge.article"),
		m("Configuration", x("Members", "knowledge.article.member").G(gSettings), x("Favorites", "knowledge.article.favorite").G(gSettings),
			x("Trashed", "knowledge.article").G(gSettings), x("Stages", "knowledge.article.stage")).G(gTechnical)),

	app("Dashboards", "▦", "#6c63ff", mv("Dashboards", "accounting-dashboard"), m("Configuration", x("Dashboards", "spreadsheet.dashboard.group"))),

	app("Accounting", "%", "#e76f51",
		mv("Dashboard", "accounting-dashboard").G(gAccReadonly, gInvBanks),
		m("Customers", mf("Invoices", "account.move", "move_type=out_invoice"), mf("Credit Notes", "account.move", "move_type=out_refund"),
			mf("Payments", "account.payment", "partner_type=customer"), mm("Products", "product.template"), mm("Customers", "res.partner")),
		m("Vendors", mf("Bills", "account.move", "move_type=in_invoice"), mf("Refunds", "account.move", "move_type=in_refund"),
			mf("Payments", "account.payment", "partner_type=supplier"), mm("Products", "product.template"), mm("Vendors", "res.partner")),
		m("Accounting",
			m("Transactions", mf("Journal Entries", "account.move", "move_type=entry").G(gAccReadonly), x("Transfers", "account.transfer.model").G(gBookkeeper),
				x("Analytic Items", "account.analytic.line").G(gAnalytic), x("Analytic Budget", "budget.analytic").G(gAccAdmin)).G(gAccReadonly),
			m("Assets & Liabilities", x("Assets", "account.asset").G(gAccReadonly), x("Loans", "account.loan").G(gAccReadonly)),
			m("Closing", mm("Reconcile", "account.move.line").G(gBookkeeper), x("Tax Returns", "account.return"), x("Lock Dates", "account.change.lock.date").G(gAccAdmin),
				x("Secure Entries", "account.secure.entries.wizard").G(gInalterability, gTechnical)).G(gAccReadonly)).G(gAccReadonly),
		m("Review",
			m("Control", mm("Journal Items", "account.move.line").G(gAccReadonly), mv("Journal Audit", "report/general-ledger").G(gAccReadonly)).G(gAccReadonly),
			m("Audit", x("Working Files", "account.return"), x("Annual Report", "audit.report")).G(gAccReadonly),
			m("Inventory", mv("Inventory Valuation", "stock-valuation-closing").G(gAccReadonly), x("Depreciation Schedule", "account.report").G(gAccReadonly),
				x("Loans Analysis", "account.loan.line").G(gAccReadonly)).G(gAccReadonly),
			m("Regularization Entries", x("Unrealized Currencies", "account.report").G(gMultiCur), x("Deferred Expenses", "account.report").G(gAccReadonly),
				x("Deferred Revenues", "account.report").G(gAccReadonly)).G(gAccReadonly),
			m("Purchases", mm("Bill To Receive", "purchase.order.line").G(gAccReadonly), mm("Billed Not Received", "purchase.order.line").G(gAccReadonly)),
			m("Sales", mm("Invoices To Be Issued", "sale.order.line").G(gAccReadonly), mm("Invoiced Not Delivered", "sale.order.line").G(gAccReadonly)),
			m("Logs", mm("Audit Trail", "mail.message"))).G(gAccReadonly),
		m("Reporting",
			m("Statement Reports", mv("Balance Sheet", "report/balance-sheet"), mv("Profit and Loss", "report/profit-and-loss"), x("Cash Flow Statement", "account.report")).G(gAccReadonly, gInvBanks),
			m("Ledgers", mv("General Ledger", "report/general-ledger").G(gAccReadonly, gInvBanks), mv("Trial Balance", "report/trial-balance").G(gAccReadonly, gInvBanks)),
			m("Partner Reports", mv("Partner Ledger", "report/partner-ledger").G(gAccReadonly, gInvBanks), mv("Aged Receivable", "report/aged-receivable").G(gAccReadonly, gInvBanks),
				mv("Aged Payable", "report/aged-payable").G(gAccReadonly, gInvBanks)),
			m("Taxes & Fiscal", x("Tax Report", "account.report").G(gAccReadonly, gInvBanks)),
			m("Management", mf("Invoice Analysis", "account.move", "state=posted").Gr("rows=invoice_date:month&measures=amount_untaxed&chart=line"), x("Analytic Report", "account.analytic.line").G(gAnalytic),
				x("Executive Summary", "account.report").G(gAccReadonly, gInvBanks), x("Budget Report", "budget.report").G(gAccReadonly), x("Product Margins", "product.margin"))).G(gInvoicing, gAccReadonly),
		m("Configuration", settingsMenu(),
			m("Accounting", mm("Chart of Accounts", "account.account").G(gAccReadonly), mm("Taxes", "account.tax"), mm("Journals", "account.journal").G(gAccAdmin),
				mm("Currencies", "res.currency"), mm("Fiscal Positions", "account.fiscal.position"),
				x("Multi-Ledger", "account.journal.group").G(gAccAdmin), x("Tax Groups", "account.tax.group").G(gTechnical), x("Tax Units", "account.tax.unit").G(gTechnical),
				x("Cash Roundings", "account.cash.rounding").G(gCashRounding), x("Account Tags", "account.account.tag").G(gTechnical), x("Account Groups", "account.group").G(gTechnical),
				x("Fiscal Years", "account.fiscal.year").G(gFiscalYears), x("Horizontal Groups", "account.report.horizontal.group").G(gTechnical),
				x("Accounting Reports", "account.report").G(gTechnical), x("Checks", "account.return.check.template"), x("Asset Models", "account.asset").G(gAccReadonly),
				x("Return Types", "account.return.type").G(gAccReadonly), x("Financial Budgets", "account.report.budget").G(gTechnical),
				x("Online Synchronization", "account.online.link").G(gTechnical)).G(gAccAdmin),
			m("Invoicing", mm("Payment Terms", "account.payment.term"), x("Follow-up Levels", "account_followup.followup.line").G(gAccAdmin),
				mm("Incoterms", "account.incoterms").G(gTechnical), mm("Product Categories", "product.category")).G(gInvoicing, gAccReadonly),
			m("Online Payments", x("Payment Providers", "payment.provider"), x("Payment Methods", "payment.method").G(gTechnical),
				x("Payment Tokens", "payment.token").G(gTechnical), x("Payment Transactions", "payment.transaction").G(gTechnical)).G(gAccAdmin),
			m("Analytic Accounting", x("Analytic Distribution Models", "account.analytic.distribution.model"), x("Analytic Accounts", "account.analytic.account"),
				x("Analytic Plans", "account.analytic.plan")).G(gAnalytic)).G(gAccAdmin)).G(gInvoicing, gAccReadonly),

	app("Project", "✓", "#e0457b", mv("Projects", "projects"),
		m("Tasks", mv("My Tasks", "tasks?mine=1"), mm("All Tasks", "project.task")),
		m("Reporting", mm("Tasks Analysis", "project.task").P("rows=project_id&cols=state&measures=__count,allocated_hours"), x("Customer Ratings", "rating.rating")),
		m("Configuration", settingsMenu(), mm("Projects", "project.project"), x("Project Stages", "project.project.stage").G(gProjStages),
			mm("Task Stages", "project.task.type").G(gTechnical), x("Tags", "project.tags"), mm("Activity Types", "mail.activity.type"),
			x("Activity Plans", "mail.activity.plan"), x("Project Roles", "project.role")).G(gProjAdmin)).G(gProjUser, gProjAdmin),

	app("Planning", "▤", "#2ec4b6",
		m("Schedule", x("By Resource", "planning.slot"), x("By Role", "planning.slot"), x("By Sales Order", "planning.slot")).G(gPlanUser, gPlanAdmin),
		x("Open Shifts", "planning.slot").G(gPlanAdmin), x("My Planning", "planning.slot"),
		m("Reporting", x("Planning Analysis", "planning.analysis.report")).G(gPlanUser),
		m("Configuration", settingsMenu(), mm("Employees", "hr.employee"), x("Materials", "resource.resource"), x("Roles", "planning.role"),
			x("Shift Templates", "planning.slot.template")).G(gPlanAdmin)).G(gUser),

	app("Surveys", "☰", "#3a86ff", x("Surveys", "survey.survey"), x("Participants", "survey.user_input"),
		m("Questions & Answers", x("Questions", "survey.question"), x("Suggested Values", "survey.question.answer"), x("Detailed Answers", "survey.user_input.line"))).G(gSurveyUser),

	app("Purchase", "💳", "#8e5ea2",
		m("Orders", mf("Requests for Quotation", "purchase.order", "state=draft,sent,cancel"), mf("Purchase Orders", "purchase.order", "state=purchase"), mm("Vendors", "res.partner")),
		m("Products", mm("Products", "product.template"), mm("Product Variants", "product.template").G(gVariants)),
		m("Reporting", mf("Purchase", "purchase.order", "state=purchase").Gr("rows=date_order:month&measures=amount_untaxed&chart=bar").G(gPurchAdmin)).G(gPurchAdmin),
		m("Configuration", settingsMenu(), x("Vendor Pricelists", "product.supplierinfo"),
			m("Products", mm("Attributes", "product.attribute").G(gVariants), mm("Categories", "product.category"), mm("Units & Packagings", "uom.uom").G(gUom))).G(gPurchAdmin)).G(gPurchUser, gPurchAdmin),

	app("Inventory", "⬢", "#7b4ecb", mv("Overview", "inventory-overview"),
		m("Operations",
			m("Transfers", mf("Receipts", "stock.picking", "picking_type=incoming").G(gStockUser, gStockAdmin), mf("Deliveries", "stock.picking", "picking_type=outgoing").G(gStockUser, gStockAdmin),
				mf("Internal", "stock.picking", "picking_type=internal").G(gMultiLoc), mm("Manufacturings", "mrp.production").G(gStockUser, gStockAdmin)),
			m("Adjustments", mm("Physical Inventory", "stock.quant"), mm("Scrap", "stock.scrap")),
			m("Procurement", x("Replenishment", "stock.warehouse.orderpoint").G(gStockAdmin), x("Master Production Schedule", "mrp.production.schedule").G(gMrpAdmin),
				x("References", "stock.reference").G(gTechnical)),
			mf("Status Batch QC (PRD)", "stock.lot", "qc_state=pending,rejected"),
			x("Procurement: run scheduler", "stock.rule").G(gTechnical)),
		m("Products", mm("Products", "product.template"), mm("Product Variants", "product.template").G(gVariants),
			mm("Lots / Serial Numbers", "stock.lot").G(gLots), x("Packages", "stock.package").G(gPackages)),
		m("Reporting", mm("Stock", "stock.quant"), mm("Locations", "stock.location").G(gOwners, gMultiLoc, gTechnical), mf("Moves History", "stock.move", "state=done"),
			mm("Moves Analysis", "stock.move").P("rows=product_id&cols=state&measures=product_uom_qty").G(gTechnical), x("Performance", "stock.report").G(gTechnical), mm("Valuation", "stock.valuation.layer")).G(gStockAdmin),
		m("Configuration", settingsMenu(),
			m("Warehouse Management", mm("Warehouses", "stock.warehouse"), mm("Operations Types", "stock.picking.type"), mm("Locations", "stock.location").G(gMultiLoc),
				mm("Routes", "stock.route").G(gRoutes), x("Rules", "stock.rule").G(gRoutes), x("Storage Categories", "stock.storage.category").G(gMultiLoc),
				x("Putaway Rules", "stock.putaway.rule").G(gMultiLoc)).G(gStockAdmin),
			m("Products", mm("Categories", "product.category"), mm("Attributes", "product.attribute").G(gVariants), mm("Units & Packagings", "uom.uom").G(gUom),
				x("Barcode Nomenclatures", "barcode.nomenclature").G(gTechnical)),
			m("Delivery", x("Package Types", "stock.package.type").G(gPackages)).G(gStockAdmin)).G(gStockAdmin)).G(gStockUser, gStockAdmin),

	app("Manufacturing", "🏭", "#2fa36b", mf("Overview", "mrp.production", "state=confirmed,progress"),
		m("Operations", mm("Manufacturing Orders", "mrp.production"), mm("Work Orders", "mrp.workorder").G(gWorkorders), x("Unbuild Orders", "mrp.unbuild"), mm("Scrap", "stock.scrap")),
		m("Planning",
			m("Work Orders", mm("Planning by Production", "mrp.workorder"), mm("Planning by Workcenter", "mrp.workorder")).G(gWorkorders),
			m("MPS", x("Master Production Schedule", "mrp.production.schedule").G(gMrpAdmin)),
			x("Procurement: run scheduler", "stock.rule").G(gTechnical)),
		m("Products", mm("Products", "product.template"), mm("Product Variants", "product.template").G(gVariants), mm("Bills of Materials", "mrp.bom"),
			mm("Lots/Serial Numbers", "stock.lot").G(gLots)),
		m("Reporting", mm("Work Orders", "mrp.workorder").G(gWorkorders), x("Overall Equipment Effectiveness", "mrp.workcenter.productivity").G(gWorkorders),
			mf("Production Analysis", "mrp.production", "state=done").G(gMrpAdmin)),
		m("Configuration", settingsMenu(), mm("Work Centers", "mrp.workcenter").G(gWorkorders), mm("Operations", "mrp.routing.workcenter").G(gWorkorders)).G(gMrpAdmin)).G(gMrpUser, gMrpAdmin),

	app("Shop Floor", "▣", "#2d7dd2", mf("Shop Floor", "mrp.workorder", "state=ready,progress").G(gMrpUser)).G(gMrpUser, gMrpAdmin, gShopFloor),

	app("Quality", "🔍", "#a23bb8", mm("Overview", "quality.alert.team"),
		m("Quality Control", mf("Antrean QC Batch (PRD)", "quality.check", "quality_state=none"), x("Master Spesifikasi QC (PRD)", "x_qc_spec"),
			mm("Control Points", "quality.point").G(gQcAdmin), mm("Quality Checks", "quality.check"), mm("Quality Alerts", "quality.alert")),
		m("Products", mm("Products", "product.template"), mm("Product Variants", "product.template").G(gVariants), mm("Lots/Serial Numbers", "stock.lot").G(gLots)),
		m("Reporting", mf("Quality Check Analysis", "quality.check", "quality_state=pass,fail").Gr("rows=quality_state&measures=__count&chart=pie"), mm("Quality Alerts Analysis", "quality.alert").P("rows=team_id&cols=stage&measures=__count")).G(gQcAdmin),
		m("Configuration", mm("Quality Teams", "quality.alert.team"), x("Quality Alert Stages", "quality.alert.stage").G(gTechnical),
			x("Quality Worksheet Templates", "worksheet.template").G(gQcAdmin), x("Quality Tags", "quality.tag").G(gTechnical),
			x("Quality Spreadsheet Templates", "quality.spreadsheet.template")).G(gQcAdmin)).G(gQcUser),

	app("Maintenance", "🔧", "#3b6fb6",
		mm("Dashboard", "maintenance.team").G(gMaintenance, gUser),
		m("Maintenance", mm("Maintenance Requests", "maintenance.request"), mm("Maintenance Calendar", "maintenance.request").Cal()).G(gMaintenance, gUser),
		m("Equipment", mm("Work Centers", "mrp.workcenter").G(gWorkorders), mm("Machines & Tools", "maintenance.equipment")).G(gMaintenance, gUser),
		m("Reporting", mm("Maintenance Requests Analysis", "maintenance.request").Gr("rows=stage&measures=__count&chart=bar"), x("Overall Equipment Effectiveness (OEE)", "mrp.workcenter.productivity"),
			x("Losses Analysis", "mrp.workcenter.productivity")),
		m("Configuration", settingsMenu(), mm("Maintenance Teams", "maintenance.team"), mm("Equipment Categories", "maintenance.equipment.category"),
			x("Maintenance Stages", "maintenance.stage").G(gTechnical), mm("Activity Types", "mail.activity.type").G(gTechnical)).G(gMaintenance)),

	app("Sign", "✍", "#4a6fa5", m("Documents", x("My Documents", "sign.request"), x("All Documents", "sign.request")), x("Templates", "sign.template"),
		m("Reports", x("Green Savings", "sign.request")),
		m("Configuration", mm("Settings", "res.company").G(gSignAdmin), x("Fields", "sign.item.type").G(gTechnical), x("Tags", "sign.template.tag").G(gSignAdmin))).G(gSignUser),

	app("Employees", "👥", "#8f5fe8", mm("Employees", "hr.employee").G(gEmpOfficer), mm("Directory", "hr.employee"), mm("Departments", "hr.department").G(gEmpOfficer, gUser),
		m("Reporting", mm("Employees", "hr.employee").Gr("rows=department_id&measures=__count&chart=bar")).G(gEmpOfficer),
		m("Configuration", settingsMenu(),
			m("Employee", x("Offboarding", "mail.activity.plan").G(gEmpAdmin), x("Work Locations", "hr.work.location"), x("Working Schedules", "resource.calendar"),
				x("Departure Reasons", "hr.departure.reason"), x("Tags", "hr.employee.category").G(gTechnical)).G(gEmpOfficer),
			m("Recruitment", mm("Job Positions", "hr.job"), x("Contract Templates", "hr.version").G(gEmpAdmin)).G(gEmpOfficer),
			m("Challenges", x("Badges", "gamification.badge"), x("Challenges", "gamification.challenge").G(gEmpOfficer), x("Goals History", "gamification.goal").G(gEmpOfficer))).G(gEmpOfficer, gEmpAdmin)).G(gEmpOfficer, gEmpAdmin, gUser),

	app("Payroll", "💵", "#2a9d8f",
		x("Dashboard", "hr.payroll.dashboard").G(gPayOfficer),
		m("Employees", mm("Employees", "hr.employee").G(gPayOfficer), x("Employee Records", "hr.version").G(gTechnical), x("Salary Adjustments", "hr.salary.attachment").G(gPayOfficer)).G(gPayOfficer),
		m("Work Entries", x("Work Entries", "hr.work.entry"), mm("Time Offs", "hr.leave").G(gLeaveOfficer)).G(gEmpOfficer, gEmpAdmin),
		m("Payslips", x("Payslips", "hr.payslip").G(gPayOfficer), x("Pay Runs", "hr.payslip.run")).G(gPayOfficer, gPayAdmin),
		m("Reporting", x("Work Entries Analysis", "hr.work.entry.report"), x("Headcount", "hr.payroll.headcount"), x("Payslip Lines", "hr.payslip.line"),
			x("Payslip Work Days Lines", "hr.payslip.worked_days"), x("Payslip Other Inputs", "hr.payslip.input")).G(gPayOfficer, gPayAdmin),
		m("Configuration", settingsMenu(),
			m("Work Entries", x("Work Entry Types", "hr.work.entry.type"), x("Working Schedules", "resource.calendar")),
			m("Salary", x("Structure Types", "hr.payroll.structure.type"), x("Structures", "hr.payroll.structure"), x("Rules", "hr.salary.rule"),
				x("Salary Input Sections", "hr.salary.rule.section").G(gTechnical), x("Rule Parameters", "hr.rule.parameter"),
				x("Rule Categories", "hr.salary.rule.category").G(gTechnical), x("Salary Input Types", "hr.payslip.input.type")).G(gPayAdmin),
			m("Dashboard", x("Warnings", "hr.payroll.dashboard.warning")).G(gPayAdmin)).G(gPayAdmin)).G(gEmpAdmin, gPayOfficer, gEmpManager),

	app("Link Tracker", "🔗", "#5c7cfa", m("UTMs", mm("Campaigns", "utm.campaign"), mm("Mediums", "utm.medium"), mm("Sources", "utm.source")).G(gTechnical)).G(gTechnical),

	app("Apps", "◍", "#e63946",
		m("Apps", x("Modules", "ir.module.module"), x("Theme Store", "ir.module.module"), x("Third-Party Apps", "ir.module.module")),
		x("Update Apps List", "base.module.update").G(gTechnical), x("Apply Scheduled Upgrades", "base.module.upgrade").G(gTechnical),
		x("Import Module", "base.import.module").G(gTechnical)).G(gSettings),

	app("Settings", "⚙", "#f4a261", mm("General Settings", "res.company").G(gSettings),
		m("Users & Companies", mm("Users", "res.users"), mm("Groups", "res.groups").G(gTechnical), mm("Privileges", "res.groups.privilege").G(gTechnical),
			mm("Companies", "res.company")),
		m("Translations", mm("Languages", "res.lang"),
			m("Export", x("Import Translation", "base.language.import"), x("Export Translation", "base.language.export")),
			x("Application Terms", "ir.translation")).G(gTechnical),
		m("Gamification Tools", x("Challenges", "gamification.challenge"), x("Goals", "gamification.goal"), x("Goal Definitions", "gamification.goal.definition"),
			x("Badges", "gamification.badge"), x("Ranks", "gamification.karma.rank"), x("Karma Tracking", "gamification.karma.tracking")).G(gTechnical),
		m("Technical",
			m("Discuss", mm("Messages", "mail.message"), x("Scheduled Messages", "mail.message.schedule"), x("Subtypes", "mail.message.subtype"),
				x("Tracking Values", "mail.tracking.value"), x("Notifications", "mail.notification"), x("Followers", "mail.followers"),
				x("Email Blacklist", "mail.blacklist"), x("Ratings", "rating.rating"), x("User Settings", "res.users.settings"), x("Guests", "mail.guest"),
				x("RTC sessions", "discuss.channel.rtc.session"), x("ICE Servers", "mail.ice.server"), x("Message Reactions", "mail.message.reaction"),
				x("Link Previews", "mail.link.preview"), x("GIF favorite", "discuss.gif.favorite")),
			m("Activities", mv("Activity Overview", "activities?all=1"), mm("Activity Types", "mail.activity.type"), x("Activity Plans", "mail.activity.plan")),
			m("Email", x("Emails", "mail.mail"), x("Outgoing Mail Servers", "ir.mail_server"), x("Incoming Mail Servers", "fetchmail.server"),
				x("Email Templates", "mail.template"), x("Aliases", "mail.alias"), x("Alias Domains", "mail.alias.domain"), x("Channels", "discuss.channel"),
				x("Members", "discuss.channel.member"), x("Mail Gateway Allowed", "mail.gateway.allowed"), x("Snailmail Letters", "snailmail.letter"),
				x("Digest Emails", "digest.digest").G(gAccessRights), x("Digest Tips", "digest.tip").G(gAccessRights)),
			m("SMS", x("SMS", "sms.sms"), x("SMS Templates", "sms.template"), x("Phone Blacklist", "phone.blacklist")),
			m("Actions", x("Actions", "ir.actions.actions"), x("Reports", "ir.actions.report"), x("Window Actions", "ir.actions.act_window"),
				x("Client Actions", "ir.actions.client"), x("Server Actions", "ir.actions.server"), x("Configuration Wizards", "ir.actions.todo"),
				x("User-defined Defaults", "ir.default"), x("Embedded Actions", "ir.embedded.actions")),
			m("IAP", x("IAP Accounts", "iap.account")),
			m("Spreadsheet", x("Revisions", "spreadsheet.revision"), x("Sale Order Spreadsheets", "sale.order.spreadsheet")),
			m("User Interface", x("Menu Items", "ir.ui.menu"), x("Onboardings", "onboarding.onboarding"), x("Onboardings Steps", "onboarding.onboarding.step"),
				x("Views", "ir.ui.view"), x("Customized Views", "ir.ui.view.custom"), x("User-defined Filters", "ir.filters"), x("Tours", "web_tour.tour"),
				x("Studio Approval Rules", "studio.approval.rule").G(gSettings), x("Studio Approval Entries", "studio.approval.entry").G(gSettings)),
			m("Database Structure", x("Decimal Accuracy", "decimal.precision"), x("Assets", "ir.asset"), x("Models", "ir.model"), x("Fields", "ir.model.fields"),
				x("Fields Selection", "ir.model.fields.selection"), x("Model Constraints", "ir.model.constraint"), x("ManyToMany Relations", "ir.model.relation"),
				x("Attachments", "ir.attachment"), x("Logging", "ir.logging"), x("Profiling", "ir.profile"), x("Studio Export", "studio.export.model")),
			m("Automation", x("Automation Rules", "base.automation"), x("Scheduled Actions", "ir.cron"), x("Scheduled Actions Triggers", "ir.cron.trigger")),
			m("Knowledge", x("Templates", "knowledge.article").G(gSettings), x("Template Categories", "knowledge.article.template.category").G(gSettings),
				x("Template Stages", "knowledge.article.stage").G(gSettings)),
			m("Reporting", x("Paper Format", "report.paperformat"), x("Reports", "ir.actions.report")),
			m("Sequences & Identifiers", x("External Identifiers", "ir.model.data"), x("Sequences", "ir.sequence")),
			m("Parameters", mm("System Parameters", "ir.config_parameter")),
			m("Security", mm("Record Rules", "ir.rule"), mm("Access Rights", "ir.model.access"), x("User Devices", "res.device")),
			m("Privacy", x("Privacy Logs", "privacy.log")),
			m("Resource", x("Working Schedules", "resource.calendar"), x("Resources", "resource.resource"), x("Resource Time Off", "resource.calendar.leaves"))).G(gTechnical)).G(gAccessRights, gSettings),
}
