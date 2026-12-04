/*
© 2025 Sharon Aicler (saichler@gmail.com)

Layer 8 Ecosystem is licensed under the Apache License, Version 2.0.
You may obtain a copy of the License at:

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package tests

import (
	"testing"

	"github.com/saichler/l8orm/go/orm/convert"
	"github.com/saichler/l8orm/go/orm/persist"
	"github.com/saichler/l8orm/go/orm/plugins/postgres"
	"github.com/saichler/l8orm/go/types/l8orms"
	"github.com/saichler/l8ql/go/gsql/interpreter"
	"github.com/saichler/l8srlz/go/serialize/object"
	. "github.com/saichler/l8test/go/infra/t_resources"
	"github.com/saichler/l8types/go/ifs"
	"github.com/saichler/l8types/go/testtypes"
)

func fullOperational(id string) *testtypes.TestOperational {
	return &testtypes.TestOperational{
		OperationalId: id,
		Name:          "name-" + id,
		Status:        "up",
		Load:          42,
		Live:          &testtypes.TestOperationalSub{SubId: "live", Value: "v", State: 1},
		Counters:      map[string]int64{"rx": 7},
		Info:          &testtypes.TestOperationalSub{SubId: "info", Value: "info-v", State: 2},
		Items:         []*testtypes.TestOperationalSub{{SubId: "a", Value: "a-v", State: 3}},
		ItemMap:       map[string]*testtypes.TestOperationalSub{"k": {SubId: "k", Value: "k-v", State: 4}},
	}
}

func relationalData(t *testing.T, action ifs.Action, item interface{}, res ifs.IResources) *l8orms.L8OrmRData {
	t.Helper()
	resp := convert.ConvertTo(action, object.New(nil, item), res)
	if resp.Error() != nil {
		t.Fatal(resp.Error())
	}
	return resp.Element().(*l8orms.L8OrmRData)
}

// rowsOf returns the rows of a table that hold the given attribute of their parent.
func rowsOf(data *l8orms.L8OrmRData, table, attribute string) []*l8orms.L8OrmRow {
	result := make([]*l8orms.L8OrmRow, 0)
	t, ok := data.Tables[table]
	if !ok {
		return result
	}
	for _, inst := range t.InstanceRows {
		if attrRows, ok := inst.AttributeRows[attribute]; ok {
			result = append(result, attrRows.Rows...)
		}
	}
	return result
}

func hasColumn(data *l8orms.L8OrmRData, table string, row *l8orms.L8OrmRow, column string) bool {
	col, ok := data.Tables[table].Columns[column]
	if !ok {
		return false
	}
	_, ok = row.ColumnValues[col]
	return ok
}

// The ORM never converts operational fields to rows or column values.
func TestOperationalNotConverted(t *testing.T) {
	res, _ := CreateResources(25010, 1, ifs.Info_Level)
	data := relationalData(t, ifs.POST, fullOperational("1"), res)

	roots := rowsOf(data, "TestOperational", "")
	if len(roots) != 1 {
		t.Fatalf("expected 1 root row, got %d", len(roots))
	}
	for _, column := range []string{"Status", "Load", "Counters"} {
		if hasColumn(data, "TestOperational", roots[0], column) {
			t.Fatalf("operational column %s was written", column)
		}
	}
	if !hasColumn(data, "TestOperational", roots[0], "Name") {
		t.Fatal("the plain Name column is missing")
	}
	if len(rowsOf(data, "TestOperationalSub", "Live")) != 0 {
		t.Fatal("the operational Live message was written")
	}
	for _, attribute := range []string{"Info", "Items", "ItemMap"} {
		rows := rowsOf(data, "TestOperationalSub", attribute)
		if len(rows) != 1 {
			t.Fatalf("expected 1 %s row, got %d", attribute, len(rows))
		}
		if hasColumn(data, "TestOperationalSub", rows[0], "State") {
			t.Fatalf("operational State of %s was written", attribute)
		}
		if !hasColumn(data, "TestOperationalSub", rows[0], "Value") {
			t.Fatalf("plain Value of %s is missing", attribute)
		}
	}
}

// A PATCH of only operational fields has no row to write; a mixed one writes
// only the plain field.
func TestOperationalPatchRows(t *testing.T) {
	res, _ := CreateResources(25011, 1, ifs.Info_Level)
	patch := &testtypes.TestOperational{OperationalId: "1", Status: "down", Load: 1,
		Info: &testtypes.TestOperationalSub{SubId: "info", State: 9}}
	if convert.HasRows(relationalData(t, ifs.PATCH, patch, res)) {
		t.Fatal("an operational-only PATCH has rows to write")
	}
	patch.Name = "renamed"
	data := relationalData(t, ifs.PATCH, patch, res)
	roots := rowsOf(data, "TestOperational", "")
	if len(roots) != 1 || !hasColumn(data, "TestOperational", roots[0], "Name") ||
		hasColumn(data, "TestOperational", roots[0], "Status") {
		t.Fatal("a mixed PATCH should write Name and not Status")
	}
	if len(rowsOf(data, "TestOperationalSub", "Info")) != 0 {
		t.Fatal("the Info row carries only its key and an operational field")
	}
	// A POST keeps a row with only its key.
	if !convert.HasRows(relationalData(t, ifs.POST, &testtypes.TestOperational{OperationalId: "2"}, res)) {
		t.Fatal("a POST must write its row")
	}
}

func cleanOperational(nic ifs.IVNic) {
	db := openDBConection(nic.Resources())
	defer db.Close()
	db.Exec("drop table if exists testoperational;")
	db.Exec("drop table if exists testoperationalsub;")
}

func readDb(t *testing.T, p *postgres.Postgres, res ifs.IResources, query string) []*testtypes.TestOperational {
	t.Helper()
	q, err := interpreter.NewQuery(query, res)
	if err != nil {
		t.Fatal(err)
	}
	resp := p.Read(q, res)
	if resp.Error() != nil {
		t.Fatal(resp.Error())
	}
	result := make([]*testtypes.TestOperational, 0)
	for _, e := range resp.Elements() {
		if item, ok := e.(*testtypes.TestOperational); ok {
			result = append(result, item)
		}
	}
	return result
}

func serviceQuery(t *testing.T, nic ifs.IVNic, h ifs.IServiceHandler, query string) []*testtypes.TestOperational {
	t.Helper()
	q, err := object.NewQuery(query, nic.Resources())
	if err != nil {
		t.Fatal(err)
	}
	resp := h.Get(q, nic)
	if resp.Error() != nil {
		t.Fatal(resp.Error())
	}
	result := make([]*testtypes.TestOperational, 0)
	for _, e := range resp.Elements() {
		if item, ok := e.(*testtypes.TestOperational); ok {
			result = append(result, item)
		}
	}
	return result
}

func operationalService(t *testing.T, nic ifs.IVNic, name string, p *postgres.Postgres, cache bool) ifs.IServiceHandler {
	t.Helper()
	persist.Activate(name, 0, &testtypes.TestOperational{}, &testtypes.TestOperationalList{}, nic, p, nil, cache)
	h, ok := nic.Resources().Services().ServiceHandler(name, 0)
	if !ok {
		t.Fatal("ORM service " + name + " is missing")
	}
	return h
}

// Operational values live in the cache only; the database keeps them empty,
// and a query on them is answered from the cache or finds nothing.
func TestOperationalOrmService(t *testing.T) {
	nic := topo.VnicByVnetNum(2, 2)
	res := nic.Resources()
	cleanOperational(nic)
	defer cleanOperational(nic)
	db := openDBConection(res)
	defer db.Close()
	p := postgres.NewPostgres(db, res)
	h := operationalService(t, nic, "opcache", p, true)

	if resp := h.Post(object.New(nil, fullOperational("1")), nic); resp.Error() != nil {
		t.Fatal(resp.Error())
	}
	rows := readDb(t, p, res, "select * from TestOperational where OperationalId=1")
	if len(rows) != 1 {
		t.Fatalf("expected the record in the database, got %d", len(rows))
	}
	if rows[0].Name != "name-1" || rows[0].Info == nil || rows[0].Info.Value != "info-v" {
		t.Fatalf("plain fields missing in the database: %+v", rows[0])
	}
	if rows[0].Status != "" || rows[0].Load != 0 || rows[0].Live != nil || len(rows[0].Counters) != 0 || rows[0].Info.State != 0 {
		t.Fatalf("operational fields were written to the database: %+v", rows[0])
	}

	// An operational-only PATCH changes the cache, not the database.
	patch := &testtypes.TestOperational{OperationalId: "1", Status: "down"}
	if resp := h.Patch(object.New(nil, patch), nic); resp.Error() != nil {
		t.Fatal(resp.Error())
	}
	resp := h.Get(object.New(nil, &testtypes.TestOperational{OperationalId: "1"}), nic)
	if item, ok := resp.Element().(*testtypes.TestOperational); !ok || item.Status != "down" {
		t.Fatalf("the cache should hold status down, got %v", resp.Element())
	}
	if rows = readDb(t, p, res, "select * from TestOperational where OperationalId=1"); rows[0].Status != "" {
		t.Fatalf("the PATCH reached the database: %+v", rows[0])
	}

	// A query on an operational field is answered from the cache.
	if items := serviceQuery(t, nic, h, "select * from TestOperational where Status=down"); len(items) != 1 {
		t.Fatalf("expected the cache to answer status=down, got %d", len(items))
	}
	// Without a cache, the empty database value matches nothing.
	plain := operationalService(t, nic, "opnocache", p, false)
	if items := serviceQuery(t, nic, plain, "select * from TestOperational where Status=down"); len(items) != 0 {
		t.Fatalf("expected nothing without a cache, got %d", len(items))
	}

	// B1: a query that falls through to the database keeps the cached
	// operational values. The name is changed in the database only, so the
	// cache can't answer the query.
	if err := p.Write(ifs.PATCH, object.New(nil, &testtypes.TestOperational{OperationalId: "1", Name: "db-only"}), res); err != nil {
		t.Fatal(err)
	}
	items := serviceQuery(t, nic, h, "select * from TestOperational where Name=db-only")
	if len(items) != 1 || items[0].Status != "down" || items[0].Load != 42 || items[0].Info.State != 2 {
		t.Fatalf("the database read should carry the cached operational values, got %+v", items)
	}
	resp = h.Get(object.New(nil, &testtypes.TestOperational{OperationalId: "1"}), nic)
	if item, ok := resp.Element().(*testtypes.TestOperational); !ok || item.Status != "down" || item.Name != "db-only" {
		t.Fatalf("the cache lost its operational values, got %v", resp.Element())
	}
}
