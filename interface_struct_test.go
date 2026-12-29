package gocsv

import (
	"encoding/csv"
	"strings"
	"testing"
)

type interfaceStructValue struct {
	Name string `json:"name"`
}

func TestMarshalInterfaceStruct(t *testing.T) {
	type row struct {
		ID    int         `csv:"id"`
		Value interface{} `csv:"value"`
	}
	for _, tc := range []struct {
		name  string
		value interface{}
	}{
		{name: "value", value: interfaceStructValue{Name: "alice"}},
		{name: "pointer", value: &interfaceStructValue{Name: "alice"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := MarshalString([]row{{ID: 1, Value: tc.value}})
			if err != nil {
				t.Fatal(err)
			}
			records, err := csv.NewReader(strings.NewReader(got)).ReadAll()
			if err != nil {
				t.Fatal(err)
			}
			if len(records) != 2 || len(records[1]) != 2 || records[1][0] != "1" || records[1][1] != `{"name":"alice"}` {
				t.Fatalf("MarshalString() records = %#v, want ID 1 and one JSON struct value", records)
			}
		})
	}
}
