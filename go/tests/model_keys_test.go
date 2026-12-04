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

	"github.com/saichler/l8orm/go/orm/persist"
	"github.com/saichler/l8orm/go/orm/plugins/postgres"
	"github.com/saichler/l8srlz/go/serialize/object"
	"github.com/saichler/l8types/go/ifs"
	"github.com/saichler/l8types/go/testtypes"
)

func cleanDecorated(nic ifs.IVNic) {
	db := openDBConection(nic.Resources())
	defer db.Close()
	db.Exec("drop table if exists testdecorated;")
	db.Exec("drop table if exists testdecoratedsub;")
}

func decoratedCount(t *testing.T, nic ifs.IVNic, h ifs.IServiceHandler, query string) int {
	t.Helper()
	q, err := object.NewQuery(query, nic.Resources())
	if err != nil {
		t.Fatal(err)
	}
	resp := h.Get(q, nic)
	if resp.Error() != nil {
		t.Fatal(resp.Error())
	}
	count := 0
	for _, e := range resp.Elements() {
		if e != nil {
			count++
		}
	}
	return count
}

// The ORM service with no SLA key keys its rows by the model's key.
func TestOrmModelKeys(t *testing.T) {
	nic := topo.VnicByVnetNum(2, 2)
	cleanDecorated(nic)
	defer cleanDecorated(nic)

	db := openDBConection(nic.Resources())
	defer db.Close()
	serviceName := "ormkeys"
	persist.Activate(serviceName, 0, &testtypes.TestDecorated{}, &testtypes.TestDecoratedList{},
		nic, postgres.NewPostgres(db, nic.Resources()), nil, false)
	h, ok := nic.Resources().Services().ServiceHandler(serviceName, 0)
	if !ok {
		t.Fatal("ORM service is missing")
	}

	// The same id in two regions is two rows: the key is DecoratedId + Region.
	for _, region := range []string{"west", "east"} {
		item := &testtypes.TestDecorated{DecoratedId: "d1", Region: region, Name: "n-" + region,
			Labels: map[string]string{"r": region}}
		if resp := h.Post(object.New(nil, item), nic); resp.Error() != nil {
			t.Fatal(resp.Error())
		}
	}
	if n := decoratedCount(t, nic, h, "select * from TestDecorated"); n != 2 {
		t.Fatalf("expected 2 rows, got %d", n)
	}

	// Read by the key.
	resp := h.Get(object.New(nil, &testtypes.TestDecorated{DecoratedId: "d1", Region: "east"}), nic)
	if resp.Error() != nil {
		t.Fatal(resp.Error())
	}
	item, ok := resp.Element().(*testtypes.TestDecorated)
	if !ok || item.Name != "n-east" || item.Labels["r"] != "east" {
		t.Fatalf("expected the east row, got %v", resp.Element())
	}

	// Delete by the key removes only that row.
	if resp = h.Delete(object.New(nil, &testtypes.TestDecorated{DecoratedId: "d1", Region: "west"}), nic); resp.Error() != nil {
		t.Fatal(resp.Error())
	}
	if n := decoratedCount(t, nic, h, "select * from TestDecorated"); n != 1 {
		t.Fatalf("expected 1 row after the delete, got %d", n)
	}
	if n := decoratedCount(t, nic, h, "select * from TestDecorated where Region=east"); n != 1 {
		t.Fatalf("expected the east row to remain, got %d", n)
	}
}
