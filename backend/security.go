package main

// Access control modelled on Odoo 19:
//   - res.groups (with privileges = the per-app role selectors on the user form)
//   - ir.model.access (model-level CRUD rights per group)
//   - ir.rule (record rules: domains per group, global rules AND-ed, group rules OR-ed)
//   - menus filtered by group and by read access to their model.
// Groups, access rights and rules are seeded from the live instance (same ids).

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

// ---- user roles (Settings > Users > Access Rights) ----

type roleField struct {
	Field    string
	Priv     int    // res.groups.privilege id
	Category string // section on the user form
	Label    string
	Groups   []int // selectable groups, lowest first; a single group renders as a checkbox
}

var roleFields = []roleField{
	{"role_sales", 6, "Sales", "Sales", []int{21, 22, 23}},
	{"role_project", 12, "Services", "Project", []int{51, 52}},
	{"role_appointment", 8, "Services", "Appointment", []int{43, 44}},
	{"role_inventory", 14, "Supply Chain", "Inventory", []int{66, 67}},
	{"role_purchase", 17, "Supply Chain", "Purchase", []int{59, 60}},
	{"role_mrp", 16, "Supply Chain", "Manufacturing", []int{82, 83}},
	{"role_quality", 18, "Supply Chain", "Quality", []int{89, 90}},
	{"role_maintenance", 4, "Supply Chain", "Maintenance", []int{81}},
	{"role_accounting", 9, "Accounting", "Accounting", []int{26, 28}},
	{"role_bank", 10, "Accounting", "Bank", []int{33}},
	{"role_employees", 11, "Human Resources", "Employees", []int{39, 40}},
	{"role_timeoff", 15, "Human Resources", "Time Off", []int{105, 106}},
	{"role_payroll", 20, "Human Resources", "Payroll", []int{96, 97}},
	{"role_planning", 19, "Human Resources", "Planning", []int{49, 50}},
	{"role_surveys", 7, "Marketing", "Surveys", []int{41, 42}},
	{"role_canned", 3, "Marketing", "Canned Responses", []int{100}},
	{"role_dashboard", 13, "Productivity", "Dashboard", []int{34}},
	{"role_sign", 21, "Productivity", "Sign", []int{47, 48}},
	{"role_products", 5, "Master Data", "Products", []int{101}},
	{"role_contact", 2, "Master Data", "Contact", []int{9}},
	{"role_export", 1, "Master Data", "Export", []int{8}},
	{"role_admin", 0, "Administration", "Administration", []int{2, 4}},
}

// extra (feature) groups shown as checkboxes under "Extra Rights"
var extraRights = []struct {
	Field string
	Group int
	Label string
}{
	{"x_technical", 7, "Technical Features"},
	{"x_multi_company", 5, "Multi Companies"},
	{"x_multi_currency", 6, "Multi Currencies"},
	{"x_analytic", 15, "Analytic Accounting"},
	{"x_lots", 68, "Manage Lots / Serial Numbers"},
	{"x_packages", 71, "Manage Packages"},
	{"x_owners", 73, "Manage Different Stock Owners"},
}

type groupSeed struct {
	ID      int
	Name    string
	Priv    int
	Implied []int
}

var privileges = []struct {
	ID             int
	Category, Name string
}{
	{1, "Master Data", "Export"}, {2, "Master Data", "Contact"}, {3, "Marketing", "Canned Responses"}, {4, "Supply Chain", "Maintenance"},
	{5, "Master Data", "Products"}, {6, "Sales", "Sales"}, {7, "Marketing", "Surveys"}, {8, "Services", "Appointment"},
	{9, "Accounting", "Accounting"}, {10, "Accounting", "Bank"}, {11, "Human Resources", "Employees"}, {12, "Services", "Project"},
	{13, "Productivity", "Dashboard"}, {14, "Supply Chain", "Inventory"}, {15, "Human Resources", "Time Off"}, {16, "Supply Chain", "Manufacturing"},
	{17, "Supply Chain", "Purchase"}, {18, "Supply Chain", "Quality"}, {19, "Human Resources", "Planning"}, {20, "Human Resources", "Payroll"},
	{21, "Productivity", "Sign"},
}

var groupSeeds = []groupSeed{
	{21, "User: Own Documents Only", 6, []int{1}}, {22, "User: All Documents", 6, []int{21}}, {23, "Administrator", 6, []int{22, 100, 13}},
	{51, "User", 12, []int{1}}, {52, "Administrator", 12, []int{51, 100, 13}},
	{82, "User", 16, []int{89, 66}}, {83, "Administrator", 16, []int{82}},
	{89, "User", 18, []int{1}}, {90, "Administrator", 18, []int{89}},
	{26, "Invoicing", 9, []int{1}}, {28, "Administrator", 9, []int{102, 27}},
	{59, "User", 17, []int{1}}, {60, "Administrator", 17, []int{59}},
	{39, "Officer: Manage all employees", 11, []int{81, 1}}, {40, "Administrator", 11, []int{39, 48, 47, 93}},
	{101, "Create", 5, nil},
	{105, "Officer: Manage all requests", 15, []int{39, 104}}, {106, "Administrator", 15, []int{105}},
	{96, "Officer: Manage all contracts", 20, []int{39, 40, 105, 95}}, {97, "Administrator", 20, []int{40, 105, 96}},
	{42, "Administrator", 7, []int{41}}, {41, "User", 7, nil},
	{34, "Admin", 13, []int{1}}, {33, "Validate bank account", 10, nil},
	{43, "User", 8, []int{1}}, {44, "Administrator", 8, []int{43}},
	{100, "Canned Response Administrator", 3, nil}, {9, "Creation", 2, nil}, {8, "Allowed", 1, nil},
	{66, "User", 14, []int{89, 1}}, {67, "Administrator", 14, []int{66}},
	{81, "Equipment Manager", 4, []int{1}},
	{49, "User", 19, []int{1}}, {50, "Administrator", 19, []int{49}},
	{48, "Administrator", 21, []int{47}}, {47, "User: Own Templates", 21, []int{1}},
	{25, "Read-only", 0, []int{1}}, {102, "Invoicing & Banks", 0, []int{26}}, {27, "Bookkeeper", 0, []int{26, 25, 102}},
	{74, "A warning can be set on a partner (Stock)", 0, nil}, {61, "A warning can be set on a product or a customer (Purchase)", 0, nil},
	{36, "A warning can be set on a product or a customer (Sale)", 0, nil}, {2, "Access Rights", 0, []int{1}},
	{94, "Administrator", 0, nil}, {30, "Allow the cash rounding management", 0, nil}, {63, "Allow to define fiscal years of more or less than a year", 0, nil},
	{15, "Analytic Accounting", 0, nil}, {16, "Basic Pricelists", 0, nil}, {3, "Bypass HTML Field Sanitize", 0, nil},
	{107, "Default access for new users", 0, []int{23, 52, 83, 28, 60, 40, 106, 97, 42, 44, 9, 8, 67, 50}},
	{24, "Delivery Address", 0, nil}, {20, "Discount on lines", 0, nil}, {70, "Display Serial & Lot Number in Delivery Slips", 0, nil},
	{79, "Display Serial & Lot Number on Invoices", 0, nil}, {98, "Display payslip PDF", 0, nil}, {93, "Employee Manager", 0, []int{1}},
	{92, "Include expiration dates on delivery slip", 0, nil},
	{1, "Internal User", 0, []int{15, 16, 70, 98, 68, 64, 12, 65, 19, 72, 84, 6, 37, 62, 80, 7, 87}},
	{35, "Lock Confirmed Sales", 0, nil}, {13, "Mail Template Editor", 0, nil}, {73, "Manage Different Stock Owners", 0, nil},
	{68, "Manage Lots / Serial Numbers", 0, nil}, {64, "Manage Multiple Stock Locations", 0, nil}, {12, "Manage Multiple Units of Measure", 0, nil},
	{65, "Manage Multiple Warehouses", 0, nil}, {71, "Manage Packages", 0, nil}, {19, "Manage Product Variants", 0, nil},
	{72, "Manage Push and Pull inventory flows", 0, nil}, {84, "Manage Work Order Operations", 0, nil}, {91, "Manage Work Order timer on Shop Floor", 0, nil},
	{46, "Manage template access", 0, nil}, {99, "Manage your manufacturing orders from the shop floor display app", 0, nil},
	{95, "Manager", 0, []int{93}}, {5, "Multi Companies", 0, nil}, {6, "Multi Currencies", 0, nil}, {108, "Partial Purchase Deductibility", 0, nil},
	{69, "Print GS1 Barcodes for Lot & Serial Numbers", 0, nil}, {37, "Pro-forma Invoices", 0, nil}, {85, "Produce residual products", 0, nil},
	{38, "Quotation Templates", 0, nil}, {14, "Receive notifications in Odoo", 0, nil}, {75, "Require a signature on your delivery orders", 0, nil},
	{4, "Role / Administrator", 0, []int{101, 33, 100, 9, 8, 2, 3, 13, 109, 7}}, {10, "Role / Portal", 0, []int{70, 68}}, {11, "Role / Public", 0, nil},
	{62, "Send an automatic reminder email to confirm delivery", 0, nil}, {103, "Show Inalterability Features", 0, nil}, {110, "Show Lead Menu", 0, nil},
	{111, "Show Recurring Revenues Menu", 0, nil}, {80, "Stock Accounting Automatic", 0, nil}, {109, "Technical Documentation", 0, nil},
	{7, "Technical Features", 0, nil}, {104, "Time Off Responsible", 0, []int{1}}, {86, "Unlocked by default", 0, nil}, {57, "Use Milestones", 0, nil},
	{88, "Use Operation Dependencies", 0, nil}, {77, "Use Reception Report", 0, nil}, {87, "Use Reception Report with Manufacturing Orders", 0, nil},
	{55, "Use Recurring Tasks", 0, nil}, {54, "Use Stages on Project", 0, nil}, {56, "Use Task Dependencies", 0, nil},
}

// Access rights as on the live instance: "model group:rwcu ..." (0 = every user).
var accessSeed = []string{
	"account.account 1:r--- 21:r--- 25:r--- 26:r--- 28:rwcu 60:r--- 67:r--- 9:r---",
	"account.journal 21:r--- 25:r--- 26:r--- 28:rwcu 59:r--- 60:r--- 67:rw--",
	"account.move.line 10:r--- 21:r--- 25:r--- 26:rwcu 28:r--- 59:rwc- 60:rwcu",
	"account.move 10:r--- 21:r--- 25:r--- 26:rwcu 28:r--- 59:rwcu",
	"account.payment.term 10:r--- 1:r--- 21:r--- 28:rwcu",
	"account.payment 25:r--- 26:rwcu",
	"account.tax 1:r--- 21:r--- 25:r--- 26:r--- 28:rwcu 59:r--- 60:r---",
	"crm.team 1:r--- 21:r--- 23:rwcu", "crm.team.member 1:r--- 23:rwcu",
	"ir.model.access 2:rwcu 1:r---",
	"ir.rule 2:rwcu 1:r---",
	"res.groups 1:r--- 2:rwcu",
	"res.groups.privilege 1:r--- 2:rwcu",
	"mrp.bom.line 10:r--- 21:r--- 25:r--- 26:r--- 51:r--- 59:r--- 66:r--- 82:r--- 83:rwcu",
	"mrp.bom 10:r--- 21:r--- 25:r--- 26:r--- 51:r--- 59:r--- 66:r--- 82:r--- 83:rwcu",
	"mrp.production 10:rw-- 21:rwc- 66:r--- 82:rwcu 83:r---",
	"mrp.routing.workcenter 82:r--- 83:rwcu",
	"mrp.workcenter 82:r--- 83:rwcu",
	"mrp.workorder 21:r-c- 82:rwcu 83:rwcu",
	"product.category 101:rwcu 1:r---",
	"product.pricelist 101:rwcu 1:r--- 21:r--- 23:rwcu 67:rwcu 9:r---",
	"product.template 101:rwcu 10:r--- 1:r--- 59:r--- 66:r--- 82:r---",
	"purchase.order.line 10:r--- 25:r--- 26:rw-- 59:rwcu 60:rwcu 66:r---",
	"purchase.order 10:r--- 25:r--- 26:rw-- 59:rwcu 60:rwcu 66:r---",
	"quality.alert.team 89:r--- 90:rwcu",
	"quality.alert 89:rwc- 90:rwcu",
	"quality.check 66:rwc- 89:rwc- 90:rwcu",
	"quality.point 89:r--- 90:rwcu",
	"res.company 10:r--- 11:r--- 1:r--- 2:rwcu",
	"res.partner 10:r--- 11:r--- 1:r--- 21:rwc- 23:rwc- 28:r--- 51:r--- 59:r--- 60:rwc- 67:rwc- 82:r--- 83:rwc- 9:rwcu",
	"res.users 10:r--- 11:r--- 1:r--- 2:rwcu",
	"sale.order.line 10:r--- 21:rwcu 25:r--- 26:rw-- 27:rw-- 50:r--- 51:r--- 52:r--- 66:rw-- 82:rw--",
	"sale.order 10:r--- 21:rwc- 23:rwcu 25:r--- 26:rw-- 27:rw-- 50:r--- 51:r--- 52:r--- 66:rw-- 82:rw--",
	"stock.location 10:r--- 1:r--- 21:r--- 23:r--- 59:r--- 60:r--- 67:rwcu 9:r---",
	"stock.lot 10:r-c- 66:rwcu 89:r---",
	"stock.move 10:rwc- 21:rwc- 23:rwcu 25:r--- 26:rwc- 59:rwc- 60:rwcu 66:rwc- 67:rwcu 82:rwcu",
	"stock.picking.type 10:r--- 1:r--- 66:r--- 67:rwcu",
	"stock.picking 10:r--- 21:rwc- 23:rwcu 25:r--- 26:rwc- 59:rwcu 60:rwcu 66:rwcu 67:rwcu 89:r---",
	"stock.quant 1:r--- 66:rwc-",
	"stock.scrap 66:rwc- 67:rwcu",
	"stock.warehouse 10:r--- 1:r--- 21:r--- 59:r--- 60:r--- 67:rwcu",
	"uom.uom 101:rwcu 10:r--- 1:r--- 21:r--- 4:rwcu 82:r---",
	"stock.valuation.layer 25:r--- 66:r--- 67:r---",
}

// Clone-only models take the rights of the Odoo model they stand in for.
var accessAlias = map[string]string{
	"account.invoice.line": "account.move.line",
	"mail.message":         "",
}

type ruleSeed struct {
	Name, Model string
	Group       int // 0 = global
	Domain      string
	Perms       string // rwcu
}

// Record rules (live instance; multi-company and subcontractor rules omitted, single company).
var ruleSeeds = []ruleSeed{
	{"Personal Orders", "sale.order", 21, "['|',('user_id','=',user.id),('user_id','=',False)]", "rwcu"},
	{"All Orders", "sale.order", 22, "[(1,'=',1)]", "rwcu"},
	{"Portal Personal Quotations/Sales Orders", "sale.order", 10, "[('partner_id','child_of',[user.commercial_partner_id.id])]", "r---"},
	{"Stock User Sales Orders", "sale.order", 66, "[(1,'=',1)]", "rw--"},
	{"Personal Order Lines", "sale.order.line", 21, "['|',('order_id.user_id','=',user.id),('order_id.user_id','=',False)]", "rwcu"},
	{"All Orders Lines", "sale.order.line", 22, "[(1,'=',1)]", "rwcu"},
	{"Stock User Sales Orders Line", "sale.order.line", 66, "[(1,'=',1)]", "rw--"},
	{"Portal Purchase Orders", "purchase.order", 10, "[('partner_id','child_of',[user.commercial_partner_id.id])]", "r---"},
	{"Personal Invoices", "account.move", 21, "[('move_type','in',('out_invoice','out_refund')),'|',('invoice_user_id','=',user.id),('invoice_user_id','=',False)]", "rwcu"},
	{"All Invoices", "account.move", 22, "[('move_type','in',('out_invoice','out_refund'))]", "rwcu"},
	{"Purchase User Account Move", "account.move", 59, "[('move_type','in',('in_invoice','in_refund','in_receipt'))]", "rwcu"},
	{"Readonly Move", "account.move", 25, "[(1,'=',1)]", "r---"},
	{"All Journal Entries", "account.move", 26, "[(1,'=',1)]", "rwcu"},
	{"Portal Personal Account Invoices", "account.move", 10, "[('state','not in',('cancel','draft')),('move_type','in',('out_invoice','out_refund','in_invoice','in_refund')),('partner_id','child_of',[user.commercial_partner_id.id])]", "r---"},
	{"Personal Invoice Lines", "account.invoice.line", 21, "[('move_id.move_type','in',('out_invoice','out_refund')),'|',('move_id.invoice_user_id','=',user.id),('move_id.invoice_user_id','=',False)]", "rwcu"},
	{"All Invoice Lines", "account.invoice.line", 22, "[('move_id.move_type','in',('out_invoice','out_refund'))]", "rwcu"},
	{"Purchase User Invoice Lines", "account.invoice.line", 59, "[('move_id.move_type','in',('in_invoice','in_refund','in_receipt'))]", "rwcu"},
	{"Readonly Invoice Lines", "account.invoice.line", 25, "[(1,'=',1)]", "r---"},
	{"All Invoice Lines (Invoicing)", "account.invoice.line", 26, "[(1,'=',1)]", "rwcu"},
	{"Readonly Move Line", "account.move.line", 25, "[(1,'=',1)]", "r---"},
	{"All Journal Items", "account.move.line", 26, "[(1,'=',1)]", "rwcu"},
	{"Purchase User Account Move Line", "account.move.line", 59, "[('move_id.move_type','in',('in_invoice','in_refund','in_receipt'))]", "rwcu"},
	{"Personal Journal Items", "account.move.line", 21, "[('move_id.move_type','in',('out_invoice','out_refund')),'|',('move_id.invoice_user_id','=',user.id),('move_id.invoice_user_id','=',False)]", "r---"},
	{"All Salesteam", "crm.team", 22, "[(1,'=',1)]", "rwcu"},
	{"Portal Follower Transfers", "stock.picking", 10, "[('partner_id','=',user.partner_id.id)]", "r---"},
	{"res.partner: portal/public: read access on my commercial partner", "res.partner", 10, "[('id','child_of',user.commercial_partner_id.id)]", "r---"},
}

// ---- seeding ----

func seedSecurity(tx *sql.Tx) {
	for _, p := range privileges {
		tx.Exec("INSERT INTO res_groups_privilege(id,name,category,sequence) VALUES(?,?,?,?)", p.ID, p.Name, p.Category, p.ID)
	}
	for _, g := range groupSeeds {
		var priv any
		if g.Priv > 0 {
			priv = g.Priv
		}
		tx.Exec("INSERT INTO res_groups(id,name,privilege_id,implied_ids,share) VALUES(?,?,?,?,?)", g.ID, g.Name, priv, joinInts(g.Implied), g.ID == 10 || g.ID == 11)
	}
	for _, line := range accessSeed {
		parts := strings.Fields(line)
		for _, gp := range parts[1:] {
			g, p, _ := strings.Cut(gp, ":")
			gid, _ := strconv.Atoi(g)
			var grp any
			if gid > 0 {
				grp = gid
			}
			name := strings.ReplaceAll(parts[0], ".", "_") + "_" + g
			tx.Exec("INSERT INTO ir_model_access(name,model,group_id,perm_read,perm_write,perm_create,perm_unlink) VALUES(?,?,?,?,?,?,?)",
				name, parts[0], grp, p[0] == 'r', p[1] == 'w', p[2] == 'c', p[3] == 'u')
		}
	}
	for _, r := range ruleSeeds {
		var grp any
		if r.Group > 0 {
			grp = r.Group
		}
		tx.Exec("INSERT INTO ir_rule(name,model,group_id,domain_force,perm_read,perm_write,perm_create,perm_unlink,active) VALUES(?,?,?,?,?,?,?,?,1)",
			r.Name, r.Model, grp, r.Domain, r.Perms[0] == 'r', r.Perms[1] == 'w', r.Perms[2] == 'c', r.Perms[3] == 'u')
	}
}

func joinInts(xs []int) string {
	s := make([]string, len(xs))
	for i, x := range xs {
		s[i] = strconv.Itoa(x)
	}
	return strings.Join(s, ",")
}

// ---- models ----

func securityModels() []Model {
	perms := func() []Field {
		return []Field{bo("perm_read", "Read").L(), bo("perm_write", "Write").L(), bo("perm_create", "Create").L(), bo("perm_unlink", "Delete").L()}
	}
	users := Model{Name: "res.users", Label: "Users", NameField: "name", Fields: []Field{
		ch("name", "Name").Req().L(), ch("login", "Email Address / Login").Req().L(),
		ch("email", "Email"), m2o("partner_id", "Related Partner", "res.partner"),
		sel("user_type", "User Type", "internal", "Internal User", "portal", "Portal", "public", "Public").Req().L().Def("internal").Rt(),
		bo("active", "Active").Def("1").Rt(),
		ch("password", "Password").W("password").Rt(),
		ch("groups_summary", "Access").C().LO().L(),
	}}
	for _, rf := range roleFields {
		var f Field
		if len(rf.Groups) == 1 {
			f = bo(rf.Field, rf.Label+" / "+groupName(rf.Groups[0]))
		} else {
			o := []string{"", ""}
			for _, g := range rf.Groups {
				o = append(o, strconv.Itoa(g), groupName(g))
			}
			if rf.Field == "role_admin" {
				o = []string{"", "", "2", "Access Rights", "4", "Settings"}
			}
			f = sel(rf.Field, rf.Label, o...)
		}
		f.Page, f.Section = "Access Rights", rf.Category
		f = f.When("user_type=internal")
		users.Fields = append(users.Fields, f)
	}
	for _, x := range extraRights {
		f := bo(x.Field, x.Label).P("Access Rights")
		f.Section = "Extra Rights"
		users.Fields = append(users.Fields, f.When("user_type=internal"))
	}
	users.Fields = append(users.Fields, tx("groups_text", "Groups (all, implied included)").C().P("Groups"))

	return []Model{
		users,
		{Name: "res.groups.privilege", Label: "Privileges", NameField: "name", Fields: []Field{
			ch("name", "Name").Req().L(), ch("category", "Category").L(), it("sequence", "Sequence"), tx("description", "Description"),
			o2m("group_ids", "Groups", "res.groups", "privilege_id").P("Groups").Cols("name", "implied_names:Inherits")}},
		{Name: "res.groups", Label: "Groups", NameField: "name", Fields: []Field{
			ch("full_name", "Group").C().LO().L(),
			ch("name", "Name").Req(), m2o("privilege_id", "Privilege", "res.groups.privilege").L(),
			ch("implied_ids", "Inherited (ids)").W("ids").Rt(), ch("implied_names", "Inherits").C().Rt(),
			bo("share", "Share Group").Rt(),
			ch("user_count", "Users").C().L(),
			tx("users_text", "Users (incl. implied)").C().P("Users"),
			o2m("model_access", "Access Rights", "ir.model.access", "group_id").P("Access Rights").Cols("name", "model", "perm_read", "perm_write", "perm_create", "perm_unlink"),
			o2m("rule_groups", "Record Rules", "ir.rule", "group_id").P("Record Rules").Cols("name", "model", "domain_force", "perm_read", "perm_write", "perm_create", "perm_unlink"),
			tx("comment", "Notes").P("Notes")}},
		{Name: "ir.model.access", Label: "Access Rights", NameField: "name",
			InlineEdit: []string{"perm_read", "perm_write", "perm_create", "perm_unlink"},
			Fields:     append([]Field{ch("name", "Name").Req().L(), ch("model", "Model").Req().L(), m2o("group_id", "Group", "res.groups").L()}, perms()...)},
		{Name: "ir.rule", Label: "Record Rules", NameField: "name",
			Fields: append([]Field{ch("name", "Name").Req().L(), ch("model", "Model").Req().L(), m2o("group_id", "Group (empty = global)", "res.groups").L(),
				bo("active", "Active").Def("1").Rt(), tx("domain_force", "Domain").L()}, perms()...)},
	}
}

func groupName(id int) string {
	for _, g := range groupSeeds {
		if g.ID == id {
			return g.Name
		}
	}
	return strconv.Itoa(id)
}

// ---- passwords & sessions ----

func hashPassword(pw string) string {
	salt := make([]byte, 8)
	rand.Read(salt)
	return hashWith(hex.EncodeToString(salt), pw)
}

func hashWith(salt, pw string) string {
	h := sha256.Sum256([]byte(salt + ":" + pw))
	return salt + "$" + hex.EncodeToString(h[:])
}

func checkPassword(stored, pw string) bool {
	salt, _, ok := strings.Cut(stored, "$")
	return ok && subtle.ConstantTimeCompare([]byte(hashWith(salt, pw)), []byte(stored)) == 1
}

// Env is the per-request security context.
type Env struct {
	UID     int64
	Name    string
	Partner int64
	Groups  map[int]bool
	Debug   bool // developer mode: "Technical Features" (group 7) items only show in it, as in Odoo
}

type ctxKey struct{}

func envOf(r *http.Request) *Env {
	if e, ok := r.Context().Value(ctxKey{}).(*Env); ok {
		return e
	}
	return &Env{UID: adminUser, Groups: map[int]bool{}}
}

func loadEnv(uid int64) (*Env, error) {
	rows, err := db.Query("SELECT * FROM res_users WHERE id=? AND IFNULL(active,1)=1", uid)
	if err != nil {
		return nil, err
	}
	data := scanRows(rows)
	rows.Close()
	if len(data) == 0 {
		return nil, errors.New("user not found")
	}
	u := data[0]
	e := &Env{UID: uid, Name: fmt.Sprint(u["name"]), Groups: userGroups(u)}
	if p, ok := u["partner_id"].(int64); ok {
		e.Partner = p
	}
	return e, nil
}

// userGroups: base group from the user type, the selected roles, then the implied closure.
func userGroups(u map[string]any) map[int]bool {
	direct := []int{}
	switch fmt.Sprint(u["user_type"]) {
	case "portal":
		direct = append(direct, 10)
	case "public":
		direct = append(direct, 11)
	default:
		direct = append(direct, 1)
		for _, rf := range roleFields {
			v := u[rf.Field]
			if len(rf.Groups) == 1 {
				if truthy(v) {
					direct = append(direct, rf.Groups[0])
				}
			} else if n, err := strconv.Atoi(fmt.Sprint(v)); err == nil && n > 0 {
				direct = append(direct, n)
			}
		}
		for _, x := range extraRights {
			if truthy(u[x.Field]) {
				direct = append(direct, x.Group)
			}
		}
	}
	return closure(direct)
}

func truthy(v any) bool {
	switch x := v.(type) {
	case int64:
		return x != 0
	case bool:
		return x
	case float64:
		return x != 0
	case string:
		return x == "1" || x == "true"
	}
	return false
}

func impliedMap() map[int][]int {
	out := map[int][]int{}
	rows, err := db.Query("SELECT id, IFNULL(implied_ids,'') FROM res_groups")
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id int
		var s string
		rows.Scan(&id, &s)
		for _, p := range strings.Split(s, ",") {
			if n, err := strconv.Atoi(strings.TrimSpace(p)); err == nil {
				out[id] = append(out[id], n)
			}
		}
	}
	return out
}

func closure(direct []int) map[int]bool {
	imp := impliedMap()
	set := map[int]bool{}
	var add func(int)
	add = func(g int) {
		if set[g] {
			return
		}
		set[g] = true
		for _, x := range imp[g] {
			add(x)
		}
	}
	for _, g := range direct {
		add(g)
	}
	return set
}

func (e *Env) has(g int) bool {
	if g == gTechnical && !e.Debug {
		return false
	}
	return e.Groups[g]
}

// ---- model access (ir.model.access) ----

var permCol = map[string]string{"read": "perm_read", "write": "perm_write", "create": "perm_create", "unlink": "perm_unlink"}

func (e *Env) canAccess(model, perm string) bool {
	if alias, ok := accessAlias[model]; ok {
		if alias == "" {
			return e.has(1)
		}
		model = alias
	}
	rows, err := db.Query("SELECT IFNULL(group_id,0), IFNULL("+permCol[perm]+",0) FROM ir_model_access WHERE model=?", model)
	if err != nil {
		return false
	}
	defer rows.Close()
	any := false
	for rows.Next() {
		var g, p int
		rows.Scan(&g, &p)
		any = true
		if p == 1 && (g == 0 || e.has(g)) {
			return true
		}
	}
	// models without any access row: open to internal users (clone-only helpers)
	return !any && e.has(1)
}

func accessError(md *Model, perm string) error {
	verb := map[string]string{"read": "read", "write": "modify", "create": "create", "unlink": "delete"}[perm]
	return fmt.Errorf("You are not allowed to %s '%s' (%s) records. Contact your administrator to request access.", verb, md.Label, md.Name)
}

// ---- record rules (ir.rule) ----

// ruleSQL returns a WHERE fragment restricting md for perm, or "" when unrestricted.
func (e *Env) ruleSQL(md *Model, perm string) (string, []any) {
	rows, err := db.Query("SELECT IFNULL(group_id,0), IFNULL(domain_force,'') FROM ir_rule WHERE model=? AND IFNULL(active,1)=1 AND IFNULL("+permCol[perm]+",0)=1", md.Name)
	if err != nil {
		return "", nil
	}
	type rr struct {
		g int
		d string
	}
	var rs []rr
	for rows.Next() {
		var x rr
		rows.Scan(&x.g, &x.d)
		rs = append(rs, x)
	}
	rows.Close()
	var global, group []string
	var gargs, oargs []any
	for _, r := range rs {
		if r.g != 0 && !e.has(r.g) {
			continue
		}
		s, a, err := e.domainSQL(md, r.d)
		if err != nil {
			s, a = "1=0", nil // a broken rule denies, like Odoo raising on it
		}
		if r.g == 0 {
			global = append(global, "("+s+")")
			gargs = append(gargs, a...)
		} else {
			group = append(group, "("+s+")")
			oargs = append(oargs, a...)
		}
	}
	parts := global
	args := gargs
	if len(group) > 0 {
		parts = append(parts, "("+strings.Join(group, " OR ")+")")
		args = append(args, oargs...)
	}
	if len(parts) == 0 {
		return "", nil
	}
	return strings.Join(parts, " AND "), args
}

// recordAllowed checks one record against the record rules for perm.
func (e *Env) recordAllowed(md *Model, id int64, perm string) bool {
	where, args := e.ruleSQL(md, perm)
	if where == "" {
		return true
	}
	var n int
	db.QueryRow("SELECT COUNT(*) FROM "+table(md.Name)+" WHERE id=? AND "+where, append([]any{id}, args...)...).Scan(&n)
	return n > 0
}

// check combines model access and record rules; nil when allowed.
func (e *Env) check(md *Model, id int64, perm string) error {
	if !e.canAccess(md.Name, perm) {
		return accessError(md, perm)
	}
	if id > 0 && !e.recordAllowed(md, id, perm) {
		return fmt.Errorf("Due to security restrictions, you are not allowed to %s this '%s' record (id %d). Contact your administrator to request access.",
			map[string]string{"read": "access", "write": "modify", "create": "create", "unlink": "delete"}[perm], md.Label, id)
	}
	return nil
}

// ---- domain → SQL ----

type dtok struct {
	kind string // [ ] ( ) , str num id
	val  string
}

func lexDomain(s string) ([]dtok, error) {
	var out []dtok
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			i++
		case strings.ContainsRune("[](),", rune(c)):
			out = append(out, dtok{string(c), ""})
			i++
		case c == '\'' || c == '"':
			j := i + 1
			for j < len(s) && s[j] != c {
				j++
			}
			if j >= len(s) {
				return nil, errors.New("unterminated string")
			}
			out = append(out, dtok{"str", s[i+1 : j]})
			i = j + 1
		default:
			j := i
			for j < len(s) && !strings.ContainsRune(" \t\r\n[](),'\"", rune(s[j])) {
				j++
			}
			w := s[i:j]
			if _, err := strconv.ParseFloat(w, 64); err == nil {
				out = append(out, dtok{"num", w})
			} else {
				out = append(out, dtok{"id", w})
			}
			i = j
		}
	}
	return out, nil
}

type dparser struct {
	t []dtok
	i int
}

func (p *dparser) peek() dtok {
	if p.i < len(p.t) {
		return p.t[p.i]
	}
	return dtok{"eof", ""}
}
func (p *dparser) next() dtok { t := p.peek(); p.i++; return t }
func (p *dparser) expect(k string) error {
	if t := p.next(); t.kind != k {
		return fmt.Errorf("expected %s, got %q", k, t.kind+t.val)
	}
	return nil
}

// value: scalar or list/tuple of scalars
func (p *dparser) value() (any, error) {
	t := p.peek()
	if t.kind == "[" || t.kind == "(" {
		p.next()
		closeK := map[string]string{"[": "]", "(": ")"}[t.kind]
		var xs []any
		for p.peek().kind != closeK {
			v, err := p.value()
			if err != nil {
				return nil, err
			}
			xs = append(xs, v)
			if p.peek().kind == "," {
				p.next()
			}
		}
		p.next()
		return xs, nil
	}
	p.next()
	switch t.kind {
	case "str":
		return t.val, nil
	case "num":
		f, _ := strconv.ParseFloat(t.val, 64)
		return f, nil
	case "id":
		return ident(t.val), nil
	}
	return nil, fmt.Errorf("unexpected %q", t.val)
}

type identRef string

func ident(s string) any {
	switch s {
	case "True":
		return true
	case "False", "None":
		return false
	}
	return identRef(s)
}

type leaf struct {
	field string
	op    string
	val   any
}

func parseDomain(s string) ([]any, error) {
	toks, err := lexDomain(s)
	if err != nil {
		return nil, err
	}
	p := &dparser{t: toks}
	if err := p.expect("["); err != nil {
		return nil, err
	}
	var items []any
	for p.peek().kind != "]" {
		t := p.peek()
		switch t.kind {
		case "str":
			p.next()
			items = append(items, t.val) // '|', '&', '!'
		case "(":
			p.next()
			lhs, err := p.value()
			if err != nil {
				return nil, err
			}
			p.expect(",")
			op, err := p.value()
			if err != nil {
				return nil, err
			}
			p.expect(",")
			rhs, err := p.value()
			if err != nil {
				return nil, err
			}
			if err := p.expect(")"); err != nil {
				return nil, err
			}
			items = append(items, leaf{fmt.Sprint(lhs), fmt.Sprint(op), rhs})
		default:
			return nil, fmt.Errorf("unexpected %q in domain", t.kind+t.val)
		}
		if p.peek().kind == "," {
			p.next()
		}
		if p.peek().kind == "eof" {
			return nil, errors.New("unterminated domain")
		}
	}
	return items, nil
}

func (e *Env) domainSQL(md *Model, dom string) (string, []any, error) {
	items, err := parseDomain(dom)
	if err != nil {
		return "", nil, err
	}
	if len(items) == 0 {
		return "1=1", nil, nil
	}
	pos := 0
	var args []any
	var expr func() (string, error)
	expr = func() (string, error) {
		if pos >= len(items) {
			return "", errors.New("domain: missing operand")
		}
		it := items[pos]
		pos++
		switch x := it.(type) {
		case string:
			switch x {
			case "!":
				a, err := expr()
				return "NOT (" + a + ")", err
			case "|", "&":
				a, err := expr()
				if err != nil {
					return "", err
				}
				b, err := expr()
				if err != nil {
					return "", err
				}
				op := map[string]string{"|": " OR ", "&": " AND "}[x]
				return "(" + a + op + b + ")", nil
			}
			return "", fmt.Errorf("unknown operator %q", x)
		case leaf:
			s, a, err := e.leafSQL(md, x)
			args = append(args, a...)
			return s, err
		}
		return "", errors.New("bad domain item")
	}
	// top level: implicit AND between consecutive expressions
	var parts []string
	for pos < len(items) {
		s, err := expr()
		if err != nil {
			return "", nil, err
		}
		parts = append(parts, s)
	}
	return strings.Join(parts, " AND "), args, nil
}

func (e *Env) resolve(v any) any {
	switch x := v.(type) {
	case identRef:
		switch string(x) {
		case "user.id", "uid":
			return e.UID
		case "user.partner_id.id", "user.commercial_partner_id.id", "user.partner_id.commercial_partner_id.id":
			return e.Partner
		case "company_id", "user.company_id.id":
			return int64(1)
		case "company_ids", "user.company_ids.ids":
			return []any{int64(1)}
		}
		return x
	case []any:
		out := make([]any, len(x))
		for i, y := range x {
			out[i] = e.resolve(y)
		}
		return out
	case float64:
		if x == float64(int64(x)) {
			return int64(x)
		}
	}
	return v
}

func (e *Env) leafSQL(md *Model, l leaf) (string, []any, error) {
	if l.field == "1" || l.field == "0" { // (1,'=',1) / (0,'=',1)
		if l.field == "1" && fmt.Sprint(e.resolve(l.val)) == "1" && l.op == "=" {
			return "1=1", nil, nil
		}
		return "1=0", nil, nil
	}
	name, rest, dotted := strings.Cut(l.field, ".")
	if name != "id" && !hasField(md, name) {
		return "", nil, fmt.Errorf("unknown field %s on %s", name, md.Name)
	}
	if dotted {
		f := findField(md, name)
		rel := findModel(f.Relation)
		if f.Type != "many2one" || rel == nil {
			return "", nil, fmt.Errorf("cannot traverse %s", l.field)
		}
		sub, args, err := e.leafSQL(rel, leaf{rest, l.op, l.val})
		if err != nil {
			return "", nil, err
		}
		return name + " IN (SELECT id FROM " + table(rel.Name) + " WHERE " + sub + ")", args, nil
	}
	v := e.resolve(l.val)
	op := strings.ToLower(l.op)
	if op == "child_of" || op == "parent_of" {
		op = "in"
	}
	if b, ok := v.(bool); ok && !b && (op == "=" || op == "!=") {
		if op == "=" {
			return "(" + name + " IS NULL OR " + name + "='' OR " + name + "=0)", nil, nil
		}
		return "(" + name + " IS NOT NULL AND " + name + "<>'' AND " + name + "<>0)", nil, nil
	}
	switch op {
	case "in", "not in":
		xs, ok := v.([]any)
		if !ok {
			xs = []any{v}
		}
		if len(xs) == 0 {
			if op == "in" {
				return "1=0", nil, nil
			}
			return "1=1", nil, nil
		}
		ph := strings.TrimRight(strings.Repeat("?,", len(xs)), ",")
		return name + " " + strings.ToUpper(op) + " (" + ph + ")", xs, nil
	case "=", "!=", "<", ">", "<=", ">=":
		sop := op
		if op == "!=" {
			sop = "<>"
		}
		return name + " " + sop + " ?", []any{v}, nil
	case "like", "ilike", "=like", "=ilike":
		pat := fmt.Sprint(v)
		if !strings.HasPrefix(op, "=") {
			pat = "%" + pat + "%"
		}
		return name + " LIKE ?", []any{pat}, nil
	case "not like", "not ilike":
		return name + " NOT LIKE ?", []any{"%" + fmt.Sprint(v) + "%"}, nil
	}
	return "", nil, fmt.Errorf("unsupported operator %s", l.op)
}

// ---- menus ----

func visibleMenus(e *Env, ms []Menu) []Menu {
	var out []Menu
	for _, m := range ms {
		if len(m.Groups) > 0 && !slices.ContainsFunc(m.Groups, e.has) {
			continue
		}
		if m.Model != "" && !e.canAccess(m.Model, "read") {
			continue
		}
		if v, _, _ := strings.Cut(m.View, "?"); m.View != "" && viewModel[v] != "" && !e.canAccess(viewModel[v], "read") {
			continue
		}
		kids := visibleMenus(e, m.Children)
		if len(m.Children) > 0 && len(kids) == 0 && m.Model == "" && m.View == "" && m.Res == "" {
			continue
		}
		m.Children = kids
		out = append(out, m)
	}
	return out
}

// client views → the model whose read right they need
var viewModel = map[string]string{
	"accounting-dashboard":    "account.move",
	"stock-valuation-closing": "account.move",
	"inventory-overview":      "stock.picking",
}

// ---- users: computed columns, defaults, password handling ----

func computeUser(row map[string]any) {
	gs := userGroups(row)
	var names []string
	for _, g := range groupSeeds {
		if gs[g.ID] {
			names = append(names, fullGroupName(g.ID))
		}
	}
	slices.Sort(names)
	row["groups_text"] = strings.Join(names, "\n")
	var roles []string
	for _, rf := range roleFields {
		v := row[rf.Field]
		if len(rf.Groups) > 1 {
			if n, err := strconv.Atoi(fmt.Sprint(v)); err == nil && n > 0 && rf.Field != "role_admin" {
				roles = append(roles, rf.Label+": "+groupName(n))
			}
		}
	}
	switch fmt.Sprint(row["user_type"]) {
	case "portal":
		row["groups_summary"] = "Portal"
	case "public":
		row["groups_summary"] = "Public"
	default:
		if fmt.Sprint(row["role_admin"]) == "4" {
			roles = append([]string{"Settings"}, roles...)
		}
		row["groups_summary"] = strings.Join(roles, " · ")
	}
	row["password"] = ""
}

func fullGroupName(id int) string {
	var name string
	var priv sql.NullString
	db.QueryRow("SELECT g.name, p.name FROM res_groups g LEFT JOIN res_groups_privilege p ON p.id=g.privilege_id WHERE g.id=?", id).Scan(&name, &priv)
	if priv.Valid {
		return priv.String + " / " + name
	}
	return name
}

func computeGroup(row map[string]any) {
	id := int(asInt(row["id"]))
	row["full_name"] = fullGroupName(id)
	row["display_name"] = row["full_name"]
	var names []string
	for _, p := range strings.Split(fmt.Sprint(row["implied_ids"]), ",") {
		if n, err := strconv.Atoi(strings.TrimSpace(p)); err == nil {
			names = append(names, fullGroupName(n))
		}
	}
	row["implied_names"] = strings.Join(names, ", ")
	rows, err := db.Query("SELECT * FROM res_users WHERE IFNULL(active,1)=1")
	if err != nil {
		return
	}
	us := scanRows(rows)
	rows.Close()
	var who []string
	for _, u := range us {
		if userGroups(u)[id] {
			who = append(who, fmt.Sprint(u["name"]))
		}
	}
	row["user_count"] = strconv.Itoa(len(who))
	row["users_text"] = strings.Join(who, "\n")
}

func asInt(v any) int64 {
	switch x := v.(type) {
	case int64:
		return x
	case int:
		return int64(x)
	case float64:
		return int64(x)
	case string:
		n, _ := strconv.ParseInt(x, 10, 64)
		return n
	}
	return 0
}

// userDefaults: new users get the roles of "Default access for new users" (group 107).
func userDefaults(in map[string]any) {
	if empty(in["user_type"]) {
		in["user_type"] = "internal"
	}
	if _, ok := in["active"]; !ok {
		in["active"] = true
	}
	var implied string
	db.QueryRow("SELECT IFNULL(implied_ids,'') FROM res_groups WHERE id=107").Scan(&implied)
	defs := map[int]bool{}
	for _, p := range strings.Split(implied, ",") {
		if n, err := strconv.Atoi(strings.TrimSpace(p)); err == nil {
			defs[n] = true
		}
	}
	for _, rf := range roleFields {
		if _, ok := in[rf.Field]; ok {
			continue
		}
		for i := len(rf.Groups) - 1; i >= 0; i-- {
			if defs[rf.Groups[i]] {
				if len(rf.Groups) == 1 {
					in[rf.Field] = true
				} else {
					in[rf.Field] = strconv.Itoa(rf.Groups[i])
				}
				break
			}
		}
	}
}

// passwordInput hashes a submitted password; empty means "unchanged".
func passwordInput(md *Model, in map[string]any) {
	if md.Name != "res.users" {
		return
	}
	if pw, ok := in["password"].(string); ok && pw != "" {
		in["password"] = hashPassword(pw)
	} else {
		delete(in, "password")
	}
}

// ---- session endpoints ----

func sessionInfo(w http.ResponseWriter, r *http.Request) {
	e := envOf(r)
	var company string
	db.QueryRow("SELECT name FROM res_company WHERE id=1").Scan(&company)
	jsonOut(w, 200, map[string]any{"uid": e.UID, "user": e.Name, "company": company,
		"isAdmin": e.has(4), "isPortal": e.has(10) || e.has(11), "debug": e.Debug, "canDebug": e.Groups[gTechnical]})
}

func logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie("sid"); err == nil {
		sessMu.Lock()
		delete(sessions, c.Value)
		sessMu.Unlock()
	}
	http.SetCookie(w, &http.Cookie{Name: "sid", Value: "", Path: "/", MaxAge: -1})
	jsonOut(w, 200, map[string]bool{"ok": true})
}

func withEnv(r *http.Request, e *Env) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), ctxKey{}, e))
}

// ownerDefaults: documents belong to the user creating them (salesperson, buyer, invoice user).
func ownerDefaults(md *Model, in map[string]any, e *Env) {
	switch md.Name {
	case "sale.order", "purchase.order", "calendar.event":
		if empty(in["user_id"]) {
			in["user_id"] = e.UID
		}
	case "crm.lead":
		if empty(in["user_id"]) {
			in["user_id"] = e.UID
		}
		if empty(in["team_id"]) {
			in["team_id"] = 1
		}
	case "account.move":
		if empty(in["invoice_user_id"]) {
			in["invoice_user_id"] = e.UID
		}
	case "res.users":
		userDefaults(in)
	}
}

// metaFor adds the current user's rights so the UI can hide Create/Save/Delete.
func metaFor(md *Model, e *Env) map[string]any {
	b, _ := json.Marshal(md)
	out := map[string]any{}
	json.Unmarshal(b, &out)
	var btns []Button
	for _, b := range md.Buttons {
		if len(b.Groups) == 0 || slices.ContainsFunc(b.Groups, e.has) {
			btns = append(btns, b)
		}
	}
	out["buttons"] = btns
	out["access"] = map[string]bool{
		"read": e.canAccess(md.Name, "read"), "write": e.canAccess(md.Name, "write"),
		"create": e.canAccess(md.Name, "create"), "unlink": e.canAccess(md.Name, "unlink"),
	}
	return out
}

func guard(model, perm string, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if md := findModel(model); md != nil && deny(w, envOf(r).check(md, 0, perm)) {
			return
		}
		h(w, r)
	}
}

// guardRecord protects /{model}/{id} side endpoints (chatter, smart buttons).
func guardRecord(perm string, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if md := findModel(r.PathValue("model")); md != nil {
			id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
			if deny(w, envOf(r).check(md, id, perm)) {
				return
			}
		}
		h(w, r)
	}
}

// buttonAllowed enforces a button's groups server-side as well.
func (e *Env) buttonAllowed(md *Model, name string) bool {
	for _, b := range md.Buttons {
		if b.Name == name && len(b.Groups) > 0 {
			return slices.ContainsFunc(b.Groups, e.has)
		}
	}
	return true
}

// guardGroups lets through users in one of the groups (accounting reports, closing).
func guardGroups(h http.HandlerFunc, groups ...int) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !slices.ContainsFunc(groups, envOf(r).has) {
			jsonOut(w, 403, map[string]string{"error": "You are not allowed to access this report. Contact your administrator to request access."})
			return
		}
		h(w, r)
	}
}
