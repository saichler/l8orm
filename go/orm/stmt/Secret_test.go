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
	"errors"
	"strings"
	"testing"

	"github.com/saichler/l8orm/go/types/l8orms"
	"github.com/saichler/l8reflect/go/reflect/introspecting"
	"github.com/saichler/l8srlz/go/serialize/object"
	"github.com/saichler/l8types/go/ifs"
	"github.com/saichler/l8types/go/testtypes"
	"github.com/saichler/l8utils/go/utils/registry"
)

// fakeSecurity encrypts by adding a prefix, so a test can see what was stored.
type fakeSecurity struct {
	ifs.ISecurityProvider
}

func (fakeSecurity) Encrypt(data []byte) (string, error) {
	return "enc:" + string(data), nil
}

func (fakeSecurity) Decrypt(data string) ([]byte, error) {
	if !strings.HasPrefix(data, "enc:") {
		return nil, errors.New("not encrypted")
	}
	return []byte(data[4:]), nil
}

// secretStatement returns a statement for TestSecret and a row with name and password.
func secretStatement(t *testing.T, password string) (*Statement, *l8orms.L8OrmRow) {
	reg := registry.NewRegistry()
	node, err := introspecting.NewIntrospect(reg).Inspect(&testtypes.TestSecret{})
	if err != nil {
		t.Fatal(err)
	}
	columns := map[string]int32{"SecretId": 0, "Name": 1, "Password": 2}
	st := NewStatement(node, columns, nil, reg)
	st.fields, st.values = fieldsOf(node)
	row := &l8orms.L8OrmRow{ParentKey: "", RecKey: "1", ColumnValues: map[int32][]byte{}}
	for name, value := range map[string]string{"SecretId": "1", "Name": "n", "Password": password} {
		obj := object.NewEncode()
		obj.Add(value)
		row.ColumnValues[columns[name]] = obj.Data()
	}
	return st, row
}

func TestSecretColumnIsEncrypted(t *testing.T) {
	st, row := secretStatement(t, "p")
	st.SetSecurity(fakeSecurity{})
	for _, action := range []ifs.Action{ifs.POST, ifs.PATCH} {
		args, err := st.RowValues(action, row)
		if err != nil {
			t.Fatal(err)
		}
		if args[st.values["Password"]-1] != "enc:p" {
			t.Fatalf("password stored as %v", args[st.values["Password"]-1])
		}
		if args[st.values["Name"]-1] != "n" {
			t.Fatalf("name stored as %v", args[st.values["Name"]-1])
		}
	}
}

func TestSecretColumnEmptyStaysEmpty(t *testing.T) {
	st, row := secretStatement(t, "")
	st.SetSecurity(fakeSecurity{})
	args, err := st.RowValues(ifs.POST, row)
	if err != nil {
		t.Fatal(err)
	}
	if args[st.values["Password"]-1] != "" {
		t.Fatalf("an empty secret is stored as %v", args[st.values["Password"]-1])
	}
}

func TestSecretColumnWithoutSecurity(t *testing.T) {
	st, row := secretStatement(t, "p")
	if _, err := st.RowValues(ifs.POST, row); err == nil {
		t.Fatal("a secret must not be written without a security provider")
	}
	if _, err := st.decrypt("Password", "enc:p"); err == nil {
		t.Fatal("a secret must not be read without a security provider")
	}
}

func TestSecretColumnDecrypt(t *testing.T) {
	st, _ := secretStatement(t, "p")
	st.SetSecurity(fakeSecurity{})
	if v, err := st.decrypt("Password", "enc:p"); err != nil || v != "p" {
		t.Fatalf("decrypt: %v %v", v, err)
	}
	if v, err := st.decrypt("Password", ""); err != nil || v != "" {
		t.Fatalf("an empty secret: %v %v", v, err)
	}
	if _, err := st.decrypt("Password", "plain"); err == nil || !strings.Contains(err.Error(), "cannot decrypt Password of TestSecret") {
		t.Fatalf("a value that is not encrypted must fail: %v", err)
	}
	if !st.isSecret("Password") || st.isSecret("Name") {
		t.Fatal("isSecret")
	}
}
