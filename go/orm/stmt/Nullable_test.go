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

package stmt

import (
	"reflect"
	"testing"
)

type testEnum int32

func TestNullableScan(t *testing.T) {
	cases := []struct {
		typ  reflect.Type
		src  interface{}
		want interface{}
	}{
		{reflect.TypeOf(""), []byte("abc"), "abc"},
		{reflect.TypeOf(""), "abc", "abc"},
		{reflect.TypeOf(int32(0)), int64(7), int32(7)},
		{reflect.TypeOf(int64(0)), []byte("-9"), int64(-9)},
		{reflect.TypeOf(testEnum(0)), int64(3), testEnum(3)},
		{reflect.TypeOf(uint64(0)), []byte("18446744073709551615"), uint64(18446744073709551615)},
		{reflect.TypeOf(uint32(0)), int64(5), uint32(5)},
		{reflect.TypeOf(float64(0)), float64(1.5), float64(1.5)},
		{reflect.TypeOf(float32(0)), []byte("2.5"), float32(2.5)},
		{reflect.TypeOf(false), true, true},
		{reflect.TypeOf(false), []byte("true"), true},
	}
	for _, c := range cases {
		n := newNullable(c.typ)
		if err := n.Scan(c.src); err != nil {
			t.Fatalf("scan %v into %s: %v", c.src, c.typ, err)
		}
		if n.null || !reflect.DeepEqual(n.Value(), c.want) {
			t.Fatalf("scan %v into %s: got %v (null=%v), want %v", c.src, c.typ, n.Value(), n.null, c.want)
		}
	}
	for _, typ := range []reflect.Type{reflect.TypeOf(""), reflect.TypeOf(int32(0)), reflect.TypeOf(int64(0))} {
		n := newNullable(typ)
		if err := n.Scan(nil); err != nil || !n.null {
			t.Fatalf("NULL into %s: err=%v null=%v", typ, err, n.null)
		}
		if !reflect.ValueOf(n.Value()).IsZero() {
			t.Fatalf("NULL into %s: got %v, want the zero value", typ, n.Value())
		}
	}
	if err := newNullable(reflect.TypeOf(int32(0))).Scan([]byte("x")); err == nil {
		t.Fatal("a non-number into int32 must fail")
	}
}
