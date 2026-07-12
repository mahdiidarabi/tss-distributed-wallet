package models

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
)

// JSON is our own tiny stand-in for a "jsonb" database column. We wrote
// this instead of using the existing gorm.io/datatypes.JSON type because
// that package's own test suite pulls in mysql/sqlserver/sqlite drivers we
// don't need, which caused build problems in this project's environment.
//
// Under the hood it's just raw JSON bytes (json.RawMessage is itself just
// a []byte with JSON-aware (Un)MarshalJSON methods already defined by the
// standard library — we're reusing that, not reinventing it).
type JSON json.RawMessage

// Scan and Value below are how a Go type tells database/sql (the standard
// library's database package, which GORM is built on top of) how to read
// and write itself as a database column. You will not find any code in
// this project that calls Scan or Value directly — database/sql calls
// them automatically:
//   - Scan, whenever a row containing a JSON column is read out of the
//     database, so it can convert whatever raw form the SQL driver handed
//     back into our JSON type.
//   - Value, whenever a JSON column is about to be written to the
//     database, so it can convert our JSON type into a form the SQL
//     driver understands.
//
// This "the standard library calls a method it never explicitly names"
// pattern works because Go interfaces are implemented implicitly: any
// type with a matching Scan(any) error method automatically satisfies
// sql.Scanner, and any type with a matching Value() (driver.Value, error)
// method automatically satisfies driver.Valuer. There's no "implements"
// keyword to search for — the method signature alone is what makes it work.

// Scan implements sql.Scanner (see the comment above this section).
func (j *JSON) Scan(value any) error {
	if value == nil {
		*j = nil
		return nil
	}
	// value's concrete type depends on the SQL driver and column type, so
	// we have to check for the specific types we know how to handle. This
	// is a Go "type switch": value.(type) asks "what concrete type is
	// actually stored in this any right now?", and each case below runs
	// only if it matches.
	switch v := value.(type) {
	case []byte:
		*j = append((*j)[0:0], v...)
	case string:
		*j = JSON(v)
	default:
		return fmt.Errorf("unsupported type for models.JSON: %T", value)
	}
	return nil
}

// Value implements driver.Valuer (see the comment above this section).
func (j JSON) Value() (driver.Value, error) {
	if len(j) == 0 {
		return nil, nil
	}
	return []byte(j), nil
}

// GormDataType tells GORM which SQL column type to use for this Go type
// when it creates or migrates a table (see internal/db/db.go's
// AutoMigrate). Like Scan/Value above, GORM calls this automatically —
// it looks for a GormDataType() string method on every field's type.
func (JSON) GormDataType() string {
	return "jsonb"
}
