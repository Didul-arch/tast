package domain

import (
	"encoding/json"
	"testing"
)

func TestOptionalAndDate(t *testing.T) {
	var p struct {
		Due  Optional[Date]   `json:"due"`
		Who  Optional[string] `json:"who"`
		Skip Optional[string] `json:"skip"`
	}
	if err := json.Unmarshal([]byte(`{"due":"2027-01-31","who":null}`), &p); err != nil {
		t.Fatal(err)
	}
	if !p.Due.Set || p.Due.Value == nil || p.Due.Value.String() != "2027-01-31" {
		t.Fatalf("due: %+v", p.Due)
	}
	if !p.Who.Set || p.Who.Value != nil {
		t.Fatalf("explicit null must be Set with nil Value: %+v", p.Who)
	}
	if p.Skip.Set {
		t.Fatal("missing key must not be Set")
	}
	if err := json.Unmarshal([]byte(`{"due":"31-01-2027"}`), &p); err == nil {
		t.Fatal("bad date must fail")
	}
	a, _ := ParseDate("2027-01-01")
	b, _ := ParseDate("2027-01-08")
	if a.DaysUntil(b) != 7 || b.DaysUntil(a) != -7 {
		t.Fatal("DaysUntil")
	}
}
