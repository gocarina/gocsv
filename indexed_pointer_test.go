package gocsv

import (
	"reflect"
	"testing"
)

func TestIndexedSliceOfStructPointers(t *testing.T) {
	type item struct {
		Name string `csv:"name"`
		Qty  int    `csv:"qty"`
	}
	type order struct {
		Items []*item  `csv:"item" csv[]:"2"`
		Fixed [1]*item `csv:"fixed" csv[]:"1"`
	}

	rows := []order{{
		Items: []*item{{Name: "apple", Qty: 1}, {Name: "pear", Qty: 2}},
		Fixed: [1]*item{{Name: "fig", Qty: 3}},
	}}
	want := "item[0].name,item[0].qty,item[1].name,item[1].qty,fixed[0].name,fixed[0].qty\n" +
		"apple,1,pear,2,fig,3\n"

	got, err := MarshalString(rows)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}

	var decoded []order
	if err := UnmarshalString(want, &decoded); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(decoded, rows) {
		t.Fatalf("got %+v, want %+v", decoded, rows)
	}

	// nil and missing elements are written as empty cells
	got, err = MarshalString([]order{{Items: []*item{nil}}})
	if err != nil {
		t.Fatal(err)
	}
	if want := "item[0].name,item[0].qty,item[1].name,item[1].qty,fixed[0].name,fixed[0].qty\n,,,,,\n"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
