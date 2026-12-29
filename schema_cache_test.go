package gocsv

import "testing"

func TestSchemaCacheFollowsTagName(t *testing.T) {
	type row struct {
		Item string `csv:"item" export:"product"`
		Cost int    `csv:"cost" export:"-"`
	}
	orig := TagName
	defer func() { TagName = orig }()
	rows := []row{{"apple", 42}}
	for _, tc := range []struct{ tag, want string }{
		{"csv", "item,cost\napple,42\n"},
		{"export", "product\napple\n"},
		{"csv", "item,cost\napple,42\n"},
	} {
		TagName = tc.tag
		got, err := MarshalString(rows)
		if err != nil {
			t.Fatal(err)
		}
		if got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.tag, got, tc.want)
		}
		var decoded []row
		if err := UnmarshalString(tc.want, &decoded); err != nil {
			t.Fatal(err)
		}
		if len(decoded) != 1 || decoded[0].Item != "apple" {
			t.Errorf("%s: decoded %+v", tc.tag, decoded)
		}
	}
}

func TestSchemaCacheFollowsColumnSettings(t *testing.T) {
	type detail struct {
		Units int `csv:"units|qty"`
	}
	type row struct {
		Stock detail `csv:"stock"`
	}
	sep, combiner := TagSeparator, FieldsCombiner
	defer func() { TagSeparator, FieldsCombiner = sep, combiner }()
	for _, tc := range []struct{ sep, combiner, header string }{
		{",", ".", "stock.units|qty"},
		{"|", ".", "stock.units"},
		{"|", "_", "stock_units"},
	} {
		TagSeparator, FieldsCombiner = tc.sep, tc.combiner
		var rows []row
		if err := UnmarshalString(tc.header+"\n7\n", &rows); err != nil {
			t.Fatal(err)
		}
		if len(rows) != 1 || rows[0].Stock.Units != 7 {
			t.Errorf("%s: decoded %+v", tc.header, rows)
		}
	}
}
