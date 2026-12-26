package gocsv

import (
	"reflect"
	"testing"
)

type mapFieldRow struct {
	Name   string         `csv:"name"`
	Labels map[string]int `csv:"labels"`
}

func TestMapFieldMarshalUnmarshalRoundTrip(t *testing.T) {
	rows := []mapFieldRow{
		{Name: "a", Labels: map[string]int{"x": 1, "y": 2}},
		{Name: "b", Labels: map[string]int{}},
		{Name: "c", Labels: nil},
	}

	out, err := MarshalString(rows)
	if err != nil {
		t.Fatal(err)
	}
	want := "name,labels\na,\"{\"\"x\"\":1,\"\"y\"\":2}\"\nb,{}\nc,null\n"
	if out != want {
		t.Fatalf("MarshalString() = %q, want %q", out, want)
	}

	var got []mapFieldRow
	if err := UnmarshalString(out, &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, rows) {
		t.Fatalf("round trip = %#v, want %#v", got, rows)
	}
}

func TestMapFieldUnmarshalEmptyCell(t *testing.T) {
	var got []mapFieldRow
	if err := UnmarshalString("name,labels\na,\n", &got); err != nil {
		t.Fatal(err)
	}
	want := []mapFieldRow{{Name: "a"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("UnmarshalString() = %#v, want %#v", got, want)
	}
}

type namedLabels map[string]int

func TestNamedMapFieldRoundTrip(t *testing.T) {
	type row struct {
		Labels namedLabels     `csv:"labels"`
		Scores *map[int]string `csv:"scores"`
	}
	scores := map[int]string{1: "a"}
	rows := []row{{Labels: namedLabels{"x": 1}, Scores: &scores}}

	out, err := MarshalString(rows)
	if err != nil {
		t.Fatal(err)
	}
	var got []row
	if err := UnmarshalString(out, &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, rows) {
		t.Fatalf("round trip via %q = %#v, want %#v", out, got, rows)
	}
}
