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
package postgres

import (
	"database/sql"
	"errors"

	"github.com/saichler/l8orm/go/orm/common"
	"github.com/saichler/l8orm/go/orm/convert"
	"github.com/saichler/l8orm/go/orm/stmt"
	"github.com/saichler/l8orm/go/types/l8orms"
	"github.com/saichler/l8types/go/ifs"
	"github.com/saichler/l8types/go/types/l8reflect"
)

const (
	// parentKeysPerQuery is how many parent keys one child table query selects by.
	parentKeysPerQuery = 500
	// maxParentKeys is how many parent keys are looked up by key. Above it, the
	// child table is read once and filtered, instead of running many queries.
	maxParentKeys = 5000
)

// childTypesOf returns, for each type in the query's hierarchy, the types of its
// child tables. The second value is false if the child rows cannot be read by
// their parents' keys: an aggregate query; a query of specific properties, which
// may not read a table whose keys are needed; or a root type that is nested in
// itself, whose nested rows the criteria also apply to.
func childTypesOf(query ifs.IQuery) (map[string]map[string]bool, bool) {
	if len(query.Aggregates()) > 0 || len(query.Properties()) > 0 {
		return nil, false
	}
	children := make(map[string]map[string]bool)
	addChildTypes(query.RootType(), children, make(map[*l8reflect.L8Node]bool))
	for _, types := range children {
		if types[query.RootType().TypeName] {
			return nil, false
		}
	}
	return children, true
}

// addChildTypes adds the child types of the node and of the nodes below it. A
// type can be used by several attributes, so its children are the union of the
// children of all its nodes.
func addChildTypes(node *l8reflect.L8Node, children map[string]map[string]bool, visited map[*l8reflect.L8Node]bool) {
	if node == nil || visited[node] {
		return
	}
	visited[node] = true
	for _, attr := range node.Attributes {
		if !attr.IsStruct || common.IsTimeSeriesType(attr.TypeName) {
			continue
		}
		if children[node.TypeName] == nil {
			children[node.TypeName] = make(map[string]bool)
		}
		children[node.TypeName][attr.TypeName] = true
		addChildTypes(attr, children, visited)
	}
}

// readChildRows adds the child rows of the root rows already in data, level by
// level: the rows of each level are selected by the full keys of the rows of the
// level above, and it stops at a level without rows. A type used by several
// attributes, or at several levels, has a single table, so each of its parent
// keys is read only once.
func (this *Postgres) readChildRows(tx *sql.Tx, data *l8orms.L8OrmRData, query ifs.IQuery,
	children map[string]map[string]bool) error {
	rootType := query.RootType().TypeName
	parents := map[string][]string{rootType: rootKeys(data.Tables[rootType])}
	done := make(map[string]map[string]bool) // child type -> parent keys already read
	for len(parents) > 0 {
		wanted := make(map[string][]string)
		for parentType, keys := range parents {
			for childType := range children[parentType] {
				if data.Tables[childType] == nil {
					continue
				}
				if done[childType] == nil {
					done[childType] = make(map[string]bool)
				}
				for _, key := range keys {
					if !done[childType][key] {
						done[childType][key] = true
						wanted[childType] = append(wanted[childType], key)
					}
				}
			}
		}
		parents = make(map[string][]string)
		for childType, keys := range wanted {
			table := data.Tables[childType]
			rows, err := this.readRowsByParentKeys(tx, childType, table, query, keys)
			if err != nil {
				return err
			}
			for _, row := range rows {
				this.addRowToTable(table, row)
				parents[childType] = append(parents[childType], convert.KeyForRow(row))
			}
		}
	}
	return nil
}

// rootKeys returns the full keys of the root rows that were read. A row with a
// ParentKey is not a root row: its type is also used inside another root type.
func rootKeys(table *l8orms.L8OrmTable) []string {
	keys := make([]string, 0)
	if table == nil || table.InstanceRows[""] == nil {
		return keys
	}
	for _, attributeRows := range table.InstanceRows[""].AttributeRows {
		for _, row := range attributeRows.Rows {
			keys = append(keys, convert.KeyForRow(row))
		}
	}
	return keys
}

// readRowsByParentKeys reads the rows of a child table that belong to the parents.
func (this *Postgres) readRowsByParentKeys(tx *sql.Tx, typeName string, table *l8orms.L8OrmTable,
	query ifs.IQuery, parentKeys []string) ([]*l8orms.L8OrmRow, error) {
	node, ok := this.res.Introspector().NodeByTypeName(typeName)
	if !ok {
		return nil, errors.New("table not found " + typeName)
	}
	statement := stmt.NewStatement(node, table.Columns, query, this.res.Registry())
	statement.SetSecurity(this.res.Security())
	if len(parentKeys) > maxParentKeys {
		return this.readAndFilterByParentKeys(tx, statement, parentKeys)
	}
	result := make([]*l8orms.L8OrmRow, 0)
	for start := 0; start < len(parentKeys); start += parentKeysPerQuery {
		end := start + parentKeysPerQuery
		if end > len(parentKeys) {
			end = len(parentKeys)
		}
		rows, err := tx.Query(statement.Query2SqlByParentKeys(typeName, parentKeys[start:end]))
		if err != nil {
			return nil, err
		}
		dataRows, err := this.readRows(rows, statement)
		if err != nil {
			rows.Close()
			return nil, err
		}
		result = append(result, dataRows...)
	}
	return result, nil
}

// readAndFilterByParentKeys reads a whole child table and returns the rows that
// belong to the parents.
func (this *Postgres) readAndFilterByParentKeys(tx *sql.Tx, statement *stmt.Statement,
	parentKeys []string) ([]*l8orms.L8OrmRow, error) {
	result := make([]*l8orms.L8OrmRow, 0)
	st, err := statement.SelectStatement(tx)
	if err != nil || st == nil {
		return result, err
	}
	wanted := make(map[string]bool, len(parentKeys))
	for _, key := range parentKeys {
		wanted[key] = true
	}
	rows, err := st.Query()
	if err != nil {
		return nil, err
	}
	dataRows, err := this.readRows(rows, statement)
	if err != nil {
		rows.Close()
		return nil, err
	}
	for _, row := range dataRows {
		if wanted[row.ParentKey] {
			result = append(result, row)
		}
	}
	return result, nil
}
