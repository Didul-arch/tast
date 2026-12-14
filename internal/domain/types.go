package domain

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"time"

	"tast/internal/consts"
)

// Date is a calendar day with no time or zone: "2006-01-02" in JSON, date in Postgres.
type Date struct{ time.Time }

func ParseDate(s string) (Date, error) {
	t, err := time.Parse(consts.DateLayout, s)
	if err != nil {
		return Date{}, fmt.Errorf("%w: date must be YYYY-MM-DD", consts.ErrInvalidInput)
	}
	return Date{t}, nil
}

func DateOf(t time.Time) Date {
	return Date{time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)}
}

func (d Date) String() string { return d.Format(consts.DateLayout) }

// DaysUntil counts whole days from d to other (negative when other is earlier).
func (d Date) DaysUntil(other Date) int {
	return int(other.Sub(d.Time).Hours() / consts.HoursInDay)
}

func (d Date) MarshalJSON() ([]byte, error) { return json.Marshal(d.String()) }

func (d *Date) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	p, err := ParseDate(s)
	if err != nil {
		return err
	}
	*d = p
	return nil
}

func (d *Date) Scan(src any) error {
	t, ok := src.(time.Time)
	if !ok {
		return fmt.Errorf("date: cannot scan %T", src)
	}
	*d = DateOf(t)
	return nil
}

func (d Date) Value() (driver.Value, error) { return d.Time, nil }

// Optional is a PATCH field: Set reports whether the key was sent; a nil Value means "clear it".
type Optional[T any] struct {
	Set   bool
	Value *T
}

func (o *Optional[T]) UnmarshalJSON(b []byte) error {
	o.Set = true
	if string(b) == "null" {
		o.Value = nil
		return nil
	}
	var v T
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	o.Value = &v
	return nil
}
