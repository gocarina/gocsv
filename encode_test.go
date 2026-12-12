package gocsv

import (
	"bytes"
	"encoding/csv"
	"errors"
	"io"
	"io/ioutil"
	"math"
	"strconv"
	"strings"
	"testing"
	"time"
)

func assertLine(t *testing.T, expected, actual []string) {
	if len(expected) != len(actual) {
		t.Fatalf("line length mismatch between expected: %d and actual: %d\nExpected:\n%v\nActual:\n%v\n", len(expected), len(actual), expected, actual)
	}
	for i := range expected {
		if expected[i] != actual[i] {
			t.Fatalf("mismatch on field %d at line `%s`: %s != %s", i, expected, expected[i], actual[i])
		}
	}
}

func Test_writeTo(t *testing.T) {
	b := bytes.Buffer{}
	e := &encoder{out: &b}
	blah := 2
	sptr := "*string"
	s := []Sample{
		{Foo: "f", Bar: 1, Baz: "baz", Frop: 0.1, Blah: &blah, SPtr: &sptr},
		{Foo: "e", Bar: 3, Baz: "b", Frop: 6.0 / 13, Blah: nil, SPtr: nil},
	}
	if err := writeTo(NewSafeCSVWriter(csv.NewWriter(e.out)), s, false, Options{}); err != nil {
		t.Fatal(err)
	}

	lines, err := csv.NewReader(&b).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 3 {
		t.Fatalf("expected 3 lines, got %d", len(lines))
	}
	assertLine(t, []string{"foo", "BAR", "Baz", "Quux", "Blah", "SPtr", "Omit"}, lines[0])
	assertLine(t, []string{"f", "1", "baz", "0.1", "2", "*string", ""}, lines[1])
	assertLine(t, []string{"e", "3", "b", "0.46153846153846156", "", "", ""}, lines[2])
}

func Test_writeTo_headerMappings(t *testing.T) {
	b := bytes.Buffer{}
	e := &encoder{out: &b}
	s := []Sample{
		{Foo: "f", Bar: 1, Baz: "baz", Frop: 0.1},
	}
	options := Options{
		HeaderMappings: map[string]string{
			"foo": "renamed_foo",
			"Baz": "renamed_baz",
		},
	}
	if err := writeTo(NewSafeCSVWriter(csv.NewWriter(e.out)), s, false, options); err != nil {
		t.Fatal(err)
	}

	lines, err := csv.NewReader(&b).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	// Mapped fields use their new header, unmapped fields keep the default one.
	assertLine(t, []string{"renamed_foo", "BAR", "renamed_baz", "Quux", "Blah", "SPtr", "Omit"}, lines[0])
	assertLine(t, []string{"f", "1", "baz", "0.1", "", "", ""}, lines[1])
}

func Test_writeTo_headerMappings_verbatim(t *testing.T) {
	b := bytes.Buffer{}
	e := &encoder{out: &b}
	s := []Sample{
		{Foo: "f", Bar: 1, Baz: "baz", Frop: 0.1},
	}
	options := Options{
		HeaderMappings: map[string]string{"foo": "nested.renamed_foo"},
	}
	if err := writeTo(NewSafeCSVWriter(csv.NewWriter(e.out)), s, false, options); err != nil {
		t.Fatal(err)
	}

	lines, err := csv.NewReader(&b).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	// Mapped values are written exactly as given, so callers can namespace headers.
	assertLine(t, []string{"nested.renamed_foo", "BAR", "Baz", "Quux", "Blah", "SPtr", "Omit"}, lines[0])
}

func Test_writeTo_Time(t *testing.T) {
	b := bytes.Buffer{}
	e := &encoder{out: &b}
	d := time.Unix(60, 0)
	s := []DateTime{
		{Foo: d},
	}
	if err := writeTo(NewSafeCSVWriter(csv.NewWriter(e.out)), s, true, Options{}); err != nil {
		t.Fatal(err)
	}

	lines, err := csv.NewReader(&b).ReadAll()
	if err != nil {
		t.Fatal(err)
	}

	ft := time.Now()
	err = ft.UnmarshalText([]byte(lines[0][0]))
	if err != nil {
		t.Fatal(err)
	}
	if ft.Sub(d) != 0 {
		t.Fatalf("Dates doesn't match: %s and actual: %s", d, d)
	}

	m, _ := d.MarshalText()
	assertLine(t, []string{string(m)}, lines[0])
}

func Test_writeTo_NoHeaders(t *testing.T) {
	b := bytes.Buffer{}
	e := &encoder{out: &b}
	blah := 2
	sptr := "*string"
	s := []Sample{
		{Foo: "f", Bar: 1, Baz: "baz", Frop: 0.1, Blah: &blah, SPtr: &sptr},
		{Foo: "e", Bar: 3, Baz: "b", Frop: 6.0 / 13, Blah: nil, SPtr: nil},
	}
	if err := writeTo(NewSafeCSVWriter(csv.NewWriter(e.out)), s, true, Options{}); err != nil {
		t.Fatal(err)
	}

	lines, err := csv.NewReader(&b).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines, got %d", len(lines))
	}
	assertLine(t, []string{"f", "1", "baz", "0.1", "2", "*string", ""}, lines[0])
	assertLine(t, []string{"e", "3", "b", "0.46153846153846156", "", "", ""}, lines[1])
}

func TestMarshalBytesWithoutHeaders(t *testing.T) {
	s := []Sample{
		{Foo: "f", Bar: 1, Baz: "baz", Frop: 0.1},
		{Foo: "e", Bar: 3, Baz: "b", Frop: 0.5},
	}
	csvContent, err := MarshalBytesWithoutHeaders(&s)
	if err != nil {
		t.Fatal(err)
	}

	if expected := "f,1,baz,0.1,,,\ne,3,b,0.5,,,\n"; string(csvContent) != expected {
		t.Fatalf("expected: %q\ngot:      %q", expected, csvContent)
	}
}

func Test_writeTo_multipleTags(t *testing.T) {
	b := bytes.Buffer{}
	e := &encoder{out: &b}
	s := []MultiTagSample{
		{Foo: "abc", Bar: 123},
		{Foo: "def", Bar: 234},
	}
	if err := writeTo(NewSafeCSVWriter(csv.NewWriter(e.out)), s, false, Options{}); err != nil {
		t.Fatal(err)
	}

	lines, err := csv.NewReader(&b).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 3 {
		t.Fatalf("expected 3 lines, got %d", len(lines))
	}
	// the first tag for each field is the encoding CSV header
	assertLine(t, []string{"Baz", "BAR"}, lines[0])
	assertLine(t, []string{"abc", "123"}, lines[1])
	assertLine(t, []string{"def", "234"}, lines[2])
}

func Test_writeTo_slice(t *testing.T) {
	b := bytes.Buffer{}
	e := &encoder{out: &b}

	type TestType struct {
		Key   string
		Items []int
	}

	s := []TestType{
		{
			Key:   "test1",
			Items: []int{1, 2, 3},
		},
		{
			Key:   "test2",
			Items: []int{4, 5, 6},
		},
	}

	if err := writeTo(NewSafeCSVWriter(csv.NewWriter(e.out)), s, false, Options{}); err != nil {
		t.Fatal(err)
	}

	lines, err := csv.NewReader(&b).ReadAll()
	if err != nil {
		t.Fatal(err)
	}

	if len(lines) != 3 {
		t.Fatalf("expected 3 lines, got %d", len(lines))
	}

	assertLine(t, []string{"Key", "Items"}, lines[0])
	assertLine(t, []string{"test1", "[1,2,3]"}, lines[1])
	assertLine(t, []string{"test2", "[4,5,6]"}, lines[2])
}

func TestMarshalInterfaceSlice(t *testing.T) {
	type sample struct {
		Type  string
		Value interface{}
	}

	csvContent, err := MarshalString(&[]sample{
		{Type: "numbers", Value: []int64{1, 2, 3}},
	})
	if err != nil {
		t.Fatal(err)
	}

	if expected := "Type,Value\nnumbers,\"[1,2,3]\"\n"; csvContent != expected {
		t.Fatalf("expected interface slice to marshal as JSON.\nexpected: %q\ngot:      %q", expected, csvContent)
	}
}

func Test_writeTo_slice_structs(t *testing.T) {
	b := bytes.Buffer{}
	e := &encoder{out: &b}
	s := []SliceStructSample{
		{
			Slice: []SliceStruct{
				{String: "s1", Float: 1.1},
				{String: "s2", Float: 2.2},
				{String: "nope", Float: 3.3},
			},
			Slice2: []SliceStruct{
				{String: "s1", Float: 1.1},
				{String: "s2", Float: 2.2},
				{String: "nope", Float: 3.3},
			},
			SimpleSlice: []int{1, 2, 3, 4, 5},
			Array: [2]SliceStruct{
				{String: "s3", Float: 3.3},
				{String: "s4", Float: 4.4},
			},
		},
	}
	if err := writeTo(NewSafeCSVWriter(csv.NewWriter(e.out)), s, false, Options{}); err != nil {
		t.Fatal(err)
	}

	lines, err := csv.NewReader(&b).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines, got %d", len(lines))
	}
	assertLine(t, []string{"s[0].s", "s[0].f", "s[1].s", "s[1].f", "sliceText", "ints[0]", "ints[1]", "ints[2]", "a[0].s", "a[0].f", "a[1].s", "a[1].f"}, lines[0])
	assertLine(t, []string{"s1", "1.1", "s2", "2.2", "[{\"String\":\"s1\",\"Float\":1.1},{\"String\":\"s2\",\"Float\":2.2},{\"String\":\"nope\",\"Float\":3.3}]", "1", "2", "3", "s3", "3.3", "s4", "4.4"}, lines[1])
}

func Test_writeTo_embed(t *testing.T) {
	b := bytes.Buffer{}
	e := &encoder{out: &b}
	blah := 2
	sptr := "*string"
	s := []EmbedSample{
		{
			Qux:    "aaa",
			Sample: Sample{Foo: "f", Bar: 1, Baz: "baz", Frop: 0.2, Blah: &blah, SPtr: &sptr},
			Ignore: "shouldn't be marshalled",
			Quux:   "zzz",
			Grault: math.Pi,
		},
	}
	if err := writeTo(NewSafeCSVWriter(csv.NewWriter(e.out)), s, false, Options{}); err != nil {
		t.Fatal(err)
	}

	lines, err := csv.NewReader(&b).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines, got %d", len(lines))
	}
	assertLine(t, []string{"first", "foo", "BAR", "Baz", "Quux", "Blah", "SPtr", "Omit", "garply", "last"}, lines[0])
	assertLine(t, []string{"aaa", "f", "1", "baz", "0.2", "2", "*string", "", "3.141592653589793", "zzz"}, lines[1])
}

func Test_writeTo_embedptr(t *testing.T) {
	b := bytes.Buffer{}
	e := &encoder{out: &b}
	blah := 2
	sptr := "*string"
	s := []EmbedPtrSample{
		{
			Qux:    "aaa",
			Sample: &Sample{Foo: "f", Bar: 1, Baz: "baz", Frop: 0.2, Blah: &blah, SPtr: &sptr},
			Ignore: "shouldn't be marshalled",
			Quux:   "zzz",
			Grault: math.Pi,
		},
	}
	if err := writeTo(NewSafeCSVWriter(csv.NewWriter(e.out)), s, false, Options{}); err != nil {
		t.Fatal(err)
	}

	lines, err := csv.NewReader(&b).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines, got %d", len(lines))
	}
	assertLine(t, []string{"first", "foo", "BAR", "Baz", "Quux", "Blah", "SPtr", "Omit", "garply", "last"}, lines[0])
	assertLine(t, []string{"aaa", "f", "1", "baz", "0.2", "2", "*string", "", "3.141592653589793", "zzz"}, lines[1])
}

func Test_writeTo_embedptr_nil(t *testing.T) {
	b := bytes.Buffer{}
	e := &encoder{out: &b}
	s := []EmbedPtrSample{
		{},
	}
	if err := writeTo(NewSafeCSVWriter(csv.NewWriter(e.out)), s, false, Options{}); err != nil {
		t.Fatal(err)
	}

	lines, err := csv.NewReader(&b).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines, got %d", len(lines))
	}
	assertLine(t, []string{"first", "foo", "BAR", "Baz", "Quux", "Blah", "SPtr", "Omit", "garply", "last"}, lines[0])
	assertLine(t, []string{"", "", "", "", "", "", "", "", "0", ""}, lines[1])
}

func Test_writeTo_embedmarshal(t *testing.T) {
	b := bytes.Buffer{}
	e := &encoder{out: &b}
	s := []EmbedMarshal{
		{
			Foo: &MarshalSample{Dummy: "bar"},
		},
	}
	if err := writeTo(NewSafeCSVWriter(csv.NewWriter(e.out)), s, false, Options{}); err != nil {
		t.Fatal(err)
	}

	lines, err := csv.NewReader(&b).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines, got %d", len(lines))
	}
	assertLine(t, []string{"foo"}, lines[0])
	assertLine(t, []string{"bar"}, lines[1])

}

func Test_writeTo_embedmarshalCSV(t *testing.T) {

	// First, create our test data
	b := new(bytes.Buffer)
	e := &encoder{out: b}
	s := []*EmbedMarshalCSV{
		{
			Symbol: "test",
			Timestamp: &MarshalCSVSample{
				Seconds: 1656460798,
				Nanos:   693201614,
			},
		},
	}

	// Next, attempt to write our test data to a CSV format
	if err := writeTo(NewSafeCSVWriter(csv.NewWriter(e.out)), s, false, Options{}); err != nil {
		t.Fatal(err)
	}

	// Now, read in the data we just wrote
	lines, err := csv.NewReader(b).ReadAll()
	if err != nil {
		t.Fatal(err)
	}

	// Finally, verify the structure of the data
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines, got %d", len(lines))
	}

	assertLine(t, []string{"symbol", "timestamp"}, lines[0])
	assertLine(t, []string{"test", "1656460798.693201614"}, lines[1])
}

func Test_writeTo_complex_embed(t *testing.T) {
	b := bytes.Buffer{}
	e := &encoder{out: &b}
	sptr := "*string"
	sfs := []SkipFieldSample{
		{
			EmbedSample: EmbedSample{
				Qux: "aaa",
				Sample: Sample{
					Foo:  "bbb",
					Bar:  111,
					Baz:  "ddd",
					Frop: 1.2e22,
					Blah: nil,
					SPtr: &sptr,
				},
				Ignore: "eee",
				Grault: 0.1,
				Quux:   "fff",
			},
			MoreIgnore: "ggg",
			Corge:      "hhh",
		},
	}
	if err := writeTo(NewSafeCSVWriter(csv.NewWriter(e.out)), sfs, false, Options{}); err != nil {
		t.Fatal(err)
	}
	lines, err := csv.NewReader(&b).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines, got %d", len(lines))
	}
	assertLine(t, []string{"first", "foo", "BAR", "Baz", "Quux", "Blah", "SPtr", "Omit", "garply", "last", "abc"}, lines[0])
	assertLine(t, []string{"aaa", "bbb", "111", "ddd", "12000000000000000000000", "", "*string", "", "0.1", "fff", "hhh"}, lines[1])
}

func Test_writeTo_complex_inner_struct_embed(t *testing.T) {
	b := bytes.Buffer{}
	e := &encoder{out: &b}
	sfs := []Level0Struct{
		{
			Level0Field: level1Struct{
				Level1Field: level2Struct{
					InnerStruct{
						BoolIgnoreField0: false,
						BoolField1:       false,
						StringField2:     "email1",
					},
				},
			},
		},
		{
			Level0Field: level1Struct{
				Level1Field: level2Struct{
					InnerStruct{
						BoolIgnoreField0: false,
						BoolField1:       true,
						StringField2:     "email2",
					},
				},
			},
		},
	}

	if err := writeTo(NewSafeCSVWriter(csv.NewWriter(e.out)), sfs, true, Options{}); err != nil {
		t.Fatal(err)
	}
	lines, err := csv.NewReader(&b).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	assertLine(t, []string{"false", "email1"}, lines[0])
	assertLine(t, []string{"true", "email2"}, lines[1])
}

func Test_writeToChan(t *testing.T) {
	b := bytes.Buffer{}
	e := &encoder{out: &b}
	c := make(chan interface{})
	sptr := "*string"
	go func() {
		for i := 0; i < 100; i++ {
			v := Sample{Foo: "f", Bar: i, Baz: "baz" + strconv.Itoa(i), Frop: float64(i), Blah: nil, SPtr: &sptr}
			c <- v
		}
		close(c)
	}()
	if err := MarshalChan(c, NewSafeCSVWriter(csv.NewWriter(e.out))); err != nil {
		t.Fatal(err)
	}
	lines, err := csv.NewReader(&b).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 101 {
		t.Fatalf("expected 100 lines, got %d", len(lines))
	}
	for i, l := range lines {
		if i == 0 {
			assertLine(t, []string{"foo", "BAR", "Baz", "Quux", "Blah", "SPtr", "Omit"}, l)
			continue
		}
		assertLine(t, []string{"f", strconv.Itoa(i - 1), "baz" + strconv.Itoa(i-1), strconv.FormatFloat(float64(i-1), 'f', -1, 64), "", "*string", ""}, l)
	}
}

func Test_MarshalChan_ClosedChannel(t *testing.T) {
	b := bytes.Buffer{}
	e := &encoder{out: &b}
	c := make(chan interface{})
	close(c)

	if err := MarshalChan(c, NewSafeCSVWriter(csv.NewWriter(e.out))); !errors.Is(err, ErrChannelIsClosed) {
		t.Fatal(err)
	}
}

func TestMarshalChanInvalidLaterValue(t *testing.T) {
	for name, marshal := range map[string]func(<-chan interface{}, CSVWriter) error{
		"with headers":    MarshalChan,
		"without headers": MarshalChanWithoutHeaders,
	} {
		t.Run(name, func(t *testing.T) {
			c := make(chan interface{}, 2)
			c <- Sample{Foo: "valid"}
			c <- "invalid"
			close(c)

			err := marshal(c, NewSafeCSVWriter(csv.NewWriter(&bytes.Buffer{})))
			if err == nil || !strings.Contains(err.Error(), "cannot use string") {
				t.Fatalf("expected an error for the string value, got %v", err)
			}
		})
	}
}

func TestMarshalChanRejectsDifferentRowSchema(t *testing.T) {
	type item struct {
		Name string `csv:"name"`
		City string `csv:"city"`
	}
	type reorderedItem struct {
		City string `csv:"city"`
		Name string `csv:"name"`
	}
	type shorterItem struct {
		Name string `csv:"name"`
	}

	for name, marshal := range map[string]func(<-chan interface{}, CSVWriter) error{
		"with headers":    MarshalChan,
		"without headers": MarshalChanWithoutHeaders,
	} {
		for _, tc := range []struct {
			name string
			row  interface{}
			want string
		}{
			{"reordered", &reorderedItem{City: "Rome", Name: "Bob"}, `column 1 is "city", want "name"`},
			{"shorter", shorterItem{Name: "Bob"}, "got 1 columns, want 2"},
		} {
			t.Run(name+"/"+tc.name, func(t *testing.T) {
				rows := make(chan interface{}, 2)
				rows <- item{Name: "Alice", City: "Paris"}
				rows <- tc.row
				close(rows)

				err := marshal(rows, csv.NewWriter(&bytes.Buffer{}))
				if err == nil || !strings.Contains(err.Error(), tc.want) {
					t.Fatalf("expected error containing %q, got %v", tc.want, err)
				}
			})
		}
	}
}

func TestMarshalChanAcceptsPointersAndValuesOfSameRowType(t *testing.T) {
	type item struct {
		Name string `csv:"name"`
	}
	rows := make(chan interface{}, 2)
	rows <- &item{Name: "Alice"}
	rows <- item{Name: "Bob"}
	close(rows)

	var out bytes.Buffer
	if err := MarshalChan(rows, csv.NewWriter(&out)); err != nil {
		t.Fatal(err)
	}
	if got, want := out.String(), "name\nAlice\nBob\n"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestMarshalInterfaceRows(t *testing.T) {
	type item struct {
		ID   int    `csv:"id"`
		Name string `csv:"name"`
	}
	type compatible struct {
		Skip  string `csv:"-"`
		Code  int    `csv:"id"`
		Label string `csv:"name"`
	}
	rows := []interface{}{
		item{1, "Paris, France"}, &item{2, "Oslo"}, compatible{"omit", 3, "Lima"},
	}
	body := "1,\"Paris, France\"\n2,Oslo\n3,Lima\n"
	got, err := MarshalString(rows)
	if err != nil || got != "id,name\n"+body {
		t.Fatalf("MarshalString: got %q, error %v", got, err)
	}
	got, err = MarshalStringWithoutHeaders(&rows)
	if err != nil || got != body {
		t.Fatalf("MarshalStringWithoutHeaders: got %q, error %v", got, err)
	}
}

func TestMarshalInterfaceRowTypes(t *testing.T) {
	type item struct {
		ID int `csv:"id"`
	}
	type other struct {
		ID int `csv:"other"`
	}
	got, err := MarshalString([2]interface{}{(*item)(nil), item{7}})
	if err != nil || got != "id\n\n7\n" {
		t.Fatalf("got %q, error %v", got, err)
	}
	for _, tc := range []struct {
		rows []interface{}
		want string
	}{
		{[]interface{}{}, "only struct supported"},
		{[]interface{}{item{1}, nil}, "nil"},
		{[]interface{}{item{1}, 7}, "cannot use int"},
		{[]interface{}{item{1}, other{2}}, `column 1 is "other", want "id"`},
	} {
		if _, err := MarshalString(tc.rows); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("MarshalString(%v): got %v, want error containing %q", tc.rows, err, tc.want)
		}
	}
}

func TestMarshalInterfaceRowFieldMethods(t *testing.T) {
	type item struct {
		Price RenamedFloat64Unmarshaler `csv:"price"`
	}
	good := item{1.4}
	got, err := MarshalString([]interface{}{good, &good})
	if err != nil || got != "price\n\"1,4\"\n\"1,4\"\n" {
		t.Fatalf("got %q, error %v", got, err)
	}
	_, err = MarshalString([]interface{}{item{4.2}})
	var fieldError MarshalError
	if !errors.As(err, &fieldError) {
		t.Fatalf("expected an error from the field marshaler, got %v", err)
	}
}

func TestMarshalChanAcceptsDistinctTypesWithMatchingColumns(t *testing.T) {
	type item struct {
		Name string `csv:"name"`
		City string `csv:"city"`
	}
	type sameLayout item
	type differentLayout struct {
		Ignored string `csv:"-"`
		Name    string `csv:"name"`
		City    string `csv:"city"`
	}
	for _, tc := range []struct {
		name    string
		marshal func(<-chan interface{}, CSVWriter) error
		header  string
	}{
		{"with headers", MarshalChan, "name,city\n"},
		{"without headers", MarshalChanWithoutHeaders, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rows := make(chan interface{}, 4)
			rows <- item{Name: "Alice", City: "Paris"}
			rows <- sameLayout{Name: "Bob", City: "Rome"}
			rows <- &differentLayout{Ignored: "do not write", Name: "Carol", City: "Oslo"}
			rows <- item{Name: "Dave", City: "Cairo"}
			close(rows)

			var out bytes.Buffer
			if err := tc.marshal(rows, csv.NewWriter(&out)); err != nil {
				t.Fatal(err)
			}
			if got, want := out.String(), tc.header+"Alice,Paris\nBob,Rome\nCarol,Oslo\nDave,Cairo\n"; got != want {
				t.Fatalf("got %q, want %q", got, want)
			}
		})
	}
}

// TestRenamedTypes tests for marshaling functions on redefined basic types.
func TestRenamedTypesMarshal(t *testing.T) {
	samples := []RenamedSample{
		{RenamedFloatUnmarshaler: 1.4, RenamedFloatDefault: 1.5},
		{RenamedFloatUnmarshaler: 2.3, RenamedFloatDefault: 2.4},
	}

	SetCSVWriter(func(out io.Writer) *SafeCSVWriter {
		csvout := NewSafeCSVWriter(csv.NewWriter(out))
		csvout.Comma = ';'
		return csvout
	})
	// Switch back to default for tests executed after this
	defer SetCSVWriter(DefaultCSVWriter)

	csvContent, err := MarshalString(&samples)
	if err != nil {
		t.Fatal(err)
	}
	if csvContent != "foo;bar\n1,4;1.5\n2,3;2.4\n" {
		t.Fatalf("Error marshaling floats with , as separator. Expected \nfoo;bar\n1,4;1.5\n2,3;2.4\ngot:\n%v", csvContent)
	}

	// Test that errors raised by MarshalCSV are correctly reported
	samples = []RenamedSample{
		{RenamedFloatUnmarshaler: 4.2, RenamedFloatDefault: 1.5},
	}
	_, err = MarshalString(&samples)
	if _, ok := err.(MarshalError); !ok {
		t.Fatalf("Expected UnmarshalError, got %v", err)
	}
}

// TestColumnNameStartingWithPartial is a regression test for issue #274: a column name that
// happens to start with "partial" (e.g. "partial_delivery_number") must not be mistaken for the
// "partial" tag option. Previously the option was detected with strings.HasPrefix, so such a
// column name was swallowed and gocsv fell back to using the Go field name instead.
func TestColumnNameStartingWithPartial(t *testing.T) {
	type sample struct {
		PartialDeliveryNumber uint `csv:"partial_delivery_number"`
	}

	// Marshal: the header must be the csv tag, not the Go field name.
	csvContent, err := MarshalString(&[]sample{{PartialDeliveryNumber: 7}})
	if err != nil {
		t.Fatal(err)
	}
	if expected := "partial_delivery_number\n7\n"; csvContent != expected {
		t.Fatalf("expected header from csv tag.\nexpected: %q\ngot:      %q", expected, csvContent)
	}

	// Unmarshal: a CSV whose header is the csv tag must populate the field.
	var out []sample
	if err := Unmarshal(bytes.NewBufferString("partial_delivery_number\n42\n"), &out); err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].PartialDeliveryNumber != 42 {
		t.Fatalf("expected PartialDeliveryNumber=42, got %+v", out)
	}
}

// TestCustomTagSeparatorMarshal tests for custom tag separator in marshalling.
func TestCustomTagSeparatorMarshal(t *testing.T) {
	samples := []RenamedSample{
		{RenamedFloatUnmarshaler: 1.4, RenamedFloatDefault: 1.5},
		{RenamedFloatUnmarshaler: 2.3, RenamedFloatDefault: 2.4},
	}

	TagSeparator = " | "
	// Switch back to default TagSeparator after this
	defer func() {
		TagSeparator = ","
	}()

	csvContent, err := MarshalString(&samples)
	if err != nil {
		t.Fatal(err)
	}
	if csvContent != "foo|bar\n1,4|1.5\n2,3|2.4\n" {
		t.Fatalf("Error marshaling floats with , as separator. Expected \nfoo|bar\n1,4|1.5\n2,3|2.4\ngot:\n%v", csvContent)
	}
}

func (rf *RenamedFloat64Unmarshaler) MarshalCSV() (csv string, err error) {
	if *rf == RenamedFloat64Unmarshaler(4.2) {
		return "", MarshalError{"Test error: Invalid float 4.2"}
	}
	csv = strconv.FormatFloat(float64(*rf), 'f', 1, 64)
	csv = strings.Replace(csv, ".", ",", -1)
	return csv, nil
}

type MarshalError struct {
	msg string
}

func (e MarshalError) Error() string {
	return e.msg
}

func Benchmark_MarshalCSVWithoutHeaders(b *testing.B) {
	dst := NewSafeCSVWriter(csv.NewWriter(ioutil.Discard))
	for n := 0; n < b.N; n++ {
		err := MarshalCSVWithoutHeaders([]Sample{{}}, dst)
		if err != nil {
			b.Fatal(err)
		}
	}
}

func Test_writeTo_nested_struct(t *testing.T) {
	b := bytes.Buffer{}
	e := &encoder{out: &b}
	s := []NestedSample{
		{
			Inner1: InnerStruct{
				BoolIgnoreField0: false,
				BoolField1:       false,
				StringField2:     "email_one",
			},
			Inner2: InnerStruct{
				BoolIgnoreField0: true,
				BoolField1:       true,
				StringField2:     "email_two",
			},
			InnerIgnore: InnerStruct{
				BoolIgnoreField0: true,
				BoolField1:       false,
				StringField2:     "email_ignore",
			},
			Inner3: NestedEmbedSample{InnerStruct{
				BoolIgnoreField0: true,
				BoolField1:       false,
				StringField2:     "email_three",
			}},
		},
	}
	if err := writeTo(NewSafeCSVWriter(csv.NewWriter(e.out)), s, false, Options{}); err != nil {
		t.Fatal(err)
	}

	lines, err := csv.NewReader(&b).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines, got %d", len(lines))
	}
	assertLine(t, []string{"one.boolField1", "one.stringField2", "two.boolField1", "two.stringField2", "three.boolField1", "three.stringField2"}, lines[0])
	assertLine(t, []string{"false", "email_one", "true", "email_two", "false", "email_three"}, lines[1])
	t.Run("struct is a child element ", func(t *testing.T) {
		type Nested struct {
			UpdatedAt *time.Time `csv:"updated_at"`
		}
		type Row struct {
			Name string `csv:"name"`
			Data Nested `csv:"data"`
		}
		data := time.Date(2022, 12, 11, 13, 14, 15, 123456, time.UTC)
		dat := []Row{{Name: "matthew", Data: Nested{UpdatedAt: &data}}}
		got, err := MarshalString(dat)
		if err != nil {
			t.Fatal(err)
		}
		want := `name,data.updated_at
matthew,2022-12-11T13:14:15.000123456Z
`
		if got != want {
			t.Fatalf("Error marshaling floats with , as separator. Expected \n%s\ngot:\n%s", want, got)
		}
	})

}

func Test_non_marshaling_nested_fields_are_prefixed(t *testing.T) {
	b := bytes.Buffer{}
	e := &encoder{out: &b}
	time1 := time.Date(2021, 2, 19, 0, 0, 0, 0, time.UTC)
	time2 := time.Date(2022, 2, 19, 0, 0, 0, 0, time.UTC)
	time3 := time.Date(2023, 2, 19, 0, 0, 0, 0, time.UTC)

	s := []SameNameStruct{
		{
			Inner2: &InnerStruct2{
				Bar:    "bar1",
				Inner3: InnerStruct3{Bar: "bar2", Foo: time1},
			},
			Inner3: InnerStruct3{Bar: "bar3", Foo: time2},
			Foo:    time3,
		},
	}
	if err := writeTo(NewSafeCSVWriter(csv.NewWriter(e.out)), s, false, Options{}); err != nil {
		t.Fatal(err)
	}
	lines, err := csv.NewReader(&b).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines, got %d", len(lines))
	}
	// The headers should contain the struct path prefixes even if struct is responsible for its marshalling like time.Time
	assertLine(t, []string{"Inner2.Bar", "Inner2.Inner3.Bar", "Inner2.Inner3.Foo", "Inner3.Bar", "Inner3.Foo", "Foo"}, lines[0])
	assertLine(t, []string{"bar1", "bar2", "2021-02-19T00:00:00Z", "bar3", "2022-02-19T00:00:00Z", "2023-02-19T00:00:00Z"}, lines[1])
}

func Test_writeTo_inline_nested_struct(t *testing.T) {
	b := bytes.Buffer{}
	e := &encoder{out: &b}
	s := []InlineFooSample{
		{Bar: InlineBar{A: 1, B: 2}, X: 3},
	}
	if err := writeTo(NewSafeCSVWriter(csv.NewWriter(e.out)), s, false); err != nil {
		t.Fatal(err)
	}
	lines, err := csv.NewReader(&b).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines, got %d", len(lines))
	}
	// The `csv:"."` tag inlines Bar's fields without the "Bar." prefix.
	assertLine(t, []string{"a", "b", "x"}, lines[0])
	assertLine(t, []string{"1", "2", "3"}, lines[1])

	t.Run("pointer to struct", func(t *testing.T) {
		got, err := MarshalString([]InlineFooPtrSample{{Bar: &InlineBar{A: 4, B: 5}, X: 6}})
		if err != nil {
			t.Fatal(err)
		}
		want := "a,b,x\n4,5,6\n"
		if got != want {
			t.Fatalf("expected:\n%s\ngot:\n%s", want, got)
		}
	})

	t.Run("inline struct nested under a prefixed field", func(t *testing.T) {
		got, err := MarshalString([]InlineOuterSample{{Foo: InlineFooSample{Bar: InlineBar{A: 1, B: 2}, X: 3}, Y: 4}})
		if err != nil {
			t.Fatal(err)
		}
		// Foo is prefixed with "foo", and Bar's "." tag drops only its own name,
		// so Bar's fields keep the inherited "foo." prefix.
		want := "foo.a,foo.b,foo.x,y\n1,2,3,4\n"
		if got != want {
			t.Fatalf("expected:\n%s\ngot:\n%s", want, got)
		}
	})
}
