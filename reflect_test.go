package gocsv

import (
	"encoding/csv"
	"strings"
	"testing"
)

type cyclicCSVRow struct {
	Name  string `csv:"name"`
	Inner *cyclicCSVInner
}

type cyclicCSVInner struct {
	Position string `csv:"position"`
	Parent   *cyclicCSVRow
}

func TestCyclicStructSchemaReturnsError(t *testing.T) {
	rows := []cyclicCSVRow{{Name: "one"}}
	if _, err := MarshalString(rows); err == nil || !strings.Contains(err.Error(), "cyclic struct type") {
		t.Fatalf("MarshalString should reject cyclic schema, got %v", err)
	}
	var decoded []cyclicCSVRow
	if err := UnmarshalString("name\none\n", &decoded); err == nil || !strings.Contains(err.Error(), "cyclic struct type") {
		t.Fatalf("UnmarshalString should reject cyclic schema, got %v", err)
	}
}

func TestExcludedCycleStillMarshalsNestedFields(t *testing.T) {
	type inner struct {
		Position string        `csv:"position"`
		Parent   *cyclicCSVRow `csv:"-"`
	}
	type row struct {
		Name  string `csv:"name"`
		Inner inner  `csv:"inner"`
	}
	got, err := MarshalString([]row{{Name: "one", Inner: inner{Position: "left"}}})
	if err != nil {
		t.Fatal(err)
	}
	if want := "name,inner.position\none,left\n"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestInlineWithHeaderNormalizer(t *testing.T) {
	SetHeaderNormalizer(func(s string) string { return strings.ReplaceAll(s, ".", "_") })
	defer SetHeaderNormalizer(DefaultNameNormalizer())

	row := InlineFooSample{Bar: InlineBar{A: 1, B: 2}, X: 3}
	const data = "a,b,x\n1,2,3\n"

	t.Run("marshal", func(t *testing.T) {
		got, err := MarshalString([]InlineFooSample{row})
		if err != nil {
			t.Fatal(err)
		}
		if got != data {
			t.Fatalf("got %q, want %q", got, data)
		}
	})

	t.Run("unmarshal", func(t *testing.T) {
		var got []InlineFooSample
		if err := UnmarshalString(data, &got); err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 || got[0] != row {
			t.Fatalf("got %+v, want [%+v]", got, row)
		}
	})

	t.Run("prefixed parent", func(t *testing.T) {
		got, err := MarshalString([]InlineOuterSample{{Foo: row, Y: 4}})
		if err != nil {
			t.Fatal(err)
		}
		if want := "foo_a,foo_b,foo_x,y\n1,2,3,4\n"; got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	t.Run("ordinary column names", func(t *testing.T) {
		type record struct {
			Name string `csv:"first.name"`
			Dot  string `csv:"."`
		}
		got, err := MarshalString([]record{{"Alex", "value"}})
		if err != nil {
			t.Fatal(err)
		}
		if want := "first_name,_\nAlex,value\n"; got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})
}

func Test_fieldInfo_matchesKey(t *testing.T) {
	type fields struct {
		keys         []string
		omitEmpty    bool
		IndexChain   []int
		defaultValue string
		partial      bool
	}
	type args struct {
		key string
	}
	tests := []struct {
		name   string
		fields fields
		args   args
		want   bool
	}{
		{
			name: "valid value",
			fields: fields{
				keys: []string{"date"},
			},
			args: args{"date"},
			want: true,
		},
		{
			name: "zero width space (U+200B)",
			fields: fields{
				keys: []string{"date"},
			},
			args: args{"\u200Bdate"},
			want: true,
		},
		{
			name: "zero width non-joiner (U+200C)",
			fields: fields{
				keys: []string{"date"},
			},
			args: args{"\u200Cdate"},
			want: true,
		},
		{
			name: "zero width joiner (U+200D)",
			fields: fields{
				keys: []string{"date"},
			},
			args: args{"\u200Ddate"},
			want: true,
		},
		{
			name: "zero width no-break space (U+FEFF)",
			fields: fields{
				keys: []string{"date"},
			},
			args: args{"\uFEFFdate"},
			want: true,
		},
		{
			name: "zero width no-break space (U+FEFF) in the middle of the string",
			fields: fields{
				keys: []string{"date"},
			},
			args: args{"da\uFEFFte"},
			want: true,
		},
		{
			name: "zero width no-break space (U+FEFF) in the end of the string",
			fields: fields{
				keys: []string{"date"},
			},
			args: args{"date\uFEFF"},
			want: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := fieldInfo{
				keys:         tt.fields.keys,
				omitEmpty:    tt.fields.omitEmpty,
				IndexChain:   tt.fields.IndexChain,
				defaultValue: tt.fields.defaultValue,
				partial:      tt.fields.partial,
			}
			if got := f.matchesKey(tt.args.key); got != tt.want {
				t.Errorf("matchesKey() = %v, want %v", got, tt.want)
			}
		})
	}
}

type unexportedEmbeddedBase struct {
	ID      int    `csv:"id"`
	Country string `csv:"country"`
	hidden  string
}

type unexportedEmbeddedRow struct {
	unexportedEmbeddedBase
	Name string `csv:"name"`
}

type unexportedEmbeddedPtrRow struct {
	*unexportedEmbeddedBase
	Name string `csv:"name"`
}

type unexportedEmbeddedDefaultRow struct {
	unexportedEmbeddedBase
	Name string `csv:"name"`
}

func TestUnexportedEmbeddedStructFieldsIgnoredByDefault(t *testing.T) {
	got, err := MarshalString([]unexportedEmbeddedDefaultRow{{unexportedEmbeddedBase{ID: 7, Country: "IN"}, "a"}})
	if err != nil {
		t.Fatal(err)
	}
	if want := "name\na\n"; got != want {
		t.Fatalf("MarshalString got %q, want %q", got, want)
	}
}

func TestUnexportedEmbeddedStructFieldsArePromoted(t *testing.T) {
	PromoteUnexportedEmbeddedStructs = true
	defer func() { PromoteUnexportedEmbeddedStructs = false }()

	rows := []unexportedEmbeddedRow{{unexportedEmbeddedBase{ID: 7, Country: "IN", hidden: "x"}, "a"}}
	got, err := MarshalString(rows)
	if err != nil {
		t.Fatal(err)
	}
	if want := "id,country,name\n7,IN,a\n"; got != want {
		t.Fatalf("MarshalString got %q, want %q", got, want)
	}

	var decoded []unexportedEmbeddedRow
	if err := UnmarshalString("id,country,name\n5,FR,b\n", &decoded); err != nil {
		t.Fatal(err)
	}
	want := unexportedEmbeddedRow{unexportedEmbeddedBase{ID: 5, Country: "FR"}, "b"}
	if len(decoded) != 1 || decoded[0] != want {
		t.Fatalf("UnmarshalString got %+v, want [%+v]", decoded, want)
	}

	var withoutHeaders []unexportedEmbeddedRow
	if err := UnmarshalCSVWithoutHeaders(csv.NewReader(strings.NewReader("5,FR,b\n")), &withoutHeaders); err != nil {
		t.Fatal(err)
	}
	if len(withoutHeaders) != 1 || withoutHeaders[0] != want {
		t.Fatalf("UnmarshalCSVWithoutHeaders got %+v, want [%+v]", withoutHeaders, want)
	}

	um, err := NewUnmarshaller(csv.NewReader(strings.NewReader("id,country,name\n5,FR,b\n")), unexportedEmbeddedRow{})
	if err != nil {
		t.Fatal(err)
	}
	if len(um.MismatchedHeaders) != 0 {
		t.Fatalf("Unmarshaller did not match headers %v", um.MismatchedHeaders)
	}
	row, err := um.Read()
	if err != nil {
		t.Fatal(err)
	}
	if row.(unexportedEmbeddedRow) != want {
		t.Fatalf("Unmarshaller.Read got %+v, want %+v", row, want)
	}
}

func TestUnexportedEmbeddedStructPointerIsIgnored(t *testing.T) {
	PromoteUnexportedEmbeddedStructs = true
	defer func() { PromoteUnexportedEmbeddedStructs = false }()

	got, err := MarshalString([]unexportedEmbeddedPtrRow{{&unexportedEmbeddedBase{ID: 7}, "a"}})
	if err != nil {
		t.Fatal(err)
	}
	if want := "name\na\n"; got != want {
		t.Fatalf("MarshalString got %q, want %q", got, want)
	}
	var decoded []unexportedEmbeddedPtrRow
	if err := UnmarshalString("id,name\n5,b\n", &decoded); err != nil {
		t.Fatal(err)
	}
	if len(decoded) != 1 || decoded[0].unexportedEmbeddedBase != nil || decoded[0].Name != "b" {
		t.Fatalf("UnmarshalString got %+v", decoded)
	}
}
