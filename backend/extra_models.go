package main

// Smaller models behind the remaining Odoo menus (contacts configuration, HR, time off,
// maintenance, project/to-do, calendar, knowledge, UTM, technical settings).
// Field names follow Odoo 19; seed data is Odoo's standard data, nothing from the live instance.

import (
	"database/sql"
	"errors"
)

var extraModels = []Model{
	{Name: "res.partner.category", Label: "Contact Tags", NameField: "name", Fields: []Field{ch("name", "Tag Name").Req().L(), it("color", "Color").L(), bo("active", "Active").Def("1")}},
	{Name: "res.partner.industry", Label: "Industries", NameField: "name", Fields: []Field{ch("name", "Name").Req().L(), ch("full_name", "Full Name").L(), bo("active", "Active").Def("1")}},
	{Name: "res.currency", Label: "Currencies", NameField: "name", Fields: []Field{
		ch("name", "Currency").Req().L(), ch("full_name", "Name").L(), ch("symbol", "Symbol").L(),
		sel("position", "Symbol Position", "after", "After Amount", "before", "Before Amount").Def("before"),
		fl("rate", "Current Rate").L(), fl("rounding", "Rounding Factor"), bo("active", "Active").L().Def("1")}},
	{Name: "res.country", Label: "Countries", NameField: "name", Fields: []Field{
		ch("name", "Country Name").Req().L(), ch("code", "Country Code").L(), it("phone_code", "Country Calling Code").L(), m2o("currency_id", "Currency", "res.currency").L()}},
	{Name: "res.country.state", Label: "Fed. States", NameField: "name", Fields: []Field{
		ch("name", "State Name").Req().L(), ch("code", "State Code").L(), m2o("country_id", "Country", "res.country").Req().L()}},
	{Name: "res.country.group", Label: "Country Group", NameField: "name", Fields: []Field{ch("name", "Name").Req().L(), tx("country_codes", "Countries (codes)").L()}},
	{Name: "res.bank", Label: "Banks", NameField: "name", Fields: []Field{
		ch("name", "Name").Req().L(), ch("bic", "Bank Identifier Code").L(), ch("phone", "Phone"), ch("email", "Email"), m2o("country_id", "Country", "res.country").L()}},
	{Name: "res.partner.bank", Label: "Bank Accounts", NameField: "acc_number", Fields: []Field{
		ch("acc_number", "Account Number").Req().L(), m2o("partner_id", "Account Holder", "res.partner").Req().L(), m2o("bank_id", "Bank", "res.bank").L(),
		ch("acc_holder_name", "Account Holder Name"), bo("allow_out_payment", "Send Money").L()}},
	{Name: "res.lang", Label: "Languages", NameField: "name", Fields: []Field{
		ch("name", "Name").Req().L(), ch("code", "Locale Code").L(), ch("iso_code", "ISO code").L(), ch("date_format", "Date Format"),
		sel("direction", "Direction", "ltr", "Left-to-Right", "rtl", "Right-to-Left").Def("ltr"), bo("active", "Active").L()}},
	{Name: "account.fiscal.position", Label: "Fiscal Positions", NameField: "name", Fields: []Field{
		ch("name", "Fiscal Position").Req().L(), bo("auto_apply", "Detect Automatically").L(), m2o("country_id", "Country", "res.country").L(), tx("note", "Legal Notes")}},
	{Name: "account.incoterms", Label: "Incoterms", NameField: "code", Fields: []Field{ch("code", "Code").Req().L(), ch("name", "Name").Req().L(), bo("active", "Active").Def("1")}},
	{Name: "product.tag", Label: "Product Tags", NameField: "name", Fields: []Field{ch("name", "Tag Name").Req().L(), it("sequence", "Sequence")}},
	{Name: "crm.tag", Label: "Tags", NameField: "name", Fields: []Field{ch("name", "Tag Name").Req().L(), it("color", "Color").L()}},
	{Name: "product.attribute", Label: "Attributes", NameField: "name", Fields: []Field{
		ch("name", "Attribute").Req().L(),
		sel("display_type", "Display Type", "radio", "Radio", "pills", "Pills", "select", "Select", "color", "Color", "multi", "Multi-checkbox").L().Def("radio"),
		sel("create_variant", "Variant Creation", "always", "Instantly", "dynamic", "Dynamically", "no_variant", "Never").L().Def("always"),
		tx("value_names", "Values")}},
	{Name: "mail.activity.type", Label: "Activity Types", NameField: "name", Fields: []Field{
		ch("name", "Name").Req().L(),
		sel("category", "Action", "default", "None", "upload_file", "Upload Document", "phonecall", "Phonecall", "meeting", "Meeting").L().Def("default"),
		ch("res_model", "Model").L(), it("delay_count", "Schedule").L(),
		sel("delay_unit", "Delay units", "days", "days", "weeks", "weeks", "months", "months").L().Def("days"),
		ch("summary", "Default Summary"), ch("icon", "Icon"), it("sequence", "Sequence"), bo("active", "Active").Def("1")}},
	{Name: "stock.route", Label: "Routes", NameField: "name", Fields: []Field{
		ch("name", "Route").Req().L(), it("sequence", "Sequence"), bo("product_selectable", "Products").L(), bo("warehouse_selectable", "Warehouses").L(),
		m2o("warehouse_id", "Warehouse", "stock.warehouse").L(), bo("active", "Active").Def("1")}},

	// Calendar / Project / To-do / Knowledge
	{Name: "calendar.event", Label: "Meetings", NameField: "name", Calendar: &CalSpec{Start: "start", Stop: "stop", AllDay: "allday", Color: "user_id", Mode: "week"}, Fields: []Field{
		ch("name", "Meeting Subject").Req().L(), dt("start", "Start").Req().L(), dt("stop", "Stop").L(), bo("allday", "All Day"),
		sel("show_as", "Show as", "busy", "Busy", "free", "Available").Def("busy").Rt(), sel("privacy", "Privacy", "public", "Public", "private", "Private", "confidential", "Only internal users").Def("public").Rt(),
		ch("categ_names", "Tags").W("tags").Rt(),
		m2o("user_id", "Organizer", "res.users").L(), m2o("partner_id", "Attendee", "res.partner").L(), ch("location", "Location").L(),
		ch("videocall_location", "Meeting URL"), tx("description", "Description").P("Meeting Details")}},
	{Name: "project.project", Label: "Projects", NameField: "name", Fields: []Field{
		bo("is_favorite", "Favorite").LO(), ch("name", "Name").Req().L(), m2o("partner_id", "Customer", "res.partner").L(),
		m2o("user_id", "Project Manager", "res.users").L().Rt(), ch("tag_names", "Tags").W("tags").Rt(),
		da("date_start", "Start Date").L(), da("date", "Expiration Date").L(), ch("label_tasks", "Name of the Tasks").Def("Tasks").Rt(),
		sel("last_update_status", "Status", "to_define", "Set Status", "on_track", "On Track", "at_risk", "At Risk", "off_track", "Off Track", "on_hold", "On Hold", "done", "Done").Def("to_define").L(),
		sel("privacy_visibility", "Visibility", "followers", "Invited internal users", "employees", "All internal users", "portal", "Invited portal users and all internal users").Def("portal").P("Settings"),
		it("color", "Color Index").LO(), it("sequence", "Sequence").LO(), bo("active", "Active").Def("1").LO(),
		ch("task_count", "Tasks").C().L(), ch("open_task_count", "Open Tasks").C().LO(),
		tx("description", "Description").P("Description"), o2m("task_ids", "Tasks", "project.task", "project_id").P("Tasks").Cols("name", "user_id", "stage_id", "date_deadline", "state")}},
	{Name: "project.task.type", Label: "Task Stages", NameField: "name", Fields: []Field{
		ch("name", "Name").Req().L(), it("sequence", "Sequence").L(), m2o("project_id", "Project", "project.project").L(), bo("fold", "Folded in Kanban").L(),
		tx("description", "Description")}},
	{Name: "project.task", Label: "Tasks", NameField: "name", StateField: "state", Stage: "stage_id", StageScope: "project_id",
		Calendar: &CalSpec{Start: "date_deadline", Color: "project_id", Mode: "month"},
		Steps:    []string{"01_in_progress", "02_changes_requested", "03_approved", "1_done", "1_canceled"},
		Fields: []Field{
			priority(), ch("name", "Title").Req().L(), m2o("project_id", "Project", "project.project").L(), m2o("user_id", "Assignees", "res.users").L(),
			m2o("partner_id", "Customer", "res.partner"), da("date_deadline", "Deadline").L().Rt(), ch("tag_names", "Tags").W("tags").Rt(),
			fl("allocated_hours", "Allocated Time").Rt(),
			sel("state", "State", "01_in_progress", "In Progress", "02_changes_requested", "Changes Requested", "03_approved", "Approved", "1_done", "Done", "1_canceled", "Cancelled").L().Rt(),
			m2o("stage_id", "Stage", "project.task.type").L().LO(),
			sel("personal_stage", "Personal Stage", "inbox", "Inbox", "today", "Today", "week", "This Week", "month", "This Month", "later", "Later", "done", "Done", "cancel", "Cancelled").Def("inbox").LO(),
			m2o("parent_id", "Parent Task", "project.task").P("Extra Info"), it("color", "Color Index").LO(), it("sequence", "Sequence").LO(), bo("active", "Active").Def("1").LO(),
			dt("date_last_stage_update", "Last Stage Update").R().P("Extra Info"), dt("date_end", "Ending Date").R().P("Extra Info"),
			// nearest activity, mirrored from mail.activity
			m2o("activity_type_id", "Next Activity", "mail.activity.type").R().LO(), ch("activity_summary", "Next Activity Summary").R().LO(),
			da("activity_date_deadline", "Next Activity Deadline").R().LO(), ch("activity_state", "Activity State").C().LO(),
			tx("description", "Description").P("Description")}},
	{Name: "knowledge.article", Label: "Articles", NameField: "name", Fields: []Field{
		ch("icon", "Emoji").Def("📄"), ch("name", "Title").Req().L(), m2o("parent_id", "Parent Article", "knowledge.article").L(),
		sel("internal_permission", "Internal Permission", "write", "Can edit", "read", "Can read", "none", "No access").L().Def("write"),
		bo("is_article_item", "Is Item"), bo("active", "Active").Def("1"), tx("body", "Body").P("Content")}},

	// HR / Time Off
	{Name: "hr.department", Label: "Departments", NameField: "name", Fields: []Field{
		ch("name", "Department Name").Req().L(), m2o("parent_id", "Parent Department", "hr.department").L(), m2o("manager_id", "Manager", "hr.employee").L(),
		it("color", "Color Index").LO(), bo("active", "Active").Def("1"),
		it("total_employee", "Employees").C().L(), it("absence_of_today", "Absent Today").C().LO(), it("leave_to_approve_count", "Time Off Requests").C().LO()}},
	{Name: "hr.job", Label: "Job Positions", NameField: "name", Fields: []Field{
		ch("name", "Job Position").Req().L(), m2o("department_id", "Department", "hr.department").L(), it("no_of_recruitment", "Target").L(), tx("description", "Job Description").P("Job Summary")}},
	{Name: "hr.employee", Label: "Employees", NameField: "name", Fields: []Field{
		ch("name", "Employee's Name").Req().L(), ch("job_title", "Job Title").L(), ch("category_names", "Tags").W("tags").Rt(),
		ch("work_email", "Work Email").L(), ch("work_phone", "Work Phone").L(), ch("mobile_phone", "Work Mobile"),
		m2o("department_id", "Department", "hr.department").L().Rt(), m2o("job_id", "Job Position", "hr.job").Rt(), m2o("parent_id", "Manager", "hr.employee").L().Rt(),
		m2o("coach_id", "Coach", "hr.employee").Rt(), ch("work_location_name", "Work Location").Rt(),
		sel("presence_state", "Presence", "present", "Present", "absent", "Absent", "undetermined", "Undetermined").C().LO(), ch("leave_type_today", "Time Off Today").C().LO(),
		it("child_count", "Direct Reports").C().LO(), it("color", "Color Index").LO(),
		m2o("user_id", "Related User", "res.users").P("Settings"), sel("employee_type", "Employee Type", "employee", "Employee", "worker", "Worker", "student", "Student", "trainee", "Trainee", "contractor", "Contractor", "freelance", "Freelancer").P("Settings").Def("employee"),
		ch("barcode", "Badge ID").P("Settings"), ch("pin", "PIN Code").P("Settings"),
		ch("private_street", "Private Address").P("Private Information"), ch("private_email", "Private Email").P("Private Information"),
		da("birthday", "Date of Birth").P("Private Information"), ch("identification_id", "Identification No").P("Private Information"),
		sel("marital", "Marital Status", "single", "Single", "married", "Married", "cohabitant", "Legal Cohabitant", "widower", "Widower", "divorced", "Divorced").P("Private Information").Def("single"),
		bo("active", "Active").Def("1")}},
	{Name: "hr.leave.type", Label: "Time Off Types", NameField: "name", Fields: []Field{
		ch("name", "Time Off Type").Req().L(),
		sel("requires_allocation", "Requires allocation", "yes", "Yes", "no", "No Limit").L().Def("yes"),
		sel("leave_validation_type", "Approval", "no_validation", "No Validation", "hr", "By Time Off Officer", "manager", "By Employee's Approver", "both", "By Employee's Approver and Time Off Officer").L().Def("hr"),
		sel("request_unit", "Take Time Off in", "day", "Day", "half_day", "Half Day", "hour", "Hours").L().Def("day"),
		bo("unpaid", "Is Unpaid"), it("color", "Color"), bo("active", "Active").Def("1")}},
	{Name: "hr.leave", Label: "Time Off", NameField: "name", StateField: "state", Calendar: &CalSpec{Start: "request_date_from", Stop: "request_date_to", Color: "holiday_status_id", Mode: "month"},
		Steps:      []string{"confirm", "validate"},
		LockStates: []string{"validate", "refuse", "cancel"},
		Buttons: []Button{
			{Name: "approve", Label: "Approve", States: []string{"confirm"}, Primary: true, Groups: []int{gLeaveOfficer}},
			{Name: "refuse", Label: "Refuse", States: []string{"confirm", "validate"}, Groups: []int{gLeaveOfficer}},
			{Name: "reset", Label: "Reset to To Approve", States: []string{"refuse", "cancel"}},
		},
		Fields: []Field{
			m2o("employee_id", "Employee", "hr.employee").Req().L(), m2o("holiday_status_id", "Time Off Type", "hr.leave.type").Req().L(),
			da("request_date_from", "From").Req().L(), da("request_date_to", "To").Req().L(), fl("number_of_days", "Duration (days)").L().R(),
			ch("name", "Description").L(),
			sel("state", "Status", "confirm", "To Approve", "refuse", "Refused", "validate1", "Second Approval", "validate", "Approved", "cancel", "Cancelled").L(),
			m2o("first_approver_id", "First Approval", "hr.employee").R().Rt(), tx("notes", "Reasons")}},

	// Maintenance
	{Name: "maintenance.team", Label: "Maintenance Teams", NameField: "name", Fields: []Field{ch("name", "Team Name").Req().L(), it("color", "Color"), bo("active", "Active").Def("1")}},
	{Name: "maintenance.equipment.category", Label: "Equipment Categories", NameField: "name", Fields: []Field{
		ch("name", "Category Name").Req().L(), m2o("technician_user_id", "Responsible", "res.users").L(), tx("note", "Comments")}},
	{Name: "maintenance.equipment", Label: "Machines & Tools", NameField: "name", Fields: []Field{
		ch("name", "Equipment Name").Req().L(), m2o("category_id", "Equipment Category", "maintenance.equipment.category").L(),
		m2o("maintenance_team_id", "Maintenance Team", "maintenance.team").L(), m2o("technician_user_id", "Technician", "res.users").L(),
		m2o("workcenter_id", "Work Center", "mrp.workcenter").Rt(), ch("location", "Used in location").Rt(), da("assign_date", "Assigned Date").Rt(),
		ch("model", "Model").P("Product Information"), ch("serial_no", "Serial Number").L().P("Product Information"), m2o("partner_id", "Vendor", "res.partner").P("Product Information"),
		fl("cost", "Cost").P("Product Information"), da("warranty_date", "Warranty Expiration Date").P("Product Information"),
		it("period", "Preventive Maintenance Frequency (days)").P("Maintenance"), it("maintenance_duration", "Maintenance Duration (hours)").P("Maintenance"),
		tx("note", "Description").P("Description")}},
	{Name: "maintenance.request", Label: "Maintenance Requests", NameField: "name", StateField: "stage", Clickable: true,
		Calendar: &CalSpec{Start: "schedule_date", Duration: "duration", Color: "user_id", Mode: "week"},
		Steps:    []string{"new", "in_progress", "repaired", "scrap"},
		Fields: []Field{
			priority(), ch("name", "Subject").Req().L(), m2o("equipment_id", "Equipment", "maintenance.equipment").L(), m2o("workcenter_id", "Work Center", "mrp.workcenter"),
			sel("maintenance_for", "For", "equipment", "Equipment", "workcenter", "Work Center").Def("equipment"),
			da("request_date", "Request Date").L(), m2o("user_id", "Technician", "res.users").L().Rt(), m2o("maintenance_team_id", "Team", "maintenance.team").L().Rt(),
			sel("maintenance_type", "Maintenance Type", "corrective", "Corrective", "preventive", "Preventive").L().Rt().Def("corrective"),
			dt("schedule_date", "Scheduled Date").Rt(), fl("duration", "Duration (hours)").Rt(),
			sel("stage", "Stage", "new", "New Request", "in_progress", "In Progress", "repaired", "Repaired", "scrap", "Scrap").L(),
			tx("description", "Notes").P("Notes")}},

	// Marketing / technical
	{Name: "utm.campaign", Label: "Campaigns", NameField: "name", Fields: []Field{ch("name", "Campaign Name").Req().L(), m2o("user_id", "Responsible", "res.users").L()}},
	{Name: "utm.medium", Label: "Mediums", NameField: "name", Fields: []Field{ch("name", "Medium Name").Req().L(), bo("active", "Active").Def("1")}},
	{Name: "utm.source", Label: "Sources", NameField: "name", Fields: []Field{ch("name", "Source Name").Req().L()}},
	{Name: "ir.config_parameter", Label: "System Parameters", NameField: "key", Fields: []Field{ch("key", "Key").Req().L(), tx("value", "Value").L()}},
}

func init() {
	Models = append(Models, extraModels...)
	accessSeed = append(accessSeed,
		"res.partner.category 1:r--- 9:rwcu 23:rwcu",
		"res.partner.industry 1:r--- 9:rwcu",
		"res.currency 1:r--- 28:rwcu 4:rwcu",
		"res.country 0:r--- 4:rwcu", "res.country.state 0:r--- 4:rwcu", "res.country.group 0:r--- 4:rwcu",
		"res.bank 1:r--- 9:rwcu 28:rwcu", "res.partner.bank 1:r--- 9:rwcu 28:rwcu",
		"res.lang 0:r--- 4:rwcu",
		"account.fiscal.position 1:r--- 28:rwcu", "account.incoterms 1:r--- 28:rwcu",
		"product.tag 1:r--- 101:rwcu", "crm.tag 1:---- 21:rwc- 23:rwcu", "product.attribute 1:r--- 101:rwcu",
		"mail.activity.type 1:r--- 4:rwcu", "stock.route 1:r--- 67:rwcu",
		"calendar.event 1:rwcu", "project.project 51:r--- 52:rwcu", "project.task 1:rwcu", "project.task.type 1:r--- 52:rwcu", "knowledge.article 1:rwcu",
		"hr.department 1:r--- 39:rwcu", "hr.job 1:r--- 39:rwcu", "hr.employee 1:r--- 39:rwcu",
		"hr.leave.type 1:r--- 106:rwcu", "hr.leave 1:rwc- 105:rwcu",
		"maintenance.team 1:r--- 81:rwcu", "maintenance.equipment.category 1:r--- 81:rwcu", "maintenance.equipment 1:r--- 81:rwcu",
		"maintenance.request 1:rwc- 81:rwcu",
		"utm.campaign 1:rwcu", "utm.medium 1:rwcu", "utm.source 1:rwcu",
		"ir.config_parameter 4:rwcu",
	)
	ruleSeeds = append(ruleSeeds,
		ruleSeed{"Time Off: employee: read/modify own", "hr.leave", 1, "[('employee_id.user_id','=',user.id)]", "rwcu"},
		ruleSeed{"Time Off: officer: all", "hr.leave", 105, "[(1,'=',1)]", "rwcu"},
		ruleSeed{"Project: private tasks of others", "project.task", 0, "['|',('project_id','!=',False),('user_id','=',user.id)]", "rwcu"},
		ruleSeed{"Knowledge: hidden articles", "knowledge.article", 0, "[('internal_permission','!=','none')]", "r---"},
	)
	actions["hr.leave"] = map[string]actionFn{
		"approve": func(tx *sql.Tx, id int64, state string) error {
			if state != "confirm" {
				return notAllowed(state)
			}
			_, err := tx.Exec("UPDATE hr_leave SET state='validate', first_approver_id=(SELECT id FROM hr_employee WHERE user_id=? LIMIT 1) WHERE id=?", adminUser, id)
			leaveCloseActivities(tx, id, true, actorOf(tx))
			return err
		},
		"refuse": func(tx *sql.Tx, id int64, state string) error {
			if state != "confirm" && state != "validate" {
				return notAllowed(state)
			}
			_, err := tx.Exec("UPDATE hr_leave SET state='refuse' WHERE id=?", id)
			leaveCloseActivities(tx, id, false, "")
			return err
		},
		"reset": func(tx *sql.Tx, id int64, state string) error {
			if state != "refuse" && state != "cancel" {
				return errors.New("only refused or cancelled requests can be reset")
			}
			_, err := tx.Exec("UPDATE hr_leave SET state='confirm' WHERE id=?", id)
			if err == nil {
				scheduleActivity(tx, "hr.leave", id, leaveTypeApproval(tx), "", "", "", adminUser, adminUser)
			}
			return err
		},
	}
}

func seedExtra(tx *sql.Tx) {
	q := func(s string, a ...any) {
		if _, err := tx.Exec(s, a...); err != nil {
			panic(err.Error() + "\n" + s)
		}
	}
	q(`INSERT INTO res_currency(id,name,full_name,symbol,position,rate,rounding,active) VALUES
		(1,'IDR','Indonesian Rupiah','Rp','before',1,0.01,1),(2,'USD','US Dollar','$','before',0.0000615,0.01,1),
		(3,'EUR','Euro','€','after',0.0000565,0.01,0),(4,'SGD','Singapore Dollar','S$','before',0.0000826,0.01,0),(5,'CNY','Chinese Yuan','¥','before',0.000445,0.01,0)`)
	q(`INSERT INTO res_country(id,name,code,phone_code,currency_id) VALUES
		(1,'Indonesia','ID',62,1),(2,'Singapore','SG',65,4),(3,'Malaysia','MY',60,NULL),(4,'China','CN',86,5),(5,'United States','US',1,2),
		(6,'Germany','DE',49,3),(7,'India','IN',91,NULL),(8,'Japan','JP',81,NULL),(9,'Thailand','TH',66,NULL),(10,'Viet Nam','VN',84,NULL)`)
	q(`INSERT INTO res_country_state(name,code,country_id) VALUES
		('Aceh','AC',1),('Sumatera Utara','SU',1),('Sumatera Barat','SB',1),('Riau','RI',1),('Jambi','JA',1),('Sumatera Selatan','SS',1),
		('Bengkulu','BE',1),('Lampung','LA',1),('Kepulauan Bangka Belitung','BB',1),('Kepulauan Riau','KR',1),('DKI Jakarta','JK',1),
		('Jawa Barat','JB',1),('Jawa Tengah','JT',1),('DI Yogyakarta','YO',1),('Jawa Timur','JI',1),('Banten','BT',1),('Bali','BA',1),
		('Nusa Tenggara Barat','NB',1),('Nusa Tenggara Timur','NT',1),('Kalimantan Barat','KB',1),('Kalimantan Tengah','KT',1),
		('Kalimantan Selatan','KS',1),('Kalimantan Timur','KI',1),('Kalimantan Utara','KU',1),('Sulawesi Utara','SA',1),('Sulawesi Tengah','ST',1),
		('Sulawesi Selatan','SN',1),('Sulawesi Tenggara','SG',1),('Gorontalo','GO',1),('Sulawesi Barat','SR',1),('Maluku','MA',1),
		('Maluku Utara','MU',1),('Papua','PA',1),('Papua Barat','PB',1)`)
	q(`INSERT INTO res_country_group(name,country_codes) VALUES ('ASEAN','ID,SG,MY,TH,VN'),('Europe','DE')`)
	q(`INSERT INTO res_lang(name,code,iso_code,date_format,direction,active) VALUES
		('English (US)','en_US','en','%m/%d/%Y','ltr',1),('Indonesian / Bahasa Indonesia','id_ID','id','%d/%m/%Y','ltr',1)`)
	q(`INSERT INTO account_incoterms(code,name,active) VALUES ('EXW','EX WORKS',1),('FCA','FREE CARRIER',1),('FAS','FREE ALONGSIDE SHIP',1),
		('FOB','FREE ON BOARD',1),('CFR','COST AND FREIGHT',1),('CIF','COST, INSURANCE AND FREIGHT',1),('CPT','CARRIAGE PAID TO',1),
		('CIP','CARRIAGE AND INSURANCE PAID TO',1),('DPU','DELIVERED AT PLACE UNLOADED',1),('DAP','DELIVERED AT PLACE',1),('DDP','DELIVERED DUTY PAID',1)`)
	q(`INSERT INTO account_fiscal_position(name,auto_apply,country_id) VALUES ('Domestic',0,1),('Export / Foreign',0,NULL)`)
	q(`INSERT INTO res_partner_industry(name,full_name,active) VALUES ('Administrative','Administrative and Support Service Activities',1),
		('Agriculture','Agriculture',1),('Construction','Construction',1),('Education','Education',1),('Energy supply','Energy supply',1),
		('Finance/Insurance','Financial and Insurance Activities',1),('Food/Hospitality','Accommodation and Food Service Activities',1),
		('Health/Social','Human Health and Social Work Activities',1),('Manufacturing','Manufacturing',1),('Wholesale/Retail','Wholesale and Retail Trade',1),
		('Transportation/Logistics','Transportation and Storage',1),('Water supply','Water supply, sewerage, waste management',1)`)
	q(`INSERT INTO res_partner_category(name,color,active) VALUES ('Customer',1,1),('Vendor',2,1),('Distributor',3,1),('Maklon',4,1)`)
	q(`INSERT INTO mail_activity_type(name,category,delay_count,delay_unit,active) VALUES ('Email','default',0,'days',1),('Call','phonecall',2,'days',1),
		('Meeting','meeting',0,'days',1),('To-Do','default',5,'days',1),('Upload Document','upload_file',5,'days',1),('Request Signature','default',3,'days',1),
		('Exception','default',0,'days',1)`)
	q(`INSERT INTO mail_activity_type(name,category,res_model,delay_count,delay_unit,summary,active) VALUES
		('Time Off Approval','default','hr.leave',0,'days','',1),('Allocation Approval','default','hr.leave.allocation',0,'days','',1),
		('Maintenance Request','default','maintenance.request',0,'days','',1),('Order Upsell','default','sale.order',0,'days','',1)`)
	q(`UPDATE mail_activity_type SET icon=CASE category WHEN 'phonecall' THEN '📞' WHEN 'meeting' THEN '👥' WHEN 'upload_file' THEN '⬆' ELSE CASE name WHEN 'Email' THEN '✉' WHEN 'To-Do' THEN '✔' WHEN 'Request Signature' THEN '✍' WHEN 'Exception' THEN '⚠' ELSE '🕓' END END, sequence=id`)
	q(`INSERT INTO crm_tag(name,color) VALUES ('Product',1),('Services',2),('Information',3),('Design',4),('Training',5),('Consulting',6)`)
	q(`INSERT INTO product_attribute(name,display_type,create_variant,value_names) VALUES ('Ukuran','radio','always','Sachet, Botol 60 ml, Botol 100 ml')`)
	q(`INSERT INTO stock_route(name,sequence,product_selectable,warehouse_selectable,active) VALUES
		('Buy',5,1,0,1),('Manufacture',5,1,0,1),('Herbatech: Receive in 1 step (stock)',10,0,1,1),('Herbatech: Deliver in 1 step (ship)',20,0,1,1)`)
	q(`INSERT INTO utm_medium(name,active) VALUES ('Email',1),('Website',1),('Phone',1),('Direct',1),('Banner',1)`)
	q(`INSERT INTO utm_source(name) VALUES ('Search engine'),('Lead Recall'),('Newsletter'),('Facebook'),('LinkedIn')`)
	q(`INSERT INTO ir_config_parameter(key,value) VALUES ('web.base.url','http://localhost:5173'),('database.create_date','2026-12-10'),
		('base_setup.default_user_rights','1'),('mail.catchall.domain','herbatech.example')`)

	// HR
	q(`INSERT INTO hr_department(id,name,active) VALUES (1,'Administration',1),(2,'Produksi',1),(3,'Quality Control',1),(4,'Gudang',1),(5,'Sales',1),(6,'Finance',1),(7,'Purchasing',1)`)
	q(`INSERT INTO hr_job(name,department_id,no_of_recruitment) VALUES ('Operator Produksi',2,2),('QC Analyst',3,1),('Staff Gudang',4,0),('Sales Executive',5,1),('Accountant',6,0)`)
	q(`INSERT INTO hr_employee(id,name,job_title,work_email,department_id,user_id,employee_type,active) VALUES
		(1,'Administrator','Direktur','admin@herbatech.example',1,1,'employee',1),
		(2,'Finance Officer','Accountant','finance@herbatech.example',6,2,'employee',1),
		(3,'Sales Staff','Sales Executive','sales@herbatech.example',5,3,'employee',1),
		(4,'Purchasing Staff','Purchasing','purchase@herbatech.example',7,4,'employee',1),
		(5,'Warehouse Staff','Staff Gudang','gudang@herbatech.example',4,5,'employee',1),
		(6,'Production Staff','Operator Produksi','produksi@herbatech.example',2,6,'employee',1),
		(7,'QC Analyst','QC Analyst','qc@herbatech.example',3,7,'employee',1)`)
	seedOrganisation(tx)
	q(`INSERT INTO hr_leave_type(id,name,requires_allocation,leave_validation_type,request_unit,unpaid,active) VALUES
		(1,'Paid Time Off','yes','hr','day',0,1),(2,'Sick Time Off','no','hr','day',0,1),(3,'Compensatory Days','yes','manager','day',0,1),(4,'Unpaid','no','hr','day',1,1)`)
	q(`INSERT INTO hr_leave(employee_id,holiday_status_id,request_date_from,request_date_to,number_of_days,name,state) VALUES
		(5,1,'2026-12-22','2026-12-23',2,'Cuti akhir tahun','confirm'),(6,2,'2026-12-08','2026-12-08',1,'Sakit','validate')`)
	seedTimeOff(tx)
	seedReplenishment(tx)
	seedMPS(tx)

	// Maintenance
	q(`INSERT INTO maintenance_team(id,name,color,active) VALUES (1,'Internal Maintenance',1,1)`)
	q(`INSERT INTO maintenance_equipment_category(id,name) VALUES (1,'Mesin Produksi'),(2,'Peralatan Lab QC'),(3,'Computers')`)
	q(`INSERT INTO maintenance_equipment(id,name,category_id,maintenance_team_id,serial_no,location,period) VALUES
		(1,'Mesin Mixer 200L',1,1,'MX-200-001','Ruang Produksi',90),(2,'Mesin Filling Sachet',1,1,'FS-01','Ruang Produksi',60),
		(3,'Spektrofotometer UV-Vis',2,1,'UV-2026','Lab QC',180)`)
	q(`INSERT INTO maintenance_request(name,equipment_id,request_date,maintenance_team_id,maintenance_type,stage,priority,schedule_date,duration,user_id) VALUES
		('Kalibrasi spektrofotometer',3,'2026-12-12',1,'preventive','new','0',?,2,6),('Seal filling bocor',2,'2026-12-14',1,'corrective','in_progress','1',?,1.5,6)`,
		at(1, 9), at(0, 13))

	// Project / To-do / Calendar / Knowledge
	seedProject(tx)
	seedCalendar(tx)
	q(`INSERT INTO knowledge_article(icon,name,internal_permission,active,body) VALUES ('🏭','SOP Produksi','write',1,'Prosedur standar produksi herbal: penimbangan, pencampuran, pengisian, pengemasan.'),
		('🔬','SOP Quality Control','write',1,'Alur karantina - uji - release / reject batch.'),('📦','SOP Gudang','read',1,'Penerimaan, penyimpanan FIFO/FEFO, pengeluaran barang.')`)
}
