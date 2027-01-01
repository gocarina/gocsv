package gocsv

import (
	"bytes"
	"encoding/csv"
	"errors"
	"io"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestUnmarshalUnsignedDecimals(t *testing.T) {
	testCases := []struct {
		input string
		want  uint64
		err   error
	}{
		{"9007199254740993.0", 9007199254740993, nil},
		{"18446744073709551615.0", 18446744073709551615, nil},
		{"18446744073709551615.9", 18446744073709551615, nil},
		{"-0.99999999999999999999", 0, nil},
		{"1.0e-9999999999999999999", 0, nil},
		{"18446744073709551616.0", 0, strconv.ErrRange},
		{"-1.0", 0, strconv.ErrRange},
		{"1e3", 1000, nil},
		{"2E2", 200, nil},
		{"1e-3", 0, nil},
		{"-1e3", 0, strconv.ErrRange},
		{"1e30", 0, strconv.ErrRange},
		{"0b1.1", 0, strconv.ErrSyntax},
	}
	for _, test := range testCases {
		t.Run(test.input, func(t *testing.T) {
			var rows []struct {
				Value uint64 `csv:"value"`
			}
			err := UnmarshalString("value\n"+test.input+"\n", &rows)
			if !errors.Is(err, test.err) {
				t.Fatalf("UnmarshalString returned %v, want %v", err, test.err)
			}
			if err == nil && (len(rows) != 1 || rows[0].Value != test.want) {
				t.Fatalf("UnmarshalString returned %+v, want %d", rows, test.want)
			}
		})
	}
}

func TestUnmarshalSignedDecimals(t *testing.T) {
	testCases := []struct {
		input string
		want  int64
		err   error
	}{
		{"1.5e3", 1500, nil},
		{"-2.5E2", -250, nil},
		{".5", 0, nil},
		{"-.5", 0, nil},
		{"+.5", 0, nil},
		{"-1.9", -1, nil},
		{"9007199254740993.0", 9007199254740993, nil},
		{"9223372036854775807.9", 9223372036854775807, nil},
		{"-9223372036854775808.9", -9223372036854775808, nil},
		{"9.3e18", 0, strconv.ErrRange},
		{"1.0e400", 0, strconv.ErrRange},
		{"1e3", 1000, nil},
		{"-2E2", -200, nil},
		{"1e-3", 0, nil},
		{"1e30", 0, strconv.ErrRange},
		{"0x1.8p1", 0, strconv.ErrSyntax},
	}
	for _, test := range testCases {
		t.Run(test.input, func(t *testing.T) {
			var rows []struct {
				Value int64 `csv:"value"`
			}
			err := UnmarshalString("value\n"+test.input+"\n", &rows)
			if !errors.Is(err, test.err) {
				t.Fatalf("UnmarshalString returned %v, want %v", err, test.err)
			}
			if err == nil && (len(rows) != 1 || rows[0].Value != test.want) {
				t.Fatalf("UnmarshalString returned %+v, want %d", rows, test.want)
			}
		})
	}
}

func TestUnmarshalTruncatesReusedSlice(t *testing.T) {
	type row struct {
		Name  string `csv:"name"`
		Value int    `csv:"value"`
	}
	rows := []row{}
	if err := UnmarshalString("name,value\nold-a,1\nold-b,2\nold-c,3\n", &rows); err != nil {
		t.Fatal(err)
	}
	backing := rows[:3]
	if err := UnmarshalString("name,value\nnew,7\n", &rows); err != nil {
		t.Fatal(err)
	}
	if want := []row{{"new", 7}}; !reflect.DeepEqual(rows, want) {
		t.Fatalf("got %+v, want %+v", rows, want)
	}
	if backing[1] != (row{}) || backing[2] != (row{}) {
		t.Fatalf("truncated elements not cleared: %+v", backing)
	}
	if err := UnmarshalString("name,value\n", &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 0 {
		t.Fatalf("header-only CSV: got %+v, want empty", rows)
	}

	rows = []row{{"old-a", 1}, {"old-b", 2}}
	if err := UnmarshalWithoutHeaders(strings.NewReader("new,7\n"), &rows); err != nil {
		t.Fatal(err)
	}
	if want := []row{{"new", 7}}; !reflect.DeepEqual(rows, want) {
		t.Fatalf("without headers: got %+v, want %+v", rows, want)
	}
}

func Test_readTo(t *testing.T) {
	blah := 0
	sptr := "*string"
	sptr2 := ""
	b := bytes.NewBufferString(`foo,BAR,Baz,Blah,SPtr,Omit
f,1,baz,,*string,*string
e,3,b,,,`)
	d := newSimpleDecoderFromReader(b)

	var samples []Sample
	if err := readTo(d, &samples); err != nil {
		t.Fatal(err)
	}
	if len(samples) != 2 {
		t.Fatalf("expected 2 sample instances, got %d", len(samples))
	}

	expected := Sample{Foo: "f", Bar: 1, Baz: "baz", Blah: &blah, SPtr: &sptr, Omit: &sptr}
	if !reflect.DeepEqual(expected, samples[0]) {
		t.Fatalf("expected first sample %v, got %v", expected, samples[0])
	}

	expected = Sample{Foo: "e", Bar: 3, Baz: "b", Blah: &blah, SPtr: &sptr2}
	if !reflect.DeepEqual(expected, samples[1]) {
		t.Fatalf("expected second sample %v, got %v", expected, samples[1])
	}

	b = bytes.NewBufferString(`foo,BAR,Baz
f,1,baz
e,BAD_INPUT,b`)
	d = newSimpleDecoderFromReader(b)
	samples = []Sample{}
	err := readTo(d, &samples)
	if err == nil {
		t.Fatalf("Expected error from bad input, got: %+v", samples)
	}
	switch actualErr := err.(type) {
	case *csv.ParseError:
		if actualErr.Line != 3 {
			t.Fatalf("Expected csv.ParseError on line 3, got: %d", actualErr.Line)
		}
		if actualErr.Column != 2 {
			t.Fatalf("Expected csv.ParseError in column 2, got: %d", actualErr.Column)
		}
	default:
		t.Fatalf("incorrect error type: %T", err)
	}

}

func Test_readToNormalized(t *testing.T) {
	SetHeaderNormalizer(func(s string) string {
		return strings.ToLower(s)
	})
	defer SetHeaderNormalizer(DefaultNameNormalizer())

	blah := 0
	sptr := "*string"
	sptr2 := ""
	b := bytes.NewBufferString(`FOO,BAR,BAZ,BLAH,SPTR,OMIT
f,1,baz,,*string,*string
e,3,b,,,`)
	d := newSimpleDecoderFromReader(b)

	var samples []Sample
	if err := readTo(d, &samples); err != nil {
		t.Fatal(err)
	}
	if len(samples) != 2 {
		t.Fatalf("expected 2 sample instances, got %d", len(samples))
	}

	expected := Sample{Foo: "f", Bar: 1, Baz: "baz", Blah: &blah, SPtr: &sptr, Omit: &sptr}
	if !reflect.DeepEqual(expected, samples[0]) {
		t.Fatalf("expected first sample %v, got %v", expected, samples[0])
	}

	expected = Sample{Foo: "e", Bar: 3, Baz: "b", Blah: &blah, SPtr: &sptr2}
	if !reflect.DeepEqual(expected, samples[1]) {
		t.Fatalf("expected second sample %v, got %v", expected, samples[1])
	}

	b = bytes.NewBufferString(`foo,BAR,Baz
f,1,baz
e,BAD_INPUT,b`)
	d = newSimpleDecoderFromReader(b)
	samples = []Sample{}
	err := readTo(d, &samples)
	if err == nil {
		t.Fatalf("Expected error from bad input, got: %+v", samples)
	}
	switch actualErr := err.(type) {
	case *csv.ParseError:
		if actualErr.Line != 3 {
			t.Fatalf("Expected csv.ParseError on line 3, got: %d", actualErr.Line)
		}
		if actualErr.Column != 2 {
			t.Fatalf("Expected csv.ParseError in column 2, got: %d", actualErr.Column)
		}
	default:
		t.Fatalf("incorrect error type: %T", err)
	}

}

func Test_readTo_Time(t *testing.T) {
	b := bytes.NewBufferString(`Foo
1970-01-01T03:01:00+03:00`)
	d := newSimpleDecoderFromReader(b)

	var samples []DateTime
	if err := readTo(d, &samples); err != nil {
		t.Fatal(err)
	}

	rt, _ := time.Parse(time.RFC3339, "1970-01-01T03:01:00+03:00")

	expected := DateTime{Foo: rt}

	if !reflect.DeepEqual(expected, samples[0]) {
		t.Fatalf("expected first sample %v, got %v", expected, samples[0])
	}
}

func Test_readTo_complex_embed(t *testing.T) {
	b := bytes.NewBufferString(`first,foo,BAR,Baz,last,abc
aa,bb,11,cc,dd,ee
ff,gg,22,hh,ii,jj`)
	d := newSimpleDecoderFromReader(b)

	var samples []SkipFieldSample
	if err := readTo(d, &samples); err != nil {
		t.Fatal(err)
	}
	if len(samples) != 2 {
		t.Fatalf("expected 2 sample instances, got %d", len(samples))
	}
	expected := SkipFieldSample{
		EmbedSample: EmbedSample{
			Qux: "aa",
			Sample: Sample{
				Foo: "bb",
				Bar: 11,
				Baz: "cc",
			},
			Quux: "dd",
		},
		Corge: "ee",
	}
	if expected != samples[0] {
		t.Fatalf("expected first sample %v, got %v", expected, samples[0])
	}
	expected = SkipFieldSample{
		EmbedSample: EmbedSample{
			Qux: "ff",
			Sample: Sample{
				Foo: "gg",
				Bar: 22,
				Baz: "hh",
			},
			Quux: "ii",
		},
		Corge: "jj",
	}
	if expected != samples[1] {
		t.Fatalf("expected first sample %v, got %v", expected, samples[1])
	}
}

func Test_readTo_embed_ptr(t *testing.T) {
	b := bytes.NewBufferString(`first,foo,BAR,Baz,last,abc
aa,bb,11,cc,dd,ee
ff,gg,22,hh,ii,jj`)
	d := newSimpleDecoderFromReader(b)
	var rows []EmbedPtrSample
	if err := readTo(d, &rows); err != nil {
		t.Fatalf(err.Error())
	}
	expected := EmbedPtrSample{
		Qux: "ff",
		Sample: &Sample{
			Foo: "gg",
			Bar: 22,
			Baz: "hh",
		},
		Quux: "ii",
	}
	if !reflect.DeepEqual(expected, rows[1]) {
		t.Fatalf("expected first sample %v, got %+v", expected, rows[1])
	}
}

func Test_readTo_slice(t *testing.T) {
	b := bytes.NewBufferString(`Slice
[]
[1, 2, 3]`)
	reader := csv.NewReader(b)
	reader.Comma = '\t'
	d := csvDecoder{reader}
	samples := []SliceSample{}
	if err := readTo(d, &samples); err != nil {
		t.Fatal(err)
	}
	expected := SliceSample{Slice: []int{}}
	if !reflect.DeepEqual(expected, samples[0]) {
		t.Fatalf("expected first sample %v, got %v", expected, samples[0].Slice)
	}
	expected = SliceSample{Slice: []int{1, 2, 3}}
	if !reflect.DeepEqual(expected, samples[1]) {
		t.Fatalf("expected second sample %v, got %v", expected, samples[1].Slice)
	}
}

func Test_readTo_array(t *testing.T) {
	b := bytes.NewBufferString(`Name,Array
empty,
short,"[1, 2]"
full,"[1, 2, 3]"`)
	d := newSimpleDecoderFromReader(b)
	samples := []ArraySample{}
	if err := readTo(d, &samples); err != nil {
		t.Fatal(err)
	}
	expected := []ArraySample{
		{Name: "empty", Array: [3]int{}},
		{Name: "short", Array: [3]int{1, 2}},
		{Name: "full", Array: [3]int{1, 2, 3}},
	}
	if !reflect.DeepEqual(expected, samples) {
		t.Fatalf("expected %v, got %v", expected, samples)
	}
}

func Test_array_round_trip(t *testing.T) {
	in := []ArraySample{{Name: "full", Array: [3]int{1, 2, 3}}}
	out, err := MarshalString(&in)
	if err != nil {
		t.Fatal(err)
	}
	var back []ArraySample
	if err := UnmarshalString(out, &back); err != nil {
		t.Fatalf("cannot unmarshal %q produced by MarshalString: %v", out, err)
	}
	if !reflect.DeepEqual(in, back) {
		t.Fatalf("expected %v, got %v", in, back)
	}
}

func Test_readTo_slice_structs(t *testing.T) {
	b := bytes.NewBufferString(`s[0].string,slice[0].f,slice[1].s,s[1].float,a[0].s,array[0].float,a[1].s,array[1].float,ints[0],ints[1],ints[2]
s1,1.1,s2,2.2,s3,3.3,s4,4.4,1,2,3`)
	d := newSimpleDecoderFromReader(b)

	var samples []SliceStructSample
	err := readTo(d, &samples)
	if err != nil {
		t.Fatalf("failed to unmarshal: %v", err)
	}

	expected := SliceStructSample{
		Slice: []SliceStruct{
			{String: "s1", Float: 1.1},
			{String: "s2", Float: 2.2},
		},
		SimpleSlice: []int{1, 2, 3},
		Array: [2]SliceStruct{
			{String: "s3", Float: 3.3},
			{String: "s4", Float: 4.4},
		},
	}

	if !reflect.DeepEqual(expected, samples[0]) {
		t.Fatalf("expected \n  sample: %v\n     got: %v", expected, samples[0])
	}
}

func TestUnmarshalSliceColumnsOutOfOrder(t *testing.T) {
	type row struct {
		ID int   `csv:"id"`
		V  []int `csv:"v" csv[]:"6"`
	}

	for _, input := range []string{
		"id,v[0],v[5]\n1,0,5\n",
		"id,v[5],v[0]\n1,5,0\n",
	} {
		var rows []row
		if err := UnmarshalString(input, &rows); err != nil {
			t.Fatalf("UnmarshalString(%q): %v", input, err)
		}
		want := []row{{ID: 1, V: []int{0, 0, 0, 0, 0, 5}}}
		if !reflect.DeepEqual(rows, want) {
			t.Errorf("UnmarshalString(%q) = %v, want %v", input, rows, want)
		}
	}
}

func Test_readTo_embed_marshal(t *testing.T) {
	b := bytes.NewBufferString(`foo
bar`)
	d := newSimpleDecoderFromReader(b)
	var rows []EmbedMarshal
	if err := readTo(d, &rows); err != nil {
		t.Fatalf(err.Error())
	}
	expected := EmbedMarshal{
		Foo: &MarshalSample{Dummy: "bar"},
	}
	if !reflect.DeepEqual(expected, rows[0]) {
		t.Fatalf("expected first sample %v, got %+v", expected, rows[1])
	}
}

func Test_readTo_embed_unmarshal_csv_with_clashing_field(t *testing.T) {
	b := bytes.NewBufferString(`Symbol,Timestamp
test,1656460798.693201614`)
	d := newSimpleDecoderFromReader(b)
	var rows []EmbedUnmarshalCSVWithClashingField
	if err := readTo(d, &rows); err != nil {
		t.Fatalf(err.Error())
	}
	expected := EmbedUnmarshalCSVWithClashingField{
		Symbol:    "test",
		Timestamp: &UnmarshalCSVSample{Timestamp: 1656460798, Nanos: 693201614},
	}
	if !reflect.DeepEqual(expected, rows[0]) {
		t.Fatalf("expected first sample %v, got %+v", expected, rows[0])
	}
}

func Test_readEach(t *testing.T) {
	b := bytes.NewBufferString(`first,foo,BAR,Baz,last,abc
aa,bb,11,cc,dd,ee
ff,gg,22,hh,ii,jj`)
	d := newSimpleDecoderFromReader(b)

	c := make(chan SkipFieldSample)
	e := make(chan error)
	var samples []SkipFieldSample
	go func() {
		if err := readEach(d, nil, c); err != nil {
			e <- err
		}
	}()
L:
	for {
		select {
		case err := <-e:
			t.Fatal(err)
		case v, ok := <-c:
			if !ok {
				break L
			}
			samples = append(samples, v)

		}
	}
	if len(samples) != 2 {
		t.Fatalf("expected 2 sample instances, got %d", len(samples))
	}
	expected := SkipFieldSample{
		EmbedSample: EmbedSample{
			Qux: "aa",
			Sample: Sample{
				Foo: "bb",
				Bar: 11,
				Baz: "cc",
			},
			Quux: "dd",
		},
		Corge: "ee",
	}
	if expected != samples[0] {
		t.Fatalf("expected first sample %v, got %v", expected, samples[0])
	}
	expected = SkipFieldSample{
		EmbedSample: EmbedSample{
			Qux: "ff",
			Sample: Sample{
				Foo: "gg",
				Bar: 22,
				Baz: "hh",
			},
			Quux: "ii",
		},
		Corge: "jj",
	}
	if expected != samples[1] {
		t.Fatalf("expected first sample %v, got %v", expected, samples[1])
	}
}

func Test_readEach_withErrorHandler(t *testing.T) {
	b := bytes.NewBufferString(`first,foo,BAR,Baz,last,abc
aa,bb,11,cc,dd,ee
ff,gg,22,hh,ii,jj
kk,ll,ab,mm,nn,oo
pp,qq,33,rr,ss,tt
`)
	d := newSimpleDecoderFromReader(b)

	// Buffer all input rows so readEach can return before we inspect the output.
	c := make(chan SkipFieldSample, 4)
	calls := 0
	err := readEach(d, func(parseError *csv.ParseError) bool {
		calls++
		if parseError.Line != 4 || parseError.Column != 3 {
			t.Fatalf("expected parse error on line 4, column 3, got %v", parseError)
		}
		return false
	}, c)
	if calls != 1 || !errors.Is(err, strconv.ErrSyntax) {
		t.Fatalf("expected one handler call and a syntax error, got %d calls and %v", calls, err)
	}

	var samples []SkipFieldSample
	for v := range c {
		samples = append(samples, v)
	}
	if len(samples) != 2 {
		t.Fatalf("expected 2 sample instances, got %d", len(samples))
	}
	expected := SkipFieldSample{
		EmbedSample: EmbedSample{
			Qux: "aa",
			Sample: Sample{
				Foo: "bb",
				Bar: 11,
				Baz: "cc",
			},
			Quux: "dd",
		},
		Corge: "ee",
	}
	if expected != samples[0] {
		t.Fatalf("expected first sample %v, got %v", expected, samples[0])
	}
	expected = SkipFieldSample{
		EmbedSample: EmbedSample{
			Qux: "ff",
			Sample: Sample{
				Foo: "gg",
				Bar: 22,
				Baz: "hh",
			},
			Quux: "ii",
		},
		Corge: "jj",
	}
	if expected != samples[1] {
		t.Fatalf("expected first sample %v, got %v", expected, samples[1])
	}
}

func Test_readEachWithoutHeaders(t *testing.T) {
	blah := 0
	sptr := ""
	b := bytes.NewBufferString(`f,1,baz,1.66,,,
e,3,b,,,,`)
	d := newSimpleDecoderFromReader(b)

	c := make(chan Sample)
	e := make(chan error)
	var samples []Sample
	go func() {
		if err := readEachWithoutHeaders(d, c); err != nil {
			e <- err
		}
	}()
L:
	for {
		select {
		case err := <-e:
			t.Fatal(err)
		case v, ok := <-c:
			if !ok {
				break L
			}
			samples = append(samples, v)

		}
	}
	if len(samples) != 2 {
		t.Fatalf("expected 2 sample instances, got %d", len(samples))
	}

	expected := Sample{Foo: "f", Bar: 1, Baz: "baz", Frop: 1.66, Blah: &blah, SPtr: &sptr}
	if !reflect.DeepEqual(expected, samples[0]) {
		t.Fatalf("expected first sample %v, got %v", expected, samples[0])
	}

	expected = Sample{Foo: "e", Bar: 3, Baz: "b", Frop: 0, Blah: &blah, SPtr: &sptr}
	if !reflect.DeepEqual(expected, samples[1]) {
		t.Fatalf("expected second sample %v, got %v", expected, samples[1])
	}
}

// Test_readEach_TypeUnmarshalCSVWithFields test that readEach works with type implementing TypeUnmarshalCSVWithFields for unmarshalling
func Test_readEach_TypeUnmarshalCSVWithFields(t *testing.T) {
	b := bytes.NewBufferString(`foo,bar,baz,frop
bb,1,cc,3.14
gg,2,hh,4`)
	d := newSimpleDecoderFromReader(b)

	c := make(chan UnmarshalCSVWithFieldsSample)
	e := make(chan error)
	var samples []UnmarshalCSVWithFieldsSample
	go func() {
		if err := readEach(d, nil, c); err != nil {
			e <- err
		}
	}()
L:
	for {
		select {
		case err := <-e:
			t.Fatal(err)
		case v, ok := <-c:
			if !ok {
				break L
			}
			samples = append(samples, v)

		}
	}
	if len(samples) != 2 {
		t.Fatalf("expected 2 sample instances, got %d", len(samples))
	}
	expected := UnmarshalCSVWithFieldsSample{
		Foo:  "bb",
		Bar:  1,
		Baz:  "cc",
		Frop: 314,
	}
	if expected != samples[0] {
		t.Fatalf("expected first sample %v, got %v", expected, samples[0])
	}
	expected = UnmarshalCSVWithFieldsSample{
		Foo:  "gg",
		Bar:  2,
		Baz:  "hh",
		Frop: 400,
	}
	if expected != samples[1] {
		t.Fatalf("expected first sample %v, got %v", expected, samples[1])
	}
}

func Test_maybeMissingStructFields(t *testing.T) {
	structTags := []fieldInfo{
		{keys: []string{"foo"}},
		{keys: []string{"bar"}},
		{keys: []string{"baz"}},
	}
	badHeaders := []string{"hi", "mom", "bacon"}
	goodHeaders := []string{"foo", "bar", "baz"}

	// no tags to match, expect no error
	if err := maybeMissingStructFields([]fieldInfo{}, goodHeaders); err != nil {
		t.Fatal(err)
	}

	// bad headers, expect an error
	if err := maybeMissingStructFields(structTags, badHeaders); err == nil {
		t.Fatal("expected an error, but no error found")
	} else if !errors.Is(err, ErrUnmatchedStructTags) {
		t.Fatal("expected ErrUnmatchedStructTags, but got a different error")
	}

	// good headers, expect no error
	if err := maybeMissingStructFields(structTags, goodHeaders); err != nil {
		t.Fatal(err)
	}

	// extra headers, but all structtags match; expect no error
	moarHeaders := append(goodHeaders, "qux", "quux", "corge", "grault")
	if err := maybeMissingStructFields(structTags, moarHeaders); err != nil {
		t.Fatal(err)
	}

	// not all structTags match, but there's plenty o' headers; expect
	// error
	mismatchedHeaders := []string{"foo", "qux", "quux", "corgi"}
	if err := maybeMissingStructFields(structTags, mismatchedHeaders); err == nil {
		t.Fatal("expected an error, but no error found")
	} else if !errors.Is(err, ErrUnmatchedStructTags) {
		t.Fatal("expected ErrUnmatchedStructTags, but got a different error")
	}
}

func Test_maybeDoubleHeaderNames(t *testing.T) {
	const input = "foo,BAR,foo\nf,1,baz\ne,3,b\n"
	decoder := func() SimpleDecoder {
		return newSimpleDecoderFromReader(strings.NewReader(input))
	}
	if err := maybeDoubleHeaderNames([]string{"foo", "BAR", "foo"}); !errors.Is(err, ErrDoubleHeaderNames) {
		t.Fatalf("expected ErrDoubleHeaderNames, got %v", err)
	}

	prevFail, prevAlign := FailIfDoubleHeaderNames, ShouldAlignDuplicateHeadersWithStructFieldOrder
	t.Cleanup(func() {
		FailIfDoubleHeaderNames = prevFail
		ShouldAlignDuplicateHeadersWithStructFieldOrder = prevAlign
	})

	for _, tc := range []struct {
		name  string
		align bool
		want  []Sample
	}{
		{"last column", false, []Sample{{Foo: "baz", Bar: 1}, {Foo: "b", Bar: 3}}},
		{"first column", true, []Sample{{Foo: "f", Bar: 1}, {Foo: "e", Bar: 3}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			FailIfDoubleHeaderNames = false
			ShouldAlignDuplicateHeadersWithStructFieldOrder = tc.align

			var rows []Sample
			if err := readTo(decoder(), &rows); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(rows, tc.want) {
				t.Errorf("readTo: got %v, want %v", rows, tc.want)
			}

			c := make(chan Sample, 2)
			if err := readEach(decoder(), nil, c); err != nil {
				t.Fatal(err)
			}
			var streamed []Sample
			for v := range c {
				streamed = append(streamed, v)
			}
			if !reflect.DeepEqual(streamed, tc.want) {
				t.Errorf("readEach: got %v, want %v", streamed, tc.want)
			}
		})
	}

	FailIfDoubleHeaderNames = true
	ShouldAlignDuplicateHeadersWithStructFieldOrder = false
	var rows []Sample
	if err := readTo(decoder(), &rows); !errors.Is(err, ErrDoubleHeaderNames) {
		t.Errorf("readTo: expected ErrDoubleHeaderNames, got %v", err)
	}
	c := make(chan Sample, 2)
	if err := readEach(decoder(), nil, c); !errors.Is(err, ErrDoubleHeaderNames) {
		t.Errorf("readEach: expected ErrDoubleHeaderNames, got %v", err)
	}
	if len(c) != 0 {
		t.Errorf("readEach sent %d rows before rejecting duplicate headers", len(c))
	}
}

func TestUnmarshalToCallback(t *testing.T) {
	b := bytes.NewBufferString(`first,foo,BAR,Baz,last,abc
aa,bb,11,cc,dd,ee
ff,gg,22,hh,ii,jj`)
	var samples []SkipFieldSample
	if err := UnmarshalBytesToCallback(b.Bytes(), func(s SkipFieldSample) {
		samples = append(samples, s)
	}); err != nil {
		t.Fatal(err)
	}
	if len(samples) != 2 {
		t.Fatalf("expected 2 sample instances, got %d", len(samples))
	}
	expected := SkipFieldSample{
		EmbedSample: EmbedSample{
			Qux: "aa",
			Sample: Sample{
				Foo: "bb",
				Bar: 11,
				Baz: "cc",
			},
			Quux: "dd",
		},
		Corge: "ee",
	}
	if expected != samples[0] {
		t.Fatalf("expected first sample %v, got %v", expected, samples[0])
	}
	expected = SkipFieldSample{
		EmbedSample: EmbedSample{
			Qux: "ff",
			Sample: Sample{
				Foo: "gg",
				Bar: 22,
				Baz: "hh",
			},
			Quux: "ii",
		},
		Corge: "jj",
	}
	if expected != samples[1] {
		t.Fatalf("expected first sample %v, got %v", expected, samples[1])
	}
}

func TestUnmarshalToCallbackWithoutHeaders(t *testing.T) {
	var got []Sample
	err := UnmarshalToCallbackWithoutHeaders(strings.NewReader("\"first, row\",1\nsecond,2\n"), func(row *Sample) {
		got = append(got, *row)
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []Sample{{Foo: "first, row", Bar: 1}, {Foo: "second", Bar: 2}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestUnmarshalToCallbackWithoutHeadersErrors(t *testing.T) {
	calls := 0
	countRow := func(Sample) { calls++ }
	err := UnmarshalToCallbackWithoutHeaders(strings.NewReader(""), countRow)
	if !errors.Is(err, ErrEmptyCSVFile) || calls != 0 {
		t.Fatalf("empty input: got %v and %d calls", err, calls)
	}

	err = UnmarshalToCallbackWithoutHeaders(strings.NewReader("first,1\nsecond,invalid\n"), countRow)
	var parseErr *csv.ParseError
	if !errors.As(err, &parseErr) || !errors.Is(err, strconv.ErrSyntax) || parseErr.Line != 2 || calls != 1 {
		t.Fatalf("second record: got %v and %d calls", err, calls)
	}

	stop := errors.New("stop")
	calls = 0
	err = UnmarshalToCallbackWithoutHeaders(strings.NewReader("first,1\nsecond,2\nthird,invalid\n"), func(Sample) error {
		calls++
		return stop
	})
	if err != stop || calls != 1 {
		t.Fatalf("callback error: got %v and %d calls", err, calls)
	}
}

// TestRenamedTypes tests for unmarshaling functions on redefined basic types.
func TestRenamedTypesUnmarshal(t *testing.T) {
	// Set different csv field separator to enable comma in floats
	SetCSVReader(func(in io.Reader) CSVReader {
		csvin := csv.NewReader(in)
		csvin.Comma = ';'
		return csvin
	})

	b := bytes.NewBufferString(`foo;bar
1,4;1.5
2,3;2.4`)
	d := newSimpleDecoderFromReader(b)
	var samples []RenamedSample

	// Switch back to default for tests executed after this
	defer SetCSVReader(DefaultCSVReader)

	if err := readTo(d, &samples); err != nil {
		t.Fatal(err)
	}
	if samples[0].RenamedFloatUnmarshaler != 1.4 {
		t.Fatalf("Parsed float value wrong for renamed float64 type. Expected 1.4, got %v.", samples[0].RenamedFloatUnmarshaler)
	}
	if samples[0].RenamedFloatDefault != 1.5 {
		t.Fatalf("Parsed float value wrong for renamed float64 type without an explicit unmarshaler function. Expected 1.5, got %v.", samples[0].RenamedFloatDefault)
	}

	// Test that errors raised by UnmarshalCSV are correctly reported
	b = bytes.NewBufferString(`foo;bar
4.2;2.4`)
	d = newSimpleDecoderFromReader(b)
	samples = samples[:0]
	if perr, _ := readTo(d, &samples).(*csv.ParseError); perr == nil {
		t.Fatalf("Expected ParseError, got nil.")
	} else if _, ok := perr.Err.(UnmarshalError); !ok {
		t.Fatalf("Expected UnmarshalError, got %v", perr.Err)
	}
}

func (rf *RenamedFloat64Unmarshaler) UnmarshalCSV(csv string) (err error) {
	// Purely for testing purposes: Raise error on specific string
	if csv == "4.2" {
		return UnmarshalError{"Test error: Invalid float 4.2"}
	}

	// Convert , to . before parsing to create valid float strings
	converted := strings.Replace(csv, ",", ".", -1)
	var f float64
	if f, err = strconv.ParseFloat(converted, 64); err != nil {
		return err
	}
	*rf = RenamedFloat64Unmarshaler(f)
	return nil
}

// TestUnmarshalCSVWithFields test that the TestUnmarshalCSVWithFields interface to unmarshal all the fields works
func TestUnmarshalCSVWithFields(t *testing.T) {
	b := []byte(`foo,bar,baz,frop
bar,1,zip,3.14
baz,2,zap,4.00`)
	var samples []UnmarshalCSVWithFieldsSample
	err := UnmarshalBytes(b, &samples)
	if err != nil {
		t.Fatalf("UnmarshalCSVWithFields() -> UnmarshalBytes() %v", err)
	}

	tests := []struct {
		name     string
		index    int
		wantFoo  string
		wantBar  int
		wantBaz  string
		wantFrop float64
	}{
		{
			name:     "should validate index 0",
			index:    0,
			wantFoo:  "bar",
			wantBar:  1,
			wantBaz:  "zip",
			wantFrop: 314,
		},
		{
			name:     "should validate index 1",
			index:    1,
			wantFoo:  "baz",
			wantBar:  2,
			wantBaz:  "zap",
			wantFrop: 400,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if samples[tt.index].Foo != tt.wantFoo {
				t.Fatalf("UnmarshalCSVWithFields() Index %d Foo expected %v got %v", tt.index, tt.wantFoo, samples[tt.index].Foo)
			}

			if samples[tt.index].Bar != tt.wantBar {
				t.Fatalf("UnmarshalCSVWithFields() Index %d Bar expected %v got %v", tt.index, tt.wantBar, samples[tt.index].Bar)
			}

			if samples[tt.index].Baz != tt.wantBaz {
				t.Fatalf("UnmarshalCSVWithFields() Index %d Baz expected %v got %v", tt.index, tt.wantBaz, samples[tt.index].Baz)
			}

			if samples[tt.index].Frop != tt.wantFrop {
				t.Fatalf("UnmarshalCSVWithFields() Index %d Frop expected %v got %v", tt.index, tt.wantFrop, samples[tt.index].Frop)
			}

		})
	}
}

func (u *UnmarshalCSVWithFieldsSample) UnmarshalCSVWithFields(key, value string) error {
	switch key {
	case "foo":
		u.Foo = value
	case "bar":
		i, err := strconv.Atoi(value)
		if err != nil {
			return err
		}
		u.Bar = i
	case "baz":
		u.Baz = value
	case "frop":
		f, err := strconv.ParseFloat(value, 64)
		if err != nil {
			return err
		}
		u.Frop = f * 100
	}
	return nil
}

type UnmarshalError struct {
	msg string
}

func (e UnmarshalError) Error() string {
	return e.msg
}

// TestUnmarshalCSVWithFieldsNoTags test that the TypeUnmarshalCSVWithFields interface works for types without matching csv tags (or no csv tags at all)
func TestUnmarshalCSVWithFieldsNoTags(t *testing.T) {
	b := []byte(`foo,bar,baz,frop
bar,1,zip,3.14
baz,2,zap,4.00`)
	var samples []NoTagsSample
	err := UnmarshalBytes(b, &samples)
	if err != nil {
		t.Fatalf("UnmarshalCSVWithFields() -> UnmarshalBytes() %v", err)
	}

	if len(samples) != 2 {
		t.Fatalf("expected 2 sample instances, got %d", len(samples))
	}

	if len(samples[0].Fields) != 4 {
		t.Fatalf("expected 4 sample fields in map, got %d", len(samples[0].Fields))
	}

	checkFieldMap := func(expected map[string]string, actual map[string]string) {
		for expectedKey, expectedValue := range expected {
			if sampleValue, ok := actual[expectedKey]; ok {
				if sampleValue != expectedValue {
					t.Fatalf("expected %s key in map to have %s value, got %s", expectedKey, expectedValue, sampleValue)
				}
			} else {
				t.Fatalf("expected map to have key %s", expectedKey)
			}
		}
	}

	expectedFields := map[string]string{
		"foo":  "bar",
		"bar":  "1",
		"baz":  "zip",
		"frop": "3.14",
	}
	checkFieldMap(expectedFields, samples[0].Fields)

	expectedFields = map[string]string{
		"foo":  "baz",
		"bar":  "2",
		"baz":  "zap",
		"frop": "4.00",
	}
	checkFieldMap(expectedFields, samples[1].Fields)
}

func (u *NoTagsSample) UnmarshalCSVWithFields(key, value string) error {
	if u.Fields == nil {
		u.Fields = map[string]string{}
	}
	u.Fields[key] = value
	return nil
}

func TestMultipleStructTags(t *testing.T) {
	b := bytes.NewBufferString(`foo,BAR,Baz
e,3,b`)
	d := newSimpleDecoderFromReader(b)

	var samples []MultiTagSample
	if err := readTo(d, &samples); err != nil {
		t.Fatal(err)
	}
	if samples[0].Foo != "b" {
		t.Fatalf("expected second tag value 'b' in multi tag struct field, got %v", samples[0].Foo)
	}

	b = bytes.NewBufferString(`foo,BAR
e,3`)
	d = newSimpleDecoderFromReader(b)

	if err := readTo(d, &samples); err != nil {
		t.Fatal(err)
	}
	if samples[0].Foo != "e" {
		t.Fatalf("wrong value in multi tag struct field, expected 'e', got %v", samples[0].Foo)
	}

	b = bytes.NewBufferString(`BAR,Baz
3,b`)
	d = newSimpleDecoderFromReader(b)

	if err := readTo(d, &samples); err != nil {
		t.Fatal(err)
	}
	if samples[0].Foo != "b" {
		t.Fatal("wrong value in multi tag struct field")
	}
}

func TestStructTagSeparator(t *testing.T) {
	b := bytes.NewBufferString(`foo,BAR,Baz
e,3,b`)
	d := newSimpleDecoderFromReader(b)

	defaultTagSeparator := TagSeparator
	TagSeparator = "|"
	defer func() {
		TagSeparator = defaultTagSeparator
	}()

	var samples []TagSeparatorSample
	if err := readTo(d, &samples); err != nil {
		t.Fatal(err)
	}

	if samples[0].Foo != "b" {
		t.Fatal("expected second tag value in multi tag struct field.")
	}
}

func TestCustomTag(t *testing.T) {
	b := bytes.NewBufferString(`foo,BAR
e,3`)
	d := newSimpleDecoderFromReader(b)

	defaultTagName := TagName
	TagName = "custom"
	defer func() {
		TagName = defaultTagName
	}()

	var samples []CustomTagSample
	if err := readTo(d, &samples); err != nil {
		t.Fatal(err)
	}

	if samples[0].Foo != "e" {
		t.Fatal("wrong value in custom tag struct field")
	}
}

func TestCSVToMap(t *testing.T) {
	b := bytes.NewBufferString(`foo,BAR
4,Jose
2,Daniel
5,Vincent`)
	m, err := CSVToMap(bytes.NewReader(b.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if m["4"] != "Jose" {
		t.Fatal("Expected Jose got", m["4"])
	}
	if m["2"] != "Daniel" {
		t.Fatal("Expected Daniel got", m["2"])
	}
	if m["5"] != "Vincent" {
		t.Fatal("Expected Vincent got", m["5"])
	}

	b = bytes.NewBufferString(`foo,BAR,Baz
e,3,b`)
	_, err = CSVToMap(bytes.NewReader(b.Bytes()))
	if err == nil {
		t.Fatal("Something went wrong")
	}
	b = bytes.NewBufferString(`foo
e`)
	_, err = CSVToMap(bytes.NewReader(b.Bytes()))
	if err == nil {
		t.Fatal("Something went wrong")
	}
}

func TestCSVToMaps(t *testing.T) {
	defer SetCSVReader(DefaultCSVReader)
	type item struct {
		setupReader func()
		csv         *bytes.Buffer
	}
	data := []item{
		{
			setupReader: func() {},
			csv: bytes.NewBufferString(`foo,BAR,Baz
4,Jose,42
2,Daniel,21
5,Vincent,84`,
			),
		},
		{
			setupReader: func() {
				SetCSVReader(func(in io.Reader) CSVReader {
					r := csv.NewReader(in)
					_, err := r.Read()
					if err != nil {
						t.Fatal(err)
					}
					return r
				})
			},
			csv: bytes.NewBufferString((`,,
foo,BAR,Baz
4,Jose,42
2,Daniel,21
5,Vincent,84`),
			),
		},
	}

	for _, b := range data {
		b.setupReader()
		m, err := CSVToMaps(bytes.NewReader(b.csv.Bytes()))
		if err != nil {
			t.Fatal(err)
		}
		firstRecord := m[0]
		if firstRecord["foo"] != "4" {
			t.Fatal("Expected 4 got", firstRecord["foo"])
		}
		if firstRecord["BAR"] != "Jose" {
			t.Fatal("Expected Jose got", firstRecord["BAR"])
		}
		if firstRecord["Baz"] != "42" {
			t.Fatal("Expected 42 got", firstRecord["Baz"])
		}
		secondRecord := m[1]
		if secondRecord["foo"] != "2" {
			t.Fatal("Expected 2 got", secondRecord["foo"])
		}
		if secondRecord["BAR"] != "Daniel" {
			t.Fatal("Expected Daniel got", secondRecord["BAR"])
		}
		if secondRecord["Baz"] != "21" {
			t.Fatal("Expected 21 got", secondRecord["Baz"])
		}
		thirdRecord := m[2]
		if thirdRecord["foo"] != "5" {
			t.Fatal("Expected 5 got", thirdRecord["foo"])
		}
		if thirdRecord["BAR"] != "Vincent" {
			t.Fatal("Expected Vincent got", thirdRecord["BAR"])
		}
		if thirdRecord["Baz"] != "84" {
			t.Fatal("Expected 84 got", thirdRecord["Baz"])
		}
	}
}

type trimDecoder struct {
	csvReader CSVReader
}

func (c *trimDecoder) GetCSVRow() ([]string, error) {
	recoder, err := c.csvReader.Read()
	for i, r := range recoder {
		recoder[i] = strings.TrimRight(r, " ")
	}
	return recoder, err
}

func (c *trimDecoder) GetCSVRows() ([][]string, error) {
	records := [][]string{}
	for {
		record, err := c.GetCSVRow()
		if err == io.EOF {
			break
		} else if err != nil {
			return nil, err
		}
		records = append(records, record)
	}
	return records, nil
}

func TestUnmarshalToDecoder(t *testing.T) {
	blah := 0
	sptr := "*string"
	sptr2 := ""
	b := bytes.NewBufferString(`foo,BAR,Baz,Blah,SPtr
f,1,baz,,        *string
e,3,b,,                            `)

	var samples []Sample
	if err := UnmarshalDecoderToCallback(&trimDecoder{LazyCSVReader(b)}, func(s Sample) {
		samples = append(samples, s)
	}); err != nil {
		t.Fatal(err)
	}
	if len(samples) != 2 {
		t.Fatalf("expected 2 sample instances, got %d", len(samples))
	}

	expected := Sample{Foo: "f", Bar: 1, Baz: "baz", Blah: &blah, SPtr: &sptr}
	if !reflect.DeepEqual(expected, samples[0]) {
		t.Fatalf("expected first sample %v, got %v", expected, samples[0])
	}

	expected = Sample{Foo: "e", Bar: 3, Baz: "b", Blah: &blah, SPtr: &sptr2}
	if !reflect.DeepEqual(expected, samples[1]) {
		t.Fatalf("expected second sample %v, got %v", expected, samples[1])
	}
}

func TestUnmarshalWithoutHeader(t *testing.T) {
	blah := 0
	sptr := ""
	b := bytes.NewBufferString(`f,1,baz,1.66,,,
e,3,b,,,,`)
	d := newSimpleDecoderFromReader(b)

	var samples []Sample
	if err := readToWithoutHeaders(d, &samples); err != nil {
		t.Fatal(err)
	}

	expected := Sample{Foo: "f", Bar: 1, Baz: "baz", Frop: 1.66, Blah: &blah, SPtr: &sptr}
	if !reflect.DeepEqual(expected, samples[0]) {
		t.Fatalf("expected first sample %v, got %v", expected, samples[0])
	}

	expected = Sample{Foo: "e", Bar: 3, Baz: "b", Frop: 0, Blah: &blah, SPtr: &sptr}
	if !reflect.DeepEqual(expected, samples[1]) {
		t.Fatalf("expected second sample %v, got %v", expected, samples[1])
	}
}

func TestUnmarshalCSVWithoutHeaders(t *testing.T) {
	// tsv input to test custom csv reader
	b := []byte("f\t1\tbaz\ne\t3\tblorp")
	r := bytes.NewReader(b)
	csvReader := csv.NewReader(r)
	csvReader.Comma = '\t'

	var samples []Sample
	if err := UnmarshalCSVWithoutHeaders(csvReader, &samples); err != nil {
		t.Fatal(err)
	}

	expected := Sample{Foo: "f", Bar: 1, Baz: "baz"}
	if !reflect.DeepEqual(expected, samples[0]) {
		t.Fatalf("expected first sample %v, got %v", expected, samples[0])
	}
	expected = Sample{Foo: "e", Bar: 3, Baz: "blorp"}
	if !reflect.DeepEqual(expected, samples[1]) {
		t.Fatalf("expected second sample %v, got %v", expected, samples[1])
	}
}

func TestUnmarshalToChanWithoutHeadersColumns(t *testing.T) {
	type row struct {
		Name    string `csv:"name"`
		Count   int    `csv:"count"`
		Ignored string `csv:"-"`
	}
	type details struct {
		Count int `csv:"count"`
	}
	type nestedRow struct {
		Name    string   `csv:"name"`
		Details *details `csv:"details"`
	}
	tests := []struct {
		name    string
		input   string
		channel interface{}
		want    interface{}
	}{
		{
			name:    "value records with extra columns",
			input:   "first,1,ignored\nsecond,2,also ignored\n",
			channel: make(chan row, 2),
			want:    []row{{Name: "first", Count: 1}, {Name: "second", Count: 2}},
		},
		{
			name:    "pointer records with several extra columns",
			input:   "first,1,ignored,not a number\nsecond,2,ignored,\n",
			channel: make(chan *row, 2),
			want:    []*row{{Name: "first", Count: 1}, {Name: "second", Count: 2}},
		},
		{
			name:    "nested pointer fields with extra columns",
			input:   "first,1,ignored\nsecond,2,also ignored\n",
			channel: make(chan nestedRow, 2),
			want: []nestedRow{
				{Name: "first", Details: &details{Count: 1}},
				{Name: "second", Details: &details{Count: 2}},
			},
		},
		{
			name:    "quoted extra column",
			input:   "first,1,\"ignored,too\"\n",
			channel: make(chan row, 1),
			want:    []row{{Name: "first", Count: 1}},
		},
		{
			name:    "matching columns",
			input:   "first,1\n",
			channel: make(chan row, 1),
			want:    []row{{Name: "first", Count: 1}},
		},
		{
			name:    "fewer columns",
			input:   "first\n",
			channel: make(chan row, 1),
			want:    []row{{Name: "first"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			defer func() {
				if p := recover(); p != nil {
					t.Fatalf("headerless channel decoding panicked: %v", p)
				}
			}()
			channel := reflect.ValueOf(tt.channel)
			batch := reflect.New(reflect.SliceOf(channel.Type().Elem()))
			if err := UnmarshalWithoutHeaders(strings.NewReader(tt.input), batch.Interface()); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(batch.Elem().Interface(), tt.want) {
				t.Fatalf("batch records: got %#v, want %#v", batch.Elem().Interface(), tt.want)
			}
			if err := UnmarshalToChanWithoutHeaders(strings.NewReader(tt.input), tt.channel); err != nil {
				t.Fatal(err)
			}
			got := reflect.MakeSlice(batch.Elem().Type(), 0, channel.Len())
			for {
				value, ok := channel.Recv()
				if !ok {
					break
				}
				got = reflect.Append(got, value)
			}
			if !reflect.DeepEqual(got.Interface(), tt.want) {
				t.Fatalf("channel records: got %#v, want %#v", got.Interface(), tt.want)
			}
		})
	}
}

func TestConversionErrorLocation(t *testing.T) {
	type row struct {
		Name  string
		Count int
	}
	const data = "first,1\nsecond,bad\n"
	const input = "Name,Count\n" + data

	for _, test := range []struct {
		name string
		line int
		run  func() error
	}{
		{"slice", 3, func() error {
			var rows []row
			return UnmarshalString(input, &rows)
		}},
		{"channel", 3, func() error {
			return UnmarshalStringToChan(input, make(chan row, 2))
		}},
		{"slice without headers", 2, func() error {
			var rows []row
			return UnmarshalWithoutHeaders(strings.NewReader(data), &rows)
		}},
		{"channel without headers", 2, func() error {
			return UnmarshalToChanWithoutHeaders(strings.NewReader(data), make(chan row, 2))
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := test.run()
			var pe *csv.ParseError
			if !errors.As(err, &pe) || !errors.Is(err, strconv.ErrSyntax) {
				t.Fatalf("expected a conversion error, got %v", err)
			}
			if pe.StartLine != test.line || pe.Line != test.line || pe.Column != 2 {
				t.Fatalf("expected record %d, field 2, got %v", test.line, pe)
			}
		})
	}
}

func TestUnmarshalToChanWithoutHeadersErrors(t *testing.T) {
	type row struct {
		Name  string `csv:"name"`
		Count int    `csv:"count"`
	}
	for _, tt := range []struct {
		name    string
		input   string
		wantErr error
		want    []row
	}{
		{
			name:    "conversion error",
			input:   "first,not a number,ignored\n",
			wantErr: strconv.ErrSyntax,
		},
		{
			name:    "reader error after a valid record",
			input:   "first,1,ignored\nsecond,2\n",
			wantErr: csv.ErrFieldCount,
			want:    []row{{Name: "first", Count: 1}},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			channel := make(chan row, 2)
			err := UnmarshalToChanWithoutHeaders(strings.NewReader(tt.input), channel)
			if _, ok := err.(*csv.ParseError); !ok {
				t.Fatalf("got error %v, want *csv.ParseError", err)
			}
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("got error %v, want %v", err, tt.wantErr)
			}
			var got []row
			for value := range channel {
				got = append(got, value)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("records before error: got %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestDecodeDefaultValues(t *testing.T) {
	type defaultValueStruct struct {
		Foo string `csv:"foo,default=x"`
		Bar int    `csv:"bar,default=42"`
	}
	b := bytes.NewBufferString(`foo,bar
,
`)
	var out []defaultValueStruct
	if err := Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}

	expected := defaultValueStruct{
		Foo: "x",
		Bar: 42,
	}
	if !reflect.DeepEqual(expected, out[0]) {
		t.Fatalf("expected second sample %v, got %v", expected, out[0])
	}
}

func TestDecodePartialKeys(t *testing.T) {
	type defaultValueStruct struct {
		Foo string `csv:"foo,partial"`
		Bar int    `csv:"bar,partial"`
	}
	b := bytes.NewBufferString(`foolo,ambar
x,42
`)
	var out []defaultValueStruct
	if err := Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}

	expected := defaultValueStruct{
		Foo: "x",
		Bar: 42,
	}
	if !reflect.DeepEqual(expected, out[0]) {
		t.Fatalf("expected second sample %v, got %v", expected, out[0])
	}
}

func TestPartialKeyLeavesColumnsOfOtherFields(t *testing.T) {
	type partialFirst struct {
		Name     string `csv:"name,partial"`
		LastName string `csv:"last_name"`
	}
	type partialLast struct {
		LastName string `csv:"last_name"`
		Name     string `csv:"name,partial"`
	}
	for _, header := range []string{
		"name (en),last_name",
		"name (en), last_name ",
		"name (en),\u200Blast_name",
		"name,last_name",
	} {
		content := header + "\nAnn,Lee\n"

		var first []partialFirst
		if err := UnmarshalString(content, &first); err != nil {
			t.Fatal(err)
		}
		if want := []partialFirst{{Name: "Ann", LastName: "Lee"}}; !reflect.DeepEqual(first, want) {
			t.Errorf("%q: got %+v, want %+v", header, first, want)
		}

		var last []partialLast
		if err := UnmarshalString(content, &last); err != nil {
			t.Fatal(err)
		}
		if want := []partialLast{{Name: "Ann", LastName: "Lee"}}; !reflect.DeepEqual(last, want) {
			t.Errorf("%q: got %+v, want %+v", header, last, want)
		}

		var rows []partialFirst
		if err := UnmarshalStringToCallback(content, func(row partialFirst) { rows = append(rows, row) }); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(rows, first) {
			t.Errorf("%q: callback got %+v, want %+v", header, rows, first)
		}

		um, err := NewUnmarshaller(csv.NewReader(strings.NewReader(content)), partialFirst{})
		if err != nil {
			t.Fatal(err)
		}
		row, err := um.Read()
		if err != nil {
			t.Fatal(err)
		}
		if want := (partialFirst{Name: "Ann", LastName: "Lee"}); row != want {
			t.Errorf("%q: Unmarshaller got %+v, want %+v", header, row, want)
		}
	}
}

func TestPartialKeyWithAlignedDuplicateHeaders(t *testing.T) {
	ShouldAlignDuplicateHeadersWithStructFieldOrder = true
	defer func() { ShouldAlignDuplicateHeadersWithStructFieldOrder = false }()

	type row struct {
		Partial string `csv:"name,partial"`
		First   string `csv:"last_name"`
		Second  string `csv:"last_name"`
	}
	var rows []row
	if err := UnmarshalString("last_name,last_name,last_name\n1,2,3\n", &rows); err != nil {
		t.Fatal(err)
	}
	if want := []row{{Partial: "3", First: "1", Second: "2"}}; !reflect.DeepEqual(rows, want) {
		t.Errorf("got %+v, want %+v", rows, want)
	}
}

func TestTrimTagWhitespace(t *testing.T) {
	type whiteSpaceOptionStruct struct {
		Foo *string `csv:"foo, omitempty"`
		Bar int     `csv:"bar, default=13 "`
	}
	var out []whiteSpaceOptionStruct
	b := bytes.NewBufferString(`foo,bar
,`)
	if err := Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	expected := whiteSpaceOptionStruct{
		Foo: nil,
		Bar: 13,
	}

	if !reflect.DeepEqual(expected, out[0]) {
		t.Fatalf("expected sample %v, got %v", expected, out[0])
	}
}

func TestUnmarshalCSVToMap(t *testing.T) {
	b := []byte(`line	tokens
10	["PRINT", "\"Hello map!\""]
20	["GOTO", "10"]`)
	r := bytes.NewReader(b)
	csvReader := csv.NewReader(r)
	csvReader.LazyQuotes = true
	csvReader.Comma = '\t'

	var sample map[int][]string
	if err := UnmarshalCSVToMap(csvReader, &sample); err != nil {
		t.Fatal(err)
	}

	expected := map[int][]string{
		10: {"PRINT", "\"Hello map!\""},
		20: {"GOTO", "10"},
	}
	if !reflect.DeepEqual(expected, sample) {
		t.Fatalf("expected %v, got %v", expected, sample)
	}
}

func TestUnmarshalCSVToMapEmptyCell(t *testing.T) {
	unmarshal := func(out interface{}) error {
		return UnmarshalCSVToMap(csv.NewReader(strings.NewReader("name,value\na,\nb,1\n")), out)
	}

	var bools map[string]bool
	if err := unmarshal(&bools); err != nil {
		t.Fatal(err)
	}
	if want := (map[string]bool{"a": false, "b": true}); !reflect.DeepEqual(want, bools) {
		t.Fatalf("expected %v, got %v", want, bools)
	}

	// Pointers behave as in struct fields: an empty bool is nil, an empty int is 0.
	var boolPointers map[string]*bool
	if err := unmarshal(&boolPointers); err != nil {
		t.Fatal(err)
	}
	yes := true
	if want := (map[string]*bool{"a": nil, "b": &yes}); !reflect.DeepEqual(want, boolPointers) {
		t.Fatalf("expected %v, got %v", want, boolPointers)
	}

	var intPointers map[string]*int
	if err := unmarshal(&intPointers); err != nil {
		t.Fatal(err)
	}
	zero, one := 0, 1
	if want := (map[string]*int{"a": &zero, "b": &one}); !reflect.DeepEqual(want, intPointers) {
		t.Fatalf("expected %v, got %v", want, intPointers)
	}

	// time.Time rejects an empty cell, also in a struct field.
	var times map[string]time.Time
	if err := unmarshal(&times); err == nil {
		t.Fatal("expected an error for an empty time.Time")
	}
}

func BenchmarkCSVToMap(b *testing.B) {
	bufstring := bytes.NewBufferString(`foo,BAR
4,Jose
2,Daniel
5,Vincent`)
	for n := 0; n < b.N; n++ {
		_, err := CSVToMap(bytes.NewReader(bufstring.Bytes()))
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkUnmarshalCSVToMap(b *testing.B) {
	bufstring := []byte(`foo,BAR
4,Jose
2,Daniel
5,Vincent`)
	for n := 0; n < b.N; n++ {
		var sample map[string]string
		r := bytes.NewReader(bufstring)
		d := csv.NewReader(r)
		err := UnmarshalCSVToMap(d, &sample)
		if err != nil {
			b.Fatal(err)
		}
	}
}

func Test_readTo_nested_struct(t *testing.T) {
	b := bytes.NewBufferString(`one.boolField1,one.stringField2,two.boolField1,two.stringField2,three.boolField1,three.stringField2
false,email_one,true,email_two,false,email_three`)
	d := newSimpleDecoderFromReader(b)

	var samples []NestedSample
	err := readTo(d, &samples)
	if err != nil {
		t.Fatalf("failed to unmarshal: %v", err)
	}

	expected := []NestedSample{
		{
			Inner1: InnerStruct{
				BoolIgnoreField0: false,
				BoolField1:       false,
				StringField2:     "email_one",
			},
			Inner2: InnerStruct{
				BoolIgnoreField0: false,
				BoolField1:       true,
				StringField2:     "email_two",
			},
			Inner3: NestedEmbedSample{InnerStruct{
				BoolIgnoreField0: false,
				BoolField1:       false,
				StringField2:     "email_three",
			}},
		},
	}

	if !reflect.DeepEqual(expected, samples) {
		t.Fatalf("expected \n  sample: %v\n     got: %v", expected, samples)
	}
}

func Test_readTo_inline_nested_struct(t *testing.T) {
	b := bytes.NewBufferString("a,b,x\n1,2,3")
	d := newSimpleDecoderFromReader(b)

	var samples []InlineFooSample
	if err := readTo(d, &samples); err != nil {
		t.Fatalf("failed to unmarshal: %v", err)
	}

	expected := []InlineFooSample{{Bar: InlineBar{A: 1, B: 2}, X: 3}}
	if !reflect.DeepEqual(expected, samples) {
		t.Fatalf("expected \n  sample: %v\n     got: %v", expected, samples)
	}
}

func TestUnmarshalZeroPaddedNumbers(t *testing.T) {
	type row struct {
		Name  string `csv:"name"`
		Code  int    `csv:"code"`
		Count uint   `csv:"count"`
	}

	in := "name,code,count\n" +
		"a,08,08\n" +
		"b,09,09\n" +
		"c,010,010\n" +
		"d,007,007\n"

	var got []row
	if err := UnmarshalString(in, &got); err != nil {
		t.Fatalf("UnmarshalString failed on zero-padded numbers: %s", err)
	}

	want := []row{
		{Name: "a", Code: 8, Count: 8},
		{Name: "b", Code: 9, Count: 9},
		{Name: "c", Code: 10, Count: 10},
		{Name: "d", Code: 7, Count: 7},
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("UnmarshalString returned %+v, want %+v", got, want)
	}
}

type nestedOmitChild struct {
	Value string `csv:"value,omitempty" json:"value,omitempty"`
}

type nestedOmitRecord struct {
	Child *nestedOmitChild `csv:"child,omitempty" json:"child,omitempty"`
}

func TestUnmarshalNumberOutOfRange(t *testing.T) {
	type smallInt int8
	type row struct {
		I8  int8     `csv:"i8"`
		U8  uint8    `csv:"u8"`
		I16 *int16   `csv:"i16"`
		F32 float32  `csv:"f32"`
		SI  smallInt `csv:"si"`
	}

	var ok []row
	if err := UnmarshalString("i8,u8,i16,f32,si\n-128,255,32767,1.5,127\n", &ok); err != nil {
		t.Fatalf("UnmarshalString failed on in-range values: %s", err)
	}
	if ok[0].I8 != -128 || ok[0].U8 != 255 || *ok[0].I16 != 32767 || ok[0].F32 != 1.5 || ok[0].SI != 127 {
		t.Errorf("UnmarshalString returned %+v", ok[0])
	}

	for _, in := range []string{
		"i8,u8,i16,f32,si\n300,0,0,0,0\n",
		"i8,u8,i16,f32,si\n-129,0,0,0,0\n",
		"i8,u8,i16,f32,si\n0,256,0,0,0\n",
		"i8,u8,i16,f32,si\n0,0,40000,0,0\n",
		"i8,u8,i16,f32,si\n0,0,0,1e39,0\n",
		"i8,u8,i16,f32,si\n0,0,0,0,128\n",
	} {
		var got []row
		err := UnmarshalString(in, &got)
		if !errors.Is(err, strconv.ErrRange) {
			t.Errorf("UnmarshalString(%q) returned %+v, %v; want a range error", in, got, err)
		}
	}
}

func TestUnmarshalNestedPointerOmitEmpty(t *testing.T) {
	input := []*nestedOmitRecord{{Child: &nestedOmitChild{Value: "present"}}}
	encoded, err := MarshalString(input)
	if err != nil {
		t.Fatal(err)
	}
	var output []*nestedOmitRecord
	if err := UnmarshalString(encoded, &output); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(input, output) {
		t.Fatalf("round trip: got %#v, want %#v", output, input)
	}
}

func TestNestedPointerDecodeEntryPoints(t *testing.T) {
	input := "child.value\npresent\n"
	for _, name := range []string{"slice", "without-headers", "channel", "channel-without-headers", "callback"} {
		t.Run(name, func(t *testing.T) {
			var output []*nestedOmitRecord
			var err error
			switch name {
			case "slice":
				err = UnmarshalString(input, &output)
			case "without-headers":
				err = UnmarshalWithoutHeaders(strings.NewReader("present\n"), &output)
			case "channel", "channel-without-headers":
				channel := make(chan *nestedOmitRecord, 1)
				if name == "channel" {
					err = UnmarshalToChan(strings.NewReader(input), channel)
				} else {
					err = UnmarshalToChanWithoutHeaders(strings.NewReader("present\n"), channel)
				}
				for record := range channel {
					output = append(output, record)
				}
			case "callback":
				err = UnmarshalToCallback(strings.NewReader(input), func(record *nestedOmitRecord) {
					output = append(output, record)
				})
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(output) != 1 || output[0].Child == nil || output[0].Child.Value != "present" {
				t.Fatalf("incorrect nested output: %#v", output)
			}
		})
	}
}

func TestNestedPointerLeafOmission(t *testing.T) {
	type child struct {
		Value string  `csv:"value,omitempty"`
		Empty *string `csv:"empty,omitempty"`
	}
	type middle struct {
		Child *child `csv:"child,omitempty"`
	}
	type record struct {
		Middle *middle `csv:"middle,omitempty"`
	}
	var output []record
	if err := UnmarshalString("middle.child.value,middle.child.empty\npresent,\n", &output); err != nil {
		t.Fatal(err)
	}
	if output[0].Middle.Child.Value != "present" || output[0].Middle.Child.Empty != nil {
		t.Fatalf("leaf omission changed: %#v", output[0].Middle.Child)
	}
}

func TestEmptyBooleanPointerDecodesAsNil(t *testing.T) {
	type record struct {
		Name     string `csv:"name"`
		Optional *bool  `csv:"optional"`
	}
	var output []record
	if err := UnmarshalString("name,optional\nempty,\ntrue,true\nfalse,false\n", &output); err != nil {
		t.Fatal(err)
	}
	if len(output) != 3 || output[0].Optional != nil || output[1].Optional == nil || !*output[1].Optional || output[2].Optional == nil || *output[2].Optional {
		t.Fatalf("unexpected nullable booleans: %#v", output)
	}
}

func TestUnmarshalEmptyCellLeavesTimePointerNil(t *testing.T) {
	type row struct {
		ID int        `csv:"id"`
		At *time.Time `csv:"at"`
	}

	var rows []row
	if err := UnmarshalString("id,at\n1,2024-01-02T00:00:00Z\n2,\n", &rows); err != nil {
		t.Fatal(err)
	}
	if rows[0].At == nil || rows[1].At != nil {
		t.Fatalf("got %+v", rows)
	}
}

func TestDecodeDefaultValuesWithoutHeaders(t *testing.T) {
	type row struct {
		Name string `csv:"name"`
		Qty  int    `csv:"qty,default=42"`
		Tier string `csv:"tier,default=basic"`
	}
	want := row{Name: "alice", Qty: 42, Tier: "basic"}

	t.Run("UnmarshalWithoutHeaders", func(t *testing.T) {
		var out []row
		if err := UnmarshalWithoutHeaders(strings.NewReader("alice,,\n"), &out); err != nil {
			t.Fatal(err)
		}
		if len(out) != 1 || out[0] != want {
			t.Fatalf("expected %+v, got %+v", want, out)
		}
	})

	t.Run("UnmarshalWithoutHeadersPointerRows", func(t *testing.T) {
		var out []*row
		if err := UnmarshalWithoutHeaders(strings.NewReader("alice,,\n"), &out); err != nil {
			t.Fatal(err)
		}
		if len(out) != 1 || *out[0] != want {
			t.Fatalf("expected %+v, got %+v", want, out)
		}
	})

	t.Run("UnmarshalToChanWithoutHeaders", func(t *testing.T) {
		c := make(chan row)
		go func() {
			if err := UnmarshalToChanWithoutHeaders(strings.NewReader("alice,,\n"), c); err != nil {
				t.Error(err)
			}
		}()
		got := <-c
		if got != want {
			t.Fatalf("expected %+v, got %+v", want, got)
		}
	})

	t.Run("NonEmptyAndZeroValuesUnchanged", func(t *testing.T) {
		var out []row
		if err := UnmarshalWithoutHeaders(strings.NewReader("bob,0,gold\n"), &out); err != nil {
			t.Fatal(err)
		}
		expected := row{Name: "bob", Qty: 0, Tier: "gold"}
		if len(out) != 1 || out[0] != expected {
			t.Fatalf("expected %+v, got %+v", expected, out)
		}
	})
}

func TestUnmarshalInterfaceField(t *testing.T) {
	type record struct {
		Name  string      `csv:"name"`
		Value interface{} `csv:"value"`
	}
	var output []record
	if err := UnmarshalString("name,value\nx,1\n", &output); err != nil {
		t.Fatal(err)
	}
	want := []record{{Name: "x", Value: "1"}}
	if !reflect.DeepEqual(output, want) {
		t.Fatalf("got %#v, want %#v", output, want)
	}
}

func TestCSVToMapsWithVariableWidthRecords(t *testing.T) {
	defer SetCSVReader(currentCSVReader())
	SetCSVReader(func(in io.Reader) CSVReader {
		r := csv.NewReader(in)
		r.FieldsPerRecord = -1
		return r
	})

	got, err := CSVToMaps(strings.NewReader("name,city\nAda\nBob,\nEve,Rome,extra\n"))
	if err != nil {
		t.Fatal(err)
	}
	want := []map[string]string{
		{"name": "Ada"},
		{"name": "Bob", "city": ""},
		{"name": "Eve", "city": "Rome"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("CSVToMaps returned %#v, want %#v", got, want)
	}
}

func TestCSVToMapsWithReusedRecords(t *testing.T) {
	defer SetCSVReader(currentCSVReader())
	SetCSVReader(func(in io.Reader) CSVReader {
		r := csv.NewReader(in)
		r.ReuseRecord = true
		return r
	})

	got, err := CSVToMaps(strings.NewReader("name,city\nAda,London\nRome,Rome\n"))
	if err != nil {
		t.Fatal(err)
	}
	want := []map[string]string{
		{"name": "Ada", "city": "London"},
		{"name": "Rome", "city": "Rome"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("CSVToMaps returned %#v, want %#v", got, want)
	}
}

func TestUnmarshalArrayShorterThanTag(t *testing.T) {
	type item struct {
		SKU string `csv:"sku"`
	}
	type record struct {
		Values   [2]int  `csv:"values" csv[]:"3"`
		Defaults [2]int  `csv:"defaults,default=7" csv[]:"3"`
		Items    [1]item `csv:"items" csv[]:"2"`
	}
	want := []record{{Values: [2]int{1, 2}, Defaults: [2]int{3, 4}, Items: [1]item{{SKU: "a"}}}}

	// Marshal leaves the columns past the end of the array empty.
	data, err := MarshalString(want)
	if err != nil {
		t.Fatal(err)
	}
	extra := "values[0],values[1],values[2],defaults[0],defaults[1],items[0].sku,items[1].sku\n1,2,9,3,4,a,b\n"
	for _, data := range []string{data, extra} {
		var got []record
		if err := UnmarshalString(data, &got); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("UnmarshalString(%q) = %+v, want %+v", data, got, want)
		}
	}
}

// A struct field that carries a tag for another encoder and no csv tag is mapped
// by its own name, so a file without that column says nothing about a csv tag the
// caller got wrong. The unmatched-tag check used to fail on it, which made the
// flag unusable on a struct that also feeds encoding/json.
func Test_maybeMissingStructFields_ignoresFieldsTaggedForOtherEncoders(t *testing.T) {
	type client struct {
		ID     string `csv:"client_id"`
		Name   string `csv:"client_name"`
		Active string `json:"active_client"`
	}

	prev := FailIfUnmatchedStructTags
	FailIfUnmatchedStructTags = true
	defer func() { FailIfUnmatchedStructTags = prev }()

	var rows []client
	if err := UnmarshalString("client_id,client_name\n1,Sam\n", &rows); err != nil {
		t.Fatalf("a field tagged only for another encoder should not fail the check: %v", err)
	}
	if len(rows) != 1 || rows[0].ID != "1" || rows[0].Name != "Sam" {
		t.Fatalf("rows = %+v", rows)
	}

	// A csv tag with no matching column is still reported.
	var bad []client
	if err := UnmarshalString("client_id,client_nam\n1,Sam\n", &bad); !errors.Is(err, ErrUnmatchedStructTags) {
		t.Fatalf("expected ErrUnmatchedStructTags for a csv tag with no column, got %v", err)
	}

	// An empty csv tag is still a csv tag, so the field is reported as before.
	type empty struct {
		ID     string `csv:"client_id"`
		Active string `csv:""`
	}
	var empties []empty
	if err := UnmarshalString("client_id\n1\n", &empties); !errors.Is(err, ErrUnmatchedStructTags) {
		t.Fatalf("expected ErrUnmatchedStructTags for an empty csv tag, got %v", err)
	}
}

// The mismatch report and the unmatched-tag check answer two different questions.
// The report says which struct fields the file has no column for, so a caller can
// see that a field tagged for another encoder is missing from the file. The check
// fails only on a csv tag the caller got wrong, so a field carrying only another
// encoder's tag must not fail it. The skip used to live in the report, which made
// the field invisible to both; the review asked for it to move.
func Test_mismatchStructFields_reportsFieldsTaggedForOtherEncoders(t *testing.T) {
	type client struct {
		ID     string `csv:"client_id"`
		Name   string `csv:"client_name"`
		Active string `json:"active_client"`
	}

	prev := FailIfUnmatchedStructTags
	FailIfUnmatchedStructTags = true
	defer func() { FailIfUnmatchedStructTags = prev }()

	um, err := NewUnmarshaller(csv.NewReader(strings.NewReader("client_id,client_name\n1,Sam\n")), client{})
	if err != nil {
		t.Fatalf("NewUnmarshaller: %v", err)
	}

	// The check stays quiet: the field has no csv tag to be wrong about.
	if _, err := um.Read(); err != nil {
		t.Fatalf("a field tagged only for another encoder should not fail the check: %v", err)
	}

	// The report still lists it, by the key it is mapped with.
	found := false
	for _, name := range um.MismatchedStructFields {
		if name == "Active" {
			found = true
		}
	}
	if !found {
		t.Fatalf("MismatchedStructFields = %v, want it to include the field tagged for another encoder (Active)", um.MismatchedStructFields)
	}

	// A csv tag with no column is still refused.
	type wrong struct {
		ID   string `csv:"client_id"`
		Name string `csv:"client_nam"`
	}
	var wrongs []wrong
	if err := UnmarshalString("client_id\n1\n", &wrongs); !errors.Is(err, ErrUnmatchedStructTags) {
		t.Fatalf("expected ErrUnmatchedStructTags for a csv tag with no column, got %v", err)
	}
}
