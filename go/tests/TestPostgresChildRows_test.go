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
	"database/sql"
	"testing"

	"github.com/saichler/l8orm/go/orm/convert"
	"github.com/saichler/l8orm/go/orm/plugins/postgres"
	"github.com/saichler/l8orm/go/types/l8orms"
	"github.com/saichler/l8reflect/go/tests/utils"
	"github.com/saichler/l8srlz/go/serialize/object"
	. "github.com/saichler/l8test/go/infra/t_resources"
	"github.com/saichler/l8types/go/ifs"
	"github.com/saichler/l8types/go/testtypes"
	"google.golang.org/protobuf/proto"
)

// writeChildRowsRecords writes size records. Each one has TestProtoSub rows from
// three attributes (a single, a slice and a map), so one child table is shared
// by three attributes, and TestProtoSubSub rows below them.
func writeChildRowsRecords(t *testing.T, size int, res ifs.IResources) (*sql.DB, *postgres.Postgres) {
	db := openDBConection(res)
	clean(db)
	recs := make([]*testtypes.TestProto, size)
	for i := range recs {
		recs[i] = utils.CreateTestModelInstance(i)
	}
	p := postgres.NewPostgres(db, res)
	if err := p.Write(ifs.POST, object.New(nil, recs), res); err != nil {
		cleanup(db)
		t.Fatal("write:", err)
	}
	return db, p
}

// childRowsQuery runs a query on ReadRelational.
func childRowsQuery(t *testing.T, p *postgres.Postgres, text string, res ifs.IResources) (map[string]*testtypes.TestProto, *l8orms.L8OrmRData) {
	t.Helper()
	qr, err := object.NewQuery(text, res)
	if err != nil {
		t.Fatal(text, err)
	}
	query, err := qr.Query(res)
	if err != nil {
		t.Fatal(text, err)
	}
	data, _, err := p.ReadRelational(query)
	if err != nil {
		t.Fatal(text, err)
	}
	return childRowsByKey(t, text, convert.ConvertFrom(object.New(nil, data), nil, res)), data
}

func childRowsByKey(t *testing.T, text string, elems ifs.IElements) map[string]*testtypes.TestProto {
	t.Helper()
	if elems.Error() != nil {
		t.Fatal(text, elems.Error())
	}
	result := make(map[string]*testtypes.TestProto)
	for _, e := range elems.Elements() {
		if tp, ok := e.(*testtypes.TestProto); ok && tp != nil {
			if result[tp.MyString] != nil {
				t.Fatal(text, "duplicate record", tp.MyString)
			}
			result[tp.MyString] = tp
		}
	}
	return result
}

func rowCount(data *l8orms.L8OrmRData, tableName string) int {
	count := 0
	if data.Tables[tableName] == nil {
		return 0
	}
	for _, instanceRows := range data.Tables[tableName].InstanceRows {
		for _, attributeRows := range instanceRows.AttributeRows {
			count += len(attributeRows.Rows)
		}
	}
	return count
}

// expectSameRecords checks that got holds want records, each one the same as in
// the full read.
func expectSameRecords(t *testing.T, text string, got, all map[string]*testtypes.TestProto, want int) {
	t.Helper()
	if len(got) != want {
		t.Fatalf("%s: %d records, expected %d", text, len(got), want)
	}
	for key, rec := range got {
		if len(rec.MyModelSlice) == 0 || len(rec.MyString2ModelMap) == 0 || rec.MySingle == nil {
			t.Fatalf("%s: %s has no child rows", text, key)
		}
		if !proto.Equal(rec, all[key]) {
			t.Fatalf("%s: %s is not the same as in the full read:\n%v\n%v", text, key, rec, all[key])
		}
	}
}

// TestPostgresChildRows checks that a query with criteria on the root table
// returns the same records as a full read, but reads only their child rows.
func TestPostgresChildRows(t *testing.T) {
	const size = 60
	res, _ := CreateResources(25000, 1, ifs.Info_Level)
	db, p := writeChildRowsRecords(t, size, res)
	defer cleanup(db)

	// No criteria: every table is read in full.
	all, allData := childRowsQuery(t, p, "select * from testproto", res)
	expectSameRecords(t, "full read", all, all, size)
	subs, subSubs := rowCount(allData, "TestProtoSub"), rowCount(allData, "TestProtoSubSub")
	if subs != size*6 || subSubs == 0 {
		t.Fatalf("full read: %d and %d child rows", subs, subSubs)
	}

	for text, want := range map[string]int{
		"select * from testproto where mystring=string-53":                      1,
		"select * from testproto where mystring=string-5 or mystring=string-50": 2,
		"select * from testproto where myint32<10":                              10,
		"select * from testproto where mystring=string-*":                       size,
	} {
		got, data := childRowsQuery(t, p, text, res)
		expectSameRecords(t, text, got, all, want)
		if n := rowCount(data, "TestProtoSub"); n != want*6 {
			t.Fatalf("%s: %d TestProtoSub rows were read, expected %d", text, n, want*6)
		}
		n := rowCount(data, "TestProtoSubSub")
		if n == 0 || (want < size && n >= subSubs) || (want == size && n != subSubs) {
			t.Fatalf("%s: %d TestProtoSubSub rows were read of %d", text, n, subSubs)
		}
	}

	// No root rows: no child rows.
	text := "select * from testproto where mystring=nothing"
	got, data := childRowsQuery(t, p, text, res)
	if len(got) != 0 || rowCount(data, "TestProtoSub") != 0 || rowCount(data, "TestProtoSubSub") != 0 {
		t.Fatalf("%s: %d records, %d child rows", text, len(got), rowCount(data, "TestProtoSub"))
	}
}

// TestPostgresChildRowsPaged checks the child rows of paged reads, with and
// without criteria.
func TestPostgresChildRowsPaged(t *testing.T) {
	const size = 60
	res, _ := CreateResources(25000, 1, ifs.Info_Level)
	db, p := writeChildRowsRecords(t, size, res)
	defer cleanup(db)
	all, _ := childRowsQuery(t, p, "select * from testproto", res)

	for text, first := range map[string]int32{
		"select * from testproto sort-by myint32 limit 10 page 2":                  20,
		"select * from testproto where myint32>29 sort-by myint32 limit 10 page 1": 40,
	} {
		qr, err := object.NewQuery(text, res)
		if err != nil {
			t.Fatal(text, err)
		}
		query, _ := qr.Query(res)
		elems := p.Read(query, res)
		expectSameRecords(t, text, childRowsByKey(t, text, elems), all, 10)
		for i, e := range elems.Elements() {
			if n := e.(*testtypes.TestProto).MyInt32; n != first+int32(i) {
				t.Fatalf("%s: record %d is %d, expected %d", text, i, n, first+int32(i))
			}
		}
	}
}

// TestPostgresChildRowsManyParents checks a read with more parents than one
// query selects by (the TestProtoSub rows), and more than are looked up by key
// (the TestProtoSubSub rows).
func TestPostgresChildRowsManyParents(t *testing.T) {
	const size, want = 1000, 900
	res, _ := CreateResources(25000, 1, ifs.Info_Level)
	db, p := writeChildRowsRecords(t, size, res)
	defer cleanup(db)
	all, _ := childRowsQuery(t, p, "select * from testproto", res)

	text := "select * from testproto where myint32<900"
	got, data := childRowsQuery(t, p, text, res)
	expectSameRecords(t, text, got, all, want)
	if n := rowCount(data, "TestProtoSub"); n != want*6 {
		t.Fatalf("%s: %d TestProtoSub rows were read, expected %d", text, n, want*6)
	}
}
