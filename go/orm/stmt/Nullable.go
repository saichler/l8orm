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
	"fmt"
	"reflect"
	"strconv"
)

// nullable scans one column into a new value of its field's type. A NULL
// column (an operational field, which the ORM never writes, or a column
// added after the row) leaves the value unset: the row gets no column value
// for it, so the field keeps its zero value.
type nullable struct {
	dest reflect.Value // pointer to the field's type
	null bool
}

func newNullable(typ reflect.Type) *nullable {
	return &nullable{dest: reflect.New(typ)}
}

// Scan implements sql.Scanner.
func (this *nullable) Scan(src interface{}) error {
	this.null = src == nil
	if this.null {
		return nil
	}
	return assign(this.dest.Elem(), src)
}

// Value returns the scanned value.
func (this *nullable) Value() interface{} {
	return this.dest.Elem().Interface()
}

// assign converts a driver value (int64, float64, bool, []byte, string or
// time.Time) to the field's type.
func assign(dest reflect.Value, src interface{}) error {
	if b, ok := src.([]byte); ok {
		src = string(b)
	}
	s, isString := src.(string)
	switch dest.Kind() {
	case reflect.String:
		if isString {
			dest.SetString(s)
		} else {
			dest.SetString(fmt.Sprint(src))
		}
		return nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		switch v := src.(type) {
		case int64:
			dest.SetInt(v)
			return nil
		case float64:
			dest.SetInt(int64(v))
			return nil
		case bool:
			if v {
				dest.SetInt(1)
			} else {
				dest.SetInt(0)
			}
			return nil
		case string:
			n, err := strconv.ParseInt(v, 10, dest.Type().Bits())
			if err != nil {
				return err
			}
			dest.SetInt(n)
			return nil
		}
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		switch v := src.(type) {
		case int64:
			dest.SetUint(uint64(v))
			return nil
		case float64:
			dest.SetUint(uint64(v))
			return nil
		case string:
			n, err := strconv.ParseUint(v, 10, dest.Type().Bits())
			if err != nil {
				return err
			}
			dest.SetUint(n)
			return nil
		}
	case reflect.Float32, reflect.Float64:
		switch v := src.(type) {
		case float64:
			dest.SetFloat(v)
			return nil
		case int64:
			dest.SetFloat(float64(v))
			return nil
		case string:
			n, err := strconv.ParseFloat(v, dest.Type().Bits())
			if err != nil {
				return err
			}
			dest.SetFloat(n)
			return nil
		}
	case reflect.Bool:
		switch v := src.(type) {
		case bool:
			dest.SetBool(v)
			return nil
		case int64:
			dest.SetBool(v != 0)
			return nil
		case string:
			b, err := strconv.ParseBool(v)
			if err != nil {
				return err
			}
			dest.SetBool(b)
			return nil
		}
	}
	sv := reflect.ValueOf(src)
	if sv.Type().AssignableTo(dest.Type()) {
		dest.Set(sv)
		return nil
	}
	if sv.Type().ConvertibleTo(dest.Type()) {
		dest.Set(sv.Convert(dest.Type()))
		return nil
	}
	return fmt.Errorf("cannot scan %T into %s", src, dest.Type())
}
