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
	"github.com/saichler/l8srlz/go/serialize/object"
	"github.com/saichler/l8types/go/ifs"
	"github.com/saichler/l8types/go/testtypes"
)

// A list whose element type has a primary key is stored with the element's key
// as its row key, not its position; it still reads back whole.
func TestKeyedListRoundTrip(t *testing.T) {
	res := topo.VnicByVnetNum(2, 2).Resources()
	res.Introspector().Inspect(&testtypes.TestOperational{})
	item := &testtypes.TestOperational{OperationalId: "kl", Name: "n",
		Items: []*testtypes.TestOperationalSub{{SubId: "a", Value: "a-v"}, {SubId: "b", Value: "b-v"}}}

	data := relationalData(t, ifs.POST, item, res)
	for _, row := range rowsOf(data, "TestOperationalSub", "Items") {
		if row.RecKey == "Items[0]" || row.RecKey == "Items[1]" {
			t.Fatalf("a keyed element should be stored by its key, got %s", row.RecKey)
		}
	}

	resp := convert.ConvertFrom(object.New(nil, data), nil, res)
	if resp.Error() != nil {
		t.Fatal(resp.Error())
	}
	read, ok := resp.Element().(*testtypes.TestOperational)
	if !ok || len(read.Items) != 2 {
		t.Fatalf("expected the record with 2 items, got %v", resp.Element())
	}
	values := map[string]string{}
	for _, sub := range read.Items {
		if sub == nil {
			t.Fatal("a list element was not placed")
		}
		values[sub.SubId] = sub.Value
	}
	if values["a"] != "a-v" || values["b"] != "b-v" {
		t.Fatalf("the list did not read back: %v", read.Items)
	}
}
