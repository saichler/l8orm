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
	"fmt"
	"testing"

	"github.com/saichler/l8orm/go/orm/plugins/postgres"
	"github.com/saichler/l8ql/go/gsql/interpreter"
	"github.com/saichler/l8srlz/go/serialize/object"
	"github.com/saichler/l8types/go/ifs"
	"github.com/saichler/l8types/go/testtypes"
)

// secretDB opens the test database with the postgres credentials of the
// security configuration.
func secretDB(t *testing.T, res ifs.IResources) *sql.DB {
	t.Helper()
	dbName, user, pass, port, err := res.Security().Credential("postgres", "admin", res)
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("postgres", fmt.Sprintf("host=127.0.0.1 port=%s user=%s password=%s dbname=%s sslmode=disable",
		port, user, pass, dbName))
	if err != nil {
		t.Fatal(err)
	}
	return db
}

// A secret field is stored encrypted, and read back in clear text.
func TestSecretPostgres(t *testing.T) {
	nic := topo.VnicByVnetNum(1, 1)
	res := nic.Resources()
	db := secretDB(t, res)
	defer db.Close()
	db.Exec("drop table if exists testsecret;")
	db.Exec("drop table if exists testsecretsub;")
	defer db.Exec("drop table if exists testsecret;")
	defer db.Exec("drop table if exists testsecretsub;")

	item := &testtypes.TestSecret{SecretId: "1", Name: "n", Password: "p",
		Info: &testtypes.TestSecretSub{SubId: "i", Value: "v", Token: "t"}}
	p := postgres.NewPostgres(db, res)
	if err := p.Write(ifs.POST, object.New(nil, item), res); err != nil {
		t.Fatal(err)
	}

	stored := func(query string) string {
		t.Helper()
		var value string
		if err := db.QueryRow(query).Scan(&value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	for _, c := range []struct{ query, clear string }{
		{"select Password from TestSecret", "p"},
		{"select Token from TestSecretSub", "t"},
	} {
		value := stored(c.query)
		if value == "" || value == c.clear {
			t.Fatalf("%s: the secret is stored in clear text: %q", c.query, value)
		}
		plain, err := res.Security().Decrypt(value)
		if err != nil || string(plain) != c.clear {
			t.Fatalf("%s: the stored value does not decrypt to the secret: %q %v", c.query, plain, err)
		}
	}
	if stored("select Name from TestSecret") != "n" {
		t.Fatal("a plain field must be stored as is")
	}

	q, err := interpreter.NewQuery("select * from TestSecret", res)
	if err != nil {
		t.Fatal(err)
	}
	resp := p.Read(q, res)
	if resp.Error() != nil {
		t.Fatal(resp.Error())
	}
	got, ok := resp.Element().(*testtypes.TestSecret)
	if !ok || got.Password != "p" || got.Info == nil || got.Info.Token != "t" || got.Name != "n" {
		t.Fatalf("the secrets must be read back in clear text: %v", resp.Element())
	}
}
