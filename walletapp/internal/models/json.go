package models

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
)

// JSON is a minimal jsonb column type, used instead of pulling in
// gorm.io/datatypes (whose own test suite drags in mysql/sqlserver/sqlite
// drivers we don't need).
type JSON json.RawMessage

// Scan implements sql.Scanner.
func (j *JSON) Scan(value interface{}) error {
	if value == nil {
		*j = nil
		return nil
	}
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

// Value implements driver.Valuer.
func (j JSON) Value() (driver.Value, error) {
	if len(j) == 0 {
		return nil, nil
	}
	return []byte(j), nil
}

// GormDataType tells GORM to use the jsonb column type for this field.
func (JSON) GormDataType() string {
	return "jsonb"
}
