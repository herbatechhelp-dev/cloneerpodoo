package main

// Metadata model: the frontend renders list/form views generically from this.
// Field names, labels, pages and selection values mirror the live Odoo 19
// instance (see docs/odoo-reference.md).

type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

type Field struct {
	Name      string   `json:"name"`
	Label     string   `json:"label"`
	Type      string   `json:"type"` // char,text,bool,int,float,date,datetime,select,many2one,one2many
	Relation  string   `json:"relation,omitempty"`
	Inverse   string   `json:"inverse,omitempty"` // one2many: field on the child pointing back
	Options   []Option `json:"options,omitempty"`
	Required  bool     `json:"required,omitempty"`
	InList    bool     `json:"inList,omitempty"`
	Readonly  bool     `json:"readonly,omitempty"`
	Computed  bool     `json:"computed,omitempty"`  // not stored; filled on read
	PriceFrom string   `json:"priceFrom,omitempty"` // line product_id: product field copied into the line price
	Page      string   `json:"page,omitempty"`      // notebook tab the field lives in
	Widget    string   `json:"widget,omitempty"`    // priority, badge
	Columns   []string `json:"columns,omitempty"`   // one2many: "field" or "field:Label" columns shown in the form
	Right     bool     `json:"right,omitempty"`     // form: right-hand field group
	ListOnly  bool     `json:"listOnly,omitempty"`  // shown in list views only
	If        string   `json:"if,omitempty"`        // visible only when "field=value" / "field!=value"
	Default   string   `json:"default,omitempty"`   // initial value of new records
	Section   string   `json:"section,omitempty"`   // header above the field inside a page
}

type Button struct {
	Name    string   `json:"name"`
	Label   string   `json:"label"`
	States  []string `json:"states"` // visible when stateField is one of these
	Primary bool     `json:"primary,omitempty"`
	If      string   `json:"if,omitempty"`     // extra visibility condition "field=value"
	Groups  []int    `json:"-"`                // only users in one of these groups see/run it
	Wizard  string   `json:"wizard,omitempty"` // model whose fields are asked in a dialog before running
}

// CalSpec describes a model's calendar view (Odoo <calendar date_start date_stop all_day color>).
type CalSpec struct {
	Start    string `json:"start"`              // date or datetime field
	Stop     string `json:"stop,omitempty"`     // end field; empty = one-day / point events
	Duration string `json:"duration,omitempty"` // hours field used when there is no stop field
	AllDay   string `json:"allDay,omitempty"`   // boolean field; date fields are always all day
	Color    string `json:"color,omitempty"`    // many2one/select field that picks the colour and the legend
	Mode     string `json:"mode,omitempty"`     // default scale: month, week or day
}

type Model struct {
	Name        string   `json:"name"`
	Label       string   `json:"label"`
	NameField   string   `json:"nameField"`
	StateField  string   `json:"stateField,omitempty"`
	Steps       []string `json:"steps,omitempty"`      // states shown in the status bar
	Clickable   bool     `json:"clickable,omitempty"`  // status bar steps can be clicked
	LockStates  []string `json:"lockStates,omitempty"` // record read-only in these states
	Buttons     []Button `json:"buttons,omitempty"`
	Subtotal    []string `json:"subtotal,omitempty"`    // line model: qty field, price field
	InlineEdit  []string `json:"inlineEdit,omitempty"`  // list: fields editable in place
	Readonly    bool     `json:"readonly,omitempty"`    // generated records: no create, edit or delete from the UI
	RowButtons  []Button `json:"rowButtons,omitempty"`  // list: buttons on each row
	ListButtons []Button `json:"listButtons,omitempty"` // list: buttons acting on the whole list
	Stage       string   `json:"stage,omitempty"`       // many2one shown as a clickable status bar (crm stage_id)
	Ribbon      string   `json:"ribbon,omitempty"`      // select field shown as a ribbon when not on its first value
	StageScope  string   `json:"stageScope,omitempty"`  // stages filtered by this field of the record (task stages per project)
	Calendar    *CalSpec `json:"calendar,omitempty"`    // the model offers a calendar view
	Fields      []Field  `json:"fields"`
}

func opts(pairs ...string) []Option {
	var o []Option
	for i := 0; i+1 < len(pairs); i += 2 {
		o = append(o, Option{pairs[i], pairs[i+1]})
	}
	return o
}

func btn(name, label string, primary bool, states ...string) Button {
	return Button{Name: name, Label: label, States: states, Primary: primary}
}

// small field constructors keep the model table readable
func ch(n, l string) Field       { return Field{Name: n, Label: l, Type: "char"} }
func tx(n, l string) Field       { return Field{Name: n, Label: l, Type: "text"} }
func fl(n, l string) Field       { return Field{Name: n, Label: l, Type: "float"} }
func it(n, l string) Field       { return Field{Name: n, Label: l, Type: "int"} }
func bo(n, l string) Field       { return Field{Name: n, Label: l, Type: "bool"} }
func da(n, l string) Field       { return Field{Name: n, Label: l, Type: "date"} }
func dt(n, l string) Field       { return Field{Name: n, Label: l, Type: "datetime"} }
func m2o(n, l, rel string) Field { return Field{Name: n, Label: l, Type: "many2one", Relation: rel} }
func sel(n, l string, o ...string) Field {
	return Field{Name: n, Label: l, Type: "select", Options: opts(o...)}
}
func o2m(n, l, rel, inv string) Field {
	return Field{Name: n, Label: l, Type: "one2many", Relation: rel, Inverse: inv}
}
func (f Field) L() Field                { f.InList = true; return f }
func (f Field) R() Field                { f.Readonly = true; return f }
func (f Field) Req() Field              { f.Required = true; return f }
func (f Field) C() Field                { f.Computed = true; f.Readonly = true; return f }
func (f Field) P(page string) Field     { f.Page = page; return f }
func (f Field) W(w string) Field        { f.Widget = w; return f }
func (f Field) Price(from string) Field { f.PriceFrom = from; return f }
func (f Field) Cols(c ...string) Field  { f.Columns = c; return f }
func (f Field) Rt() Field               { f.Right = true; return f }
func (f Field) LO() Field               { f.ListOnly = true; return f }
func (f Field) When(c string) Field     { f.If = c; return f }
func (f Field) Def(v string) Field      { f.Default = v; return f }
func priority() Field {
	return sel("priority", "Priority", "0", "Normal", "1", "Urgent").W("priority").L()
}

var qcStatus = []string{"karantina", "KARANTINA (menunggu QC)", "release", "UNLOCKED (Release QC)", "reject", "REJECT TOTAL (Fail QC)"}

func checklist(n, l string) Field {
	return sel(n, l, "Sesuai", "Sesuai", "Tidak Sesuai", "Tidak Sesuai").P("Checklist Penerimaan Bahan")
}

// Configuration models (seeded from the live instance).
var configModels = []Model{
	{Name: "crm.team", Label: "Sales Teams", NameField: "name", Fields: []Field{
		ch("name", "Sales Team").Req().L(), m2o("user_id", "Team Leader", "res.users").L(), ch("alias_name", "Email Alias").Rt(),
		bo("use_leads", "Leads").Rt(), bo("use_opportunities", "Pipeline").Def("1").Rt(),
		fl("invoiced_target", "Invoicing Target").W("monetary").Rt(), it("color", "Color Index").LO(), it("sequence", "Sequence").LO(),
		bo("active", "Active").Def("1").LO(),
		o2m("member_ids", "Members", "crm.team.member", "crm_team_id").P("Members").Cols("user_id", "active")}},
	{Name: "crm.team.member", Label: "Sales Team Members", NameField: "user_id", Fields: []Field{
		m2o("crm_team_id", "Sales Team", "crm.team").Req().L(), m2o("user_id", "Salesperson", "res.users").Req().L(), bo("active", "Active").Def("1").L()}},
	{Name: "product.pricelist", Label: "Pricelists", NameField: "name", Fields: []Field{ch("name", "Pricelist Name").Req().L(), ch("currency", "Currency").L()}},
	{Name: "account.payment.term", Label: "Payment Terms", NameField: "name", Fields: []Field{ch("name", "Payment Terms").Req().L(), it("days", "Due (days)").L()}},
	{Name: "account.tax", Label: "Taxes", NameField: "name", Fields: []Field{
		ch("name", "Tax Name").Req().L(), sel("type_tax_use", "Tax Type", "sale", "Sales", "purchase", "Purchases", "none", "None").L(),
		fl("amount", "Amount").L(), bo("price_include", "Included in Price").L()}},
	{Name: "uom.uom", Label: "Units", NameField: "name", Fields: []Field{ch("name", "Unit").Req().L()}},
	{Name: "product.category", Label: "Product Categories", NameField: "name", Fields: []Field{
		ch("name", "Product Category").Req().L(),
		sel("property_cost_method", "Costing Method", "standard", "Standard Price", "fifo", "First In First Out (FIFO)", "average", "Average Cost (AVCO)").Req().L().Def("standard"),
		sel("property_valuation", "Inventory Valuation", "manual_periodic", "Manual", "real_time", "Automated").Req().L().Def("real_time"),
		m2o("property_stock_valuation_account_id", "Stock Valuation Account", "account.account").L(),
		m2o("property_account_income_categ_id", "Income Account", "account.account"),
		m2o("property_account_expense_categ_id", "Expense Account", "account.account"),
		m2o("property_stock_account_production_cost_id", "Production Account", "account.account"),
		m2o("account_stock_variation_id", "Stock Variation Account", "account.account")}},
	{Name: "stock.warehouse", Label: "Warehouses", NameField: "name", Fields: []Field{ch("name", "Warehouse").Req().L(), ch("code", "Short Name").Req().L()}},
	{Name: "stock.picking.type", Label: "Operation Types", NameField: "complete_name", Fields: []Field{
		ch("name", "Operation Type").Req().L(), ch("complete_name", "Display Name").R(),
		sel("code", "Type of Operation", "incoming", "Receipt", "outgoing", "Delivery", "internal", "Internal Transfer", "mrp_operation", "Manufacturing").Req().L(),
		m2o("warehouse_id", "Warehouse", "stock.warehouse").L(),
		m2o("default_location_src_id", "Default Source Location", "stock.location").L(),
		m2o("default_location_dest_id", "Default Destination Location", "stock.location").L(),
		ch("sequence_prefix", "Sequence Prefix")}},
	{Name: "mrp.workcenter", Label: "Work Centers", NameField: "name", Fields: []Field{ch("name", "Work Center").Req().L(), ch("code", "Code").L(), fl("time_efficiency", "Time Efficiency").L()}},
	{Name: "mrp.routing.workcenter", Label: "Operations", NameField: "name", Fields: []Field{
		m2o("bom_id", "Bill of Material", "mrp.bom"), ch("name", "Operation").Req().L(), m2o("workcenter_id", "Work Center", "mrp.workcenter").Req().L(), fl("time_cycle", "Duration (minutes)").L()}},
	{Name: "mrp.workorder", Label: "Work Orders", NameField: "name", StateField: "state",
		Buttons: []Button{btn("start", "Start", true, "ready", "progress"), btn("pause", "Pause", false, "progress"), btn("done", "Mark as Done", true, "ready", "progress")},
		Fields: []Field{
			m2o("production_id", "Manufacturing Order", "mrp.production").L(), ch("name", "Operation").L(), m2o("workcenter_id", "Work Center", "mrp.workcenter").L(),
			fl("qty_remaining", "Quantity").L(), fl("duration_expected", "Expected Duration").L(), fl("duration", "Real Duration").L(),
			m2o("employee_id", "Operator", "hr.employee").L(), dt("date_start", "Running Since").R().LO(), dt("date_finished", "Finished On").R().LO(),
			sel("state", "Status", "pending", "Waiting for another WO", "waiting", "Waiting for components", "ready", "Ready", "progress", "In Progress", "done", "Finished", "cancel", "Cancelled").L()}},
	{Name: "quality.alert.team", Label: "Quality Teams", NameField: "name", Fields: []Field{ch("name", "Team Name").Req().L()}},
	{Name: "res.company", Label: "Companies", NameField: "name", Fields: []Field{
		ch("name", "Company Name").Req().L(),
		sel("inventory_valuation", "Valuation", "periodic", "Periodic (at closing)", "real_time", "Perpetual (at invoicing)").Req().L(),
		sel("inventory_period", "Inventory Period", "manual", "Manual", "daily", "Daily", "monthly", "Monthly").Req().L().Def("manual"),
		bo("anglo_saxon_accounting", "Use Anglo-Saxon Accounting").L(),
		m2o("account_stock_journal_id", "Stock Journal", "account.journal"),
		m2o("account_stock_valuation_id", "Stock Valuation Account", "account.account")}},
}

var Models = []Model{
	{
		Name: "res.partner", Label: "Contacts", NameField: "name",
		Fields: []Field{
			sel("company_type", "Company Type", "person", "Person", "company", "Company"),
			ch("name", "Name").Req().L(),
			ch("email", "Email").L(), ch("phone", "Phone").L(),
			m2o("parent_id", "Company", "res.partner"),
			ch("street", "Street"), ch("street2", "Street2"), ch("city", "City"), ch("state_name", "State"), ch("zip", "Zip"),
			ch("country", "Country").L(),
			ch("function", "Job Position"), ch("vat", "NPWP"), ch("website", "Website"), bo("l10n_id_pkp", "Is PKP"),
			o2m("child_ids", "Contact", "res.partner", "parent_id").R().P("Contacts"),
			m2o("user_id", "Salesperson", "res.users").P("Sales & Purchase"),
			m2o("property_payment_term_id", "Payment Terms", "account.payment.term").P("Sales & Purchase"),
			m2o("property_product_pricelist", "Pricelist", "product.pricelist").P("Sales & Purchase"),
			m2o("buyer_id", "Buyer", "res.users").P("Sales & Purchase"),
			m2o("property_supplier_payment_term_id", "Vendor Payment Terms", "account.payment.term").P("Sales & Purchase"),
			ch("company_registry", "Company ID").P("Sales & Purchase"), ch("ref", "Reference").P("Sales & Purchase"),
			fl("credit_limit", "Credit Limit").P("Accounting"), ch("l10n_id_nik", "NIK").P("Accounting"),
			tx("comment", "Notes").P("Notes"),
		},
	},
	{
		Name: "product.template", Label: "Products", NameField: "name",
		Fields: []Field{
			bo("is_favorite", "Favorite").W("priority").L(),
			ch("name", "Product Name").Req().L(),
			bo("sale_ok", "Sales"), bo("purchase_ok", "Purchase"),
			ch("default_code", "Internal Reference").L().P("General Information"),
			sel("type", "Product Type", "consu", "Goods", "service", "Service", "combo", "Combo").P("General Information"),
			bo("is_storable", "Track Inventory").P("General Information"),
			sel("tracking", "Tracking", "serial", "By Unique Serial Number", "lot", "By Lots", "none", "By Quantity").P("General Information"),
			fl("list_price", "Sales Price").L().P("General Information"),
			m2o("taxes_id", "Sales Taxes", "account.tax").P("General Information"),
			fl("standard_price", "Cost").L().P("General Information"),
			m2o("supplier_taxes_id", "Purchase Taxes", "account.tax").P("General Information"),
			m2o("categ_id", "Category", "product.category").P("General Information"),
			ch("barcode", "Barcode").P("General Information"),
			bo("x_allow_negative_stock", "Allow Negative Stock").P("General Information"),
			tx("description", "Description").P("General Information"),
			fl("qty_available", "On Hand").L().C(),
			fl("virtual_available", "Forecasted").L().C(),
			m2o("uom_id", "Unit", "uom.uom").Req().L().P("General Information"),
			tx("description_sale", "Sales Description").P("Sales"),
			o2m("seller_ids", "Vendors", "product.supplierinfo", "product_tmpl_id").P("Purchase").Cols("partner_id", "product_code", "min_qty", "price", "delay"),
			tx("description_purchase", "Purchase Description").P("Purchase"),
			fl("weight", "Weight").P("Inventory"), fl("volume", "Volume").P("Inventory"),
			it("sale_delay", "Customer Lead Time").P("Inventory"),
			bo("use_expiration_date", "Expiration Date").P("Inventory"),
			it("expiration_time", "Expiration Time (days)").P("Inventory"),
			tx("description_pickingin", "Description on Receptions").P("Inventory"),
			tx("description_pickingout", "Description on Delivery Orders").P("Inventory"),
		},
	},
	{
		Name: "sale.order", Label: "Quotations", NameField: "name",
		StateField: "state", Steps: []string{"draft", "sent", "sale"}, LockStates: []string{"sale", "cancel"},
		Buttons: []Button{
			{Name: "invoice", Label: "Create Invoice", States: []string{"sale"}, Primary: true, If: "invoice_status=to invoice"},
			btn("send", "Send", true, "draft"),
			btn("confirm", "Confirm", true, "draft"),
			btn("confirm", "Confirm", false, "sent"),
			btn("send", "Send", false, "sent", "sale"),
			btn("cancel", "Cancel", false, "draft", "sent", "sale"),
			btn("draft", "Set to Quotation", false, "cancel"),
		},
		Fields: []Field{
			ch("name", "Number").L().R(),
			dt("create_date", "Creation Date").L().R().LO(),
			m2o("partner_id", "Customer", "res.partner").Req().L(),
			da("validity_date", "Expiration"),
			dt("date_order", "Order Date").Req().Rt(),
			m2o("pricelist_id", "Pricelist", "product.pricelist").Rt(),
			m2o("payment_term_id", "Payment Terms", "account.payment.term").Rt(),
			m2o("user_id", "Salesperson", "res.users").L().P("Other Info"),
			m2o("team_id", "Sales Team", "crm.team").P("Other Info"),
			ch("client_order_ref", "Customer Reference").P("Other Info"),
			m2o("warehouse_id", "Warehouse", "stock.warehouse").P("Other Info"),
			sel("picking_policy", "Shipping Policy", "direct", "As soon as possible", "one", "When all products are ready").P("Other Info"),
			dt("commitment_date", "Delivery Date").P("Other Info"),
			ch("origin", "Source Document").P("Other Info"),
			m2o("opportunity_id", "Opportunity", "crm.lead").P("Other Info"),
			fl("amount_untaxed", "Untaxed Amount").R(),
			fl("amount_tax", "Taxes").R(),
			fl("amount_total", "Total").L().R(),
			sel("state", "Status", "draft", "Quotation", "sent", "Quotation Sent", "sale", "Sales Order", "cancel", "Cancelled").L().R(),
			sel("invoice_status", "Invoice Status", "upselling", "Upselling Opportunity", "invoiced", "Fully Invoiced", "to invoice", "To Invoice", "no", "Nothing to Invoice").R().LO(),
			o2m("lines", "Order Lines", "sale.order.line", "order_id").P("Order Lines"),
			tx("note", "Terms and conditions").P("Order Lines"),
		},
	},
	{
		Name: "sale.order.line", Label: "Order Lines", NameField: "name", Subtotal: []string{"product_uom_qty", "price_unit"},
		Fields: []Field{
			m2o("order_id", "Order", "sale.order"),
			m2o("product_id", "Product", "product.template").L().Price("list_price"),
			ch("name", "Label").L(),
			fl("product_uom_qty", "Quantity").L(),
			fl("qty_delivered", "Delivered").L().R(),
			fl("qty_invoiced", "Invoiced").L().R(),
			m2o("product_uom_id", "Unit", "uom.uom").L(),
			fl("price_unit", "Unit Price").L(),
			m2o("tax_id", "Taxes", "account.tax").L(),
			fl("price_subtotal", "Amount").L().R(),
			fl("price_tax", "Tax").R(),
		},
	},
	{
		Name: "purchase.order", Label: "Requests for Quotation", NameField: "name",
		StateField: "state", Steps: []string{"draft", "sent", "purchase"}, LockStates: []string{"purchase", "cancel"},
		Buttons: []Button{
			{Name: "bill", Label: "Create Bill", States: []string{"purchase"}, Primary: true, If: "invoice_status=to invoice"},
			btn("send", "Send RFQ", true, "draft"),
			btn("send", "Re-Send RFQ", false, "sent"),
			btn("confirm", "Confirm Order", true, "sent"),
			btn("confirm", "Confirm Order", false, "draft"),
			btn("draft", "Set to Draft", false, "cancel"),
			btn("cancel", "Cancel", false, "draft", "sent", "purchase"),
		},
		Fields: []Field{
			priority(),
			ch("name", "Reference").L().R(),
			m2o("partner_id", "Vendor", "res.partner").Req().L(),
			ch("partner_ref", "Vendor Reference"),
			dt("date_order", "Order Deadline").Req().L().Rt(),
			dt("date_approve", "Confirmation Date").R().L().Rt(),
			dt("date_planned", "Expected Arrival").L().Rt(),
			m2o("picking_type_id", "Deliver To", "stock.picking.type").Req().Rt(),
			m2o("user_id", "Buyer", "res.users").L().P("Other Information"),
			ch("origin", "Source").P("Other Information"),
			m2o("payment_term_id", "Payment Terms", "account.payment.term").P("Other Information"),
			sel("receipt_status", "Receipt Status", "pending", "Not Received", "partial", "Partially Received", "full", "Fully Received").R().P("Other Information"),
			sel("invoice_status", "Billing Status", "no", "Nothing to Bill", "to invoice", "Waiting Bills", "invoiced", "Fully Billed").R().P("Other Information"),
			fl("amount_untaxed", "Untaxed Amount").R(),
			fl("amount_tax", "Taxes").R(),
			fl("amount_total", "Total").L().R(),
			sel("state", "Status", "draft", "RFQ", "sent", "RFQ Sent", "to approve", "To Approve", "purchase", "Purchase Order", "cancel", "Cancelled").L().R(),
			o2m("lines", "Products", "purchase.order.line", "order_id").P("Products"),
			tx("notes", "Terms and Conditions").P("Products"),
		},
	},
	{
		Name: "purchase.order.line", Label: "Purchase Lines", NameField: "name", Subtotal: []string{"product_qty", "price_unit"},
		Fields: []Field{
			m2o("order_id", "Order", "purchase.order"),
			m2o("product_id", "Product", "product.template").L().Price("standard_price"),
			ch("name", "Description").L(),
			fl("product_qty", "Quantity").L(),
			fl("qty_received", "Received").L().R(),
			fl("qty_invoiced", "Billed").L().R(),
			m2o("product_uom_id", "Unit", "uom.uom").L(),
			fl("price_unit", "Unit Price").L(),
			m2o("tax_id", "Taxes", "account.tax").L(),
			fl("price_subtotal", "Amount").L().R(),
			fl("price_tax", "Tax").R(),
		},
	},
	{
		Name: "stock.location", Label: "Locations", NameField: "name",
		Fields: []Field{
			ch("name", "Location").Req().L(),
			sel("usage", "Location Type", "internal", "Internal Location", "supplier", "Vendor Location", "customer", "Customer Location", "inventory", "Inventory Loss", "production", "Production", "view", "View", "transit", "Transit Location").L(),
			m2o("warehouse_id", "Warehouse", "stock.warehouse").L(),
			bo("scrap_location", "Is a Scrap Location?").L(),
			m2o("valuation_account_id", "Stock Valuation Account", "account.account").L(),
		},
	},
	{
		Name: "stock.picking", Label: "Transfers", NameField: "name",
		StateField: "state", Steps: []string{"draft", "assigned", "done"}, LockStates: []string{"done", "cancel"},
		Buttons: []Button{
			btn("confirm", "Mark as Todo", true, "draft"),
			btn("validate", "Validate", true, "assigned"),
			btn("cancel", "Cancel", false, "draft", "assigned"),
		},
		Fields: []Field{
			priority(),
			ch("name", "Reference").L().R(),
			ch("x_no_do", "No. DO").L().Rt(),
			m2o("location_id", "From", "stock.location").Req().L(),
			m2o("location_dest_id", "To", "stock.location").Req().L(),
			m2o("partner_id", "Contact", "res.partner").L(),
			m2o("picking_type_id", "Operation Type", "stock.picking.type").Req(),
			sel("picking_type_code", "Type of Operation", "incoming", "Receipt", "outgoing", "Delivery", "internal", "Internal Transfer", "mrp_operation", "Manufacturing").R(),
			dt("scheduled_date", "Scheduled Date").L().Rt(),
			dt("date_deadline", "Deadline").Rt(),
			dt("date_done", "Effective Date").R().Rt(),
			ch("origin", "Source Document").L().Rt(),
			ch("x_no_memo", "No. Memo").Rt(), ch("x_no_bstb", "No. BSTB").Rt(),
			sel("x_shift", "Shift", "1", "1", "2", "2", "3", "3").Rt(),
			sel("state", "Status", "draft", "Draft", "waiting", "Waiting", "assigned", "Ready", "done", "Done", "cancel", "Cancelled").L().R(),
			o2m("moves", "Operations", "stock.move", "picking_id").P("Operations").Cols("product_id", "name", "lot_name", "product_uom_qty", "quantity", "product_uom"),
			sel("move_type", "Shipping Policy", "direct", "As soon as possible", "one", "When all products are ready").P("Additional Info"),
			m2o("user_id", "Responsible", "res.users").P("Additional Info"),
			ch("x_studio_shipping_information", "Shipping Information").P("Additional Info"),
			sel("x_studio_carrier", "Carrier", "Free delivery charges", "Free delivery charges", "PT Lintas Juara Transindo", "PT Lintas Juara Transindo").P("Additional Info"),
			ch("x_studio_police_no", "Police No.").P("Additional Info"),
			ch("x_studio_driver", "Driver").P("Additional Info"),
			ch("x_studio_other_information", "Other Information").P("Additional Info"),
			tx("note", "Note").P("Note"),
			ch("x_studio_parameter_pengecekan", "Parameter Pengecekan").P("Checklist Penerimaan Bahan"),
			checklist("x_studio_1_no_po_dan_surat_jalan_1", "1. No PO dan Surat Jalan"),
			checklist("x_studio_2_nomor_batch_lots_dan_ed", "2. Nomor Batch / Lots dan ED"),
			checklist("x_studio_3_jumlah_barang", "3. Jumlah Barang"),
			checklist("x_studio_4_nama_produsen", "4. Nama Produsen"),
			checklist("x_studio_5_nama_supplier", "5. Nama Supplier"),
			checklist("x_studio_6_coa_dan_sertifikat_halal", "6. CoA dan Sertifikat Halal"),
			checklist("x_studio_7_kebenaran_dan_kejelasan_label_pada_barang", "7. Kebenaran dan kejelasan label pada barang"),
			checklist("x_studio_8_keutuhan_wadah_penutup_dan_segel", "8. Keutuhan wadah, penutup, dan segel"),
			checklist("x_studio_9_adanya_hama_kotor_pencemaran_pada_wadah", "9. Adanya hama/ kotor/ pencemaran pada wadah"),
			checklist("x_studio_10_adanya_kerusakan_penyok_bocor_sobek", "10. Adanya kerusakan (penyok/ bocor/ sobek)"),
			checklist("x_studio_11_kesesuaian_dengan_daftar_vendor_yang_disetujui", "11. Kesesuaian dengan daftar vendor yang disetujui"),
			tx("x_studio_12_catatan_lainnya_1", "12. Catatan Lainnya").P("Checklist Penerimaan Bahan"),
			checklist("x_studio_kesimpulan", "Kesimpulan"),
			ch("x_studio_keterangan", "Keterangan").P("Checklist Penerimaan Bahan"),
		},
	},
	{
		Name: "stock.move", Label: "Moves History", NameField: "name",
		Fields: []Field{
			m2o("picking_id", "Reference", "stock.picking"),
			m2o("raw_production_id", "Manufacturing Order", "mrp.production"),
			m2o("unbuild_id", "Unbuild Order", "mrp.unbuild"),
			m2o("product_id", "Product", "product.template").Req().L(),
			ch("name", "Description").L(),
			ch("lot_name", "Lot/Serial Number").L(),
			fl("x_studio_beginning", "Beginning"), fl("x_studio_usage", "Usage"), fl("x_studio_loss", "Loss"),
			fl("x_studio_reject_ga", "Reject GA"), fl("x_studio_reject_sup", "Reject Sup."), fl("x_studio_ending", "Ending"),
			fl("product_uom_qty", "Demand").L(),
			fl("quantity", "Quantity").L(),
			m2o("product_uom", "Unit", "uom.uom").L().R(),
			fl("price_unit", "Unit Value").R(),
			m2o("account_move_id", "Journal Entry", "account.move").R(),
			m2o("location_id", "From", "stock.location").R(),
			m2o("location_dest_id", "To", "stock.location").R(),
			sel("state", "Status", "draft", "New", "assigned", "Available", "done", "Done", "cancel", "Cancelled").R(),
		},
	},
	{
		Name: "stock.quant", Label: "Stock", NameField: "lot_name",
		InlineEdit: []string{"inventory_quantity"},
		RowButtons: []Button{
			{Name: "apply", Label: "Apply", States: []string{""}, Primary: true, If: "inventory_quantity_set=1"},
			{Name: "clear", Label: "Clear", States: []string{""}, If: "inventory_quantity_set=1"},
		},
		ListButtons: []Button{{Name: "apply_all", Label: "Apply All", Primary: true}},
		Buttons: []Button{
			{Name: "apply", Label: "Apply", States: []string{""}, Primary: true, If: "inventory_quantity_set=1"},
			{Name: "clear", Label: "Clear", States: []string{""}, If: "inventory_quantity_set=1"},
		},
		Fields: []Field{
			m2o("location_id", "Location", "stock.location").Req().L(),
			m2o("product_id", "Product", "product.template").Req().L(),
			ch("lot_name", "Lot/Serial Number").L(),
			sel("x_status_qc", "Status QC", qcStatus...).L().C().W("badge"),
			da("expiration_date", "Expiration Date").L().C(),
			fl("quantity", "On Hand Quantity").L().R(),
			fl("inventory_quantity", "Counted Quantity").L(),
			fl("inventory_diff_quantity", "Difference").L().C(),
			bo("inventory_quantity_set", "Counted").C().LO(),
			da("inventory_date", "Scheduled Date").L(),
			m2o("user_id", "User", "res.users"),
			fl("reserved_quantity", "Reserved Quantity").C(),
			ch("uom_name", "Unit").L().C(),
			fl("value", "Value").L().C(),
		},
	},
	{
		Name: "stock.lot", Label: "Lots/Serial Numbers", NameField: "name",
		Fields: []Field{
			ch("name", "Lot/Serial Number").Req().L(),
			m2o("product_id", "Product", "product.template").Req().L(),
			sel("x_status_qc", "Status QC", qcStatus...).L().W("badge"),
			ch("ref", "Reference"),
			da("expiration_date", "Expiration Date").L(),
			fl("product_qty", "On Hand Quantity").C(),
			dt("create_date", "Created on").L().R().LO(),
			tx("note", "Description").P("Description"),
		},
	},
	{
		Name: "mrp.bom", Label: "Bills of Materials", NameField: "code",
		Fields: []Field{
			m2o("product_tmpl_id", "Product", "product.template").Req().L(),
			fl("product_qty", "Quantity").Req(),
			m2o("product_uom_id", "Unit", "uom.uom"),
			ch("code", "Reference").L(),
			sel("type", "BoM Type", "normal", "Manufacture this product", "phantom", "Kit", "subcontract", "Subcontracting").Req().L(),
			o2m("lines", "Components", "mrp.bom.line", "bom_id").P("Components"),
			o2m("operation_ids", "Operations", "mrp.routing.workcenter", "bom_id").P("Operations"),
			m2o("picking_type_id", "Operation Type", "stock.picking.type").P("Miscellaneous"),
			sel("consumption", "Flexible Consumption", "flexible", "Allowed", "warning", "Allowed with warning", "strict", "Blocked").P("Miscellaneous"),
			it("produce_delay", "Manufacturing Lead Time").P("Miscellaneous"),
		},
	},
	{
		Name: "mrp.bom.line", Label: "BoM Lines", NameField: "product_id",
		Fields: []Field{
			m2o("bom_id", "BoM", "mrp.bom"),
			m2o("product_id", "Component", "product.template").L(),
			fl("product_qty", "Quantity").L(),
			m2o("product_uom_id", "Unit", "uom.uom").L(),
		},
	},
	{
		Name: "mrp.production", Label: "Manufacturing Orders", NameField: "name",
		StateField: "state", Steps: []string{"draft", "confirmed", "done"}, LockStates: []string{"done", "cancel"},
		Buttons: []Button{
			btn("confirm", "Confirm", true, "draft"),
			btn("start", "Start", false, "confirmed"),
			btn("produce", "Produce All", true, "confirmed", "progress", "to_close"),
			btn("scrap", "Scrap", false, "confirmed", "progress", "done"),
			btn("cancel", "Cancel", false, "draft", "confirmed", "progress"),
			btn("unbuild", "Unbuild", false, "done"),
		},
		Fields: []Field{
			priority(),
			ch("name", "Reference").L().R(),
			dt("date_start", "Start").Req().L().Rt(),
			m2o("product_id", "Product", "product.template").Req().L(),
			ch("origin", "Source").L().LO(),
			ch("components_availability", "Component Status").L().C().Rt(),
			fl("product_qty", "Quantity To Produce").Req().L(),
			m2o("product_uom_id", "Unit", "uom.uom").L(),
			m2o("bom_id", "Bill of Material", "mrp.bom"),
			ch("lot_producing", "Lot/Serial Number"),
			fl("x_studio_transfered", "Transfered"), fl("x_studio_retained", "Retained"), fl("x_studio_sample", "Sample"),
			fl("x_studio_reject", "Reject"), fl("x_studio_previous", "Previous"),
			m2o("user_id", "Responsible", "res.users").Rt(),
			sel("state", "State", "draft", "Draft", "confirmed", "Confirmed", "progress", "In Progress", "to_close", "To Close", "done", "Done", "cancel", "Cancelled").L().R(),
			o2m("move_raw", "Components", "stock.move", "raw_production_id").P("Components").Cols("product_id", "lot_name", "x_studio_beginning", "x_studio_usage", "x_studio_loss", "x_studio_reject_ga", "x_studio_reject_sup", "x_studio_ending", "product_uom_qty:To Consume", "quantity:Consumed", "product_uom"),
			o2m("workorder_ids", "Work Orders", "mrp.workorder", "production_id").R().P("Work Orders"),
			m2o("picking_type_id", "Operation Type", "stock.picking.type").Req().P("Miscellaneous"),
			m2o("location_src_id", "Components Location", "stock.location").P("Miscellaneous"),
			m2o("location_dest_id", "Finished Products Location", "stock.location").P("Miscellaneous"),
			dt("date_deadline", "Deadline").P("Miscellaneous"),
			tx("log_note", "Notes").P("Miscellaneous"),
		},
	},
	{
		Name: "quality.point", Label: "Control Points", NameField: "name",
		Fields: []Field{
			ch("name", "Reference").L().R(),
			ch("title", "Title").L(),
			m2o("product_id", "Products", "product.template"),
			m2o("product_category_id", "Product Categories", "product.category"),
			m2o("picking_type_id", "Operations", "stock.picking.type").Req().L(),
			m2o("user_id", "Responsible", "res.users"),
			sel("measure_on", "Control per", "operation", "Operation", "product", "Product", "move_line", "Quantity").Req(),
			sel("test_type", "Type", "instructions", "Instructions", "picture", "Take a Picture", "passfail", "Pass - Fail", "measure", "Measure", "worksheet", "Worksheet").Req().L(),
			fl("norm", "Norm"), ch("norm_unit", "Unit of Measure"),
			fl("tolerance_min", "Min Tolerance"), fl("tolerance_max", "Max Tolerance"),
			m2o("team_id", "Team", "quality.alert.team").Req(),
			tx("note", "Note").P("Instructions"),
			tx("failure_message", "Failure Message").P("Message If Failure"),
			tx("reason", "Note").P("Notes"),
		},
	},
	{
		Name: "quality.check", Label: "Quality Checks", NameField: "name",
		StateField: "quality_state", LockStates: []string{"pass", "fail"},
		Buttons: []Button{
			{Name: "pass", Label: "Pass", States: []string{"none"}, Primary: true, If: "test_type=passfail"},
			{Name: "fail", Label: "Fail", States: []string{"none"}, If: "test_type=passfail"},
			{Name: "measure", Label: "Measure", States: []string{"none"}, Primary: true, If: "test_type=measure"},
			{Name: "pass", Label: "Validate", States: []string{"none"}, Primary: true, If: "test_type=instructions"},
		},
		Fields: []Field{
			ch("name", "Reference").L().R(),
			ch("title", "Title").L().R(),
			sel("measure_on", "Control per", "operation", "Operation", "product", "Product", "move_line", "Quantity").R(),
			m2o("product_id", "Product", "product.template").L().R(),
			ch("lot_name", "Lot/Serial Number Name").L().R(),
			fl("measure", "Measure"),
			m2o("picking_id", "Picking", "stock.picking").R(),
			m2o("production_id", "Production Order", "mrp.production").R(),
			m2o("point_id", "Control Point", "quality.point").R(),
			sel("test_type", "Type", "instructions", "Instructions", "picture", "Take a Picture", "passfail", "Pass - Fail", "measure", "Measure", "worksheet", "Worksheet").R(),
			m2o("team_id", "Team", "quality.alert.team").R(),
			m2o("partner_id", "Partner", "res.partner").R(),
			dt("control_date", "Checked Date").L().R(),
			m2o("user_id", "Checked By", "res.users").L().R(),
			sel("quality_state", "Status", "none", "To do", "pass", "Passed", "fail", "Failed").L().R().W("badge"),
			tx("note", "Instructions").R().P("Notes"),
			tx("additional_note", "Notes").P("Notes"),
		},
	},
	{
		Name: "quality.alert", Label: "Quality Alerts", NameField: "name",
		StateField: "stage", Steps: []string{"new", "confirmed", "proposed", "solved"}, Clickable: true,
		Fields: []Field{
			ch("name", "Name").L().R(),
			ch("title", "Title").Req(),
			m2o("product_tmpl_id", "Product", "product.template").L(),
			ch("lot_name", "Lot"),
			m2o("workcenter_id", "Work Center", "mrp.workcenter").L(),
			m2o("picking_id", "Picking", "stock.picking"),
			m2o("team_id", "Team", "quality.alert.team").Req().L(),
			m2o("user_id", "Responsible", "res.users").L(),
			m2o("check_id", "Check", "quality.check").L().R(),
			ch("reason", "Root Cause"),
			sel("priority", "Priority", "0", "Normal", "1", "Low", "2", "High", "3", "Very High").W("priority"),
			dt("date_assign", "Date Assigned").L().P("Miscellaneous"),
			sel("stage", "Stage", "new", "New", "confirmed", "Confirmed", "proposed", "Action Proposed", "solved", "Solved").R(),
			tx("description", "Description").P("Description"),
			tx("action_corrective", "Corrective Action").P("Corrective Actions"),
			tx("action_preventive", "Preventive Action").P("Preventive Actions"),
			m2o("partner_id", "Vendor", "res.partner").P("Miscellaneous"),
			dt("date_close", "Date Closed").R().P("Miscellaneous"),
		},
	},
}

func init() { Models = append(append(Models, configModels...), securityModels()...) }

func findModel(name string) *Model {
	for i := range Models {
		if Models[i].Name == name {
			return &Models[i]
		}
	}
	return nil
}

func findField(md *Model, name string) *Field {
	for i := range md.Fields {
		if md.Fields[i].Name == name {
			return &md.Fields[i]
		}
	}
	return nil
}

// stored reports whether a field is a real column.
func (f Field) stored() bool { return f.Type != "one2many" && !f.Computed }
