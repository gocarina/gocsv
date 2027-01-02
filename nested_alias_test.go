package gocsv_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/gocarina/gocsv"
)

func TestUnmarshalNestedParentAlias(t *testing.T) {
	type child struct {
		Value string `csv:"value"`
	}
	type row struct {
		Child child `csv:"primary,legacy"`
	}
	var rows []row
	err := gocsv.UnmarshalString("legacy.value\nkept\n", &rows)
	if err != nil || len(rows) != 1 || rows[0].Child.Value != "kept" {
		t.Fatalf("UnmarshalString: rows=%+v, err=%v; want Child.Value=kept", rows, err)
	}
}

func TestNestedAliasCombinations(t *testing.T) {
	type child struct {
		Value string `csv:"value,old_value"`
	}
	type row struct {
		Child child `csv:"primary,legacy,old"`
	}
	type pointerRow struct {
		Child *child `csv:"primary,legacy,old"`
	}
	type middle struct {
		Child *child `csv:"child,old_child"`
	}
	type deepRow struct {
		Middle *middle `csv:"primary,legacy,old"`
	}
	for _, tc := range []struct {
		name    string
		want    interface{}
		middles []string
		first   string
	}{
		{"value", []row{{Child: child{Value: "kept"}}}, []string{""}, "primary.value"},
		{"pointer", []pointerRow{{Child: &child{Value: "kept"}}}, []string{""}, "primary.value"},
		{"deep pointers", []deepRow{{Middle: &middle{Child: &child{Value: "kept"}}}}, []string{"child.", "old_child."}, "primary.child.value"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, parent := range []string{"primary", "legacy", "old"} {
				for _, mid := range tc.middles {
					for _, leaf := range []string{"value", "old_value"} {
						header := parent + "." + mid + leaf
						t.Run(header, func(t *testing.T) {
							out := reflect.New(reflect.TypeOf(tc.want))
							if err := gocsv.UnmarshalString(header+"\nkept\n", out.Interface()); err != nil {
								t.Fatal(err)
							}
							if got := out.Elem().Interface(); !reflect.DeepEqual(got, tc.want) {
								t.Fatalf("decoded %+v, want %+v", got, tc.want)
							}
						})
					}
				}
			}
			got, err := gocsv.MarshalString(tc.want)
			if want := tc.first + "\nkept\n"; err != nil || got != want {
				t.Fatalf("MarshalString = %q, %v; want %q", got, err, want)
			}
		})
	}
}

func TestNestedAliasesRejectAccumulatedPrefixes(t *testing.T) {
	type child struct {
		Value string `csv:"value,old_value"`
	}
	type row struct {
		Child child `csv:"primary,legacy,old"`
	}
	previous := gocsv.FailIfUnmatchedStructTags
	gocsv.FailIfUnmatchedStructTags = true
	defer func() { gocsv.FailIfUnmatchedStructTags = previous }()
	for _, header := range []string{
		"legacy.primary.value",
		"legacy.primary.old_value",
		"old.primary.value",
		"old.legacy.primary.value",
	} {
		t.Run(header, func(t *testing.T) {
			var rows []row
			err := gocsv.UnmarshalString(header+"\nkept\n", &rows)
			if !errors.Is(err, gocsv.ErrUnmatchedStructTags) {
				t.Fatalf("UnmarshalString(%q): rows=%+v, err=%v; want unmatched tags error", header, rows, err)
			}
		})
	}
}

func TestFieldsCombinerForIndexedStructs(t *testing.T) {
	previous := gocsv.FieldsCombiner
	gocsv.FieldsCombiner = "_"
	defer func() { gocsv.FieldsCombiner = previous }()

	type item struct {
		SKU string `csv:"sku,id"`
	}
	type order struct {
		Lines []item  `csv:"lines,items" csv[]:"1"`
		Refs  [1]item `csv:"refs" csv[]:"1"`
	}
	want := []order{{Lines: []item{{"A"}}, Refs: [1]item{{"B"}}}}
	const data = "A,B\n"
	const header = "lines[0]_sku,refs[0]_sku\n"
	if got, err := gocsv.MarshalString(want); err != nil || got != header+data {
		t.Errorf("MarshalString = %q, %v; want %q", got, err, header+data)
	}

	for _, keys := range []string{header, "items[0]_id,refs[0]_id\n", "lines[0].sku,refs[0].sku\n"} {
		var got []order
		if err := gocsv.UnmarshalString(keys+data, &got); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("UnmarshalString(%q) = %+v, %v; want %+v", keys, got, err, want)
		}
	}
}

func TestIndexedKeysDoNotShadowExplicitColumns(t *testing.T) {
	previous := gocsv.FieldsCombiner
	gocsv.FieldsCombiner = "_"
	defer func() { gocsv.FieldsCombiner = previous }()

	type item struct {
		SKU string `csv:"sku"`
	}
	type group struct {
		Items [1]item `csv:"items" csv[]:"1"`
	}
	type row struct {
		Groups [1]group `csv:"groups" csv[]:"1"`
		Mixed  string   `csv:"groups[0].items[0]_sku"`
	}
	want := []row{{[1]group{{[1]item{{"A"}}}}, "B"}}
	data, err := gocsv.MarshalString(want)
	if err != nil {
		t.Fatal(err)
	}
	var got []row
	if err := gocsv.UnmarshalString(data, &got); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("UnmarshalString(%q) = %+v, %v; want %+v", data, got, err, want)
	}

	type duplicate struct {
		Items [1]item `csv:"items" csv[]:"1"`
		Other string  `csv:"items[0].sku"`
	}
	reject := gocsv.FailIfDoubleHeaderNames
	gocsv.FailIfDoubleHeaderNames = false
	defer func() { gocsv.FailIfDoubleHeaderNames = reject }()
	align := gocsv.ShouldAlignDuplicateHeadersWithStructFieldOrder
	gocsv.ShouldAlignDuplicateHeadersWithStructFieldOrder = true
	defer func() { gocsv.ShouldAlignDuplicateHeadersWithStructFieldOrder = align }()
	var rows []duplicate
	if err := gocsv.UnmarshalString("items[0].sku,items[0].sku\nA,B\n", &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Items[0].SKU != "A" || rows[0].Other != "B" {
		t.Fatalf("expected both columns in order, got %+v", rows)
	}
}
