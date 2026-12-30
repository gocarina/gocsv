package gocsv

import (
	"encoding/csv"
	"errors"
	"reflect"
	"strings"
	"testing"
)

var errPointerHook = errors.New("rejected by row hook")

type pointerHookRow struct {
	Value string `csv:"value"`
}

func (r *pointerHookRow) UnmarshalCSVWithFields(key, value string) error {
	if value == "invalid" {
		return errPointerHook
	}
	r.Value += key + "=" + strings.ToUpper(value) + ";"
	return nil
}

func TestPointerRowHooks(t *testing.T) {
	const input = "value,extra\none,x\ntwo,y\n"
	want := []pointerHookRow{{"value=ONE;extra=X;"}, {"value=TWO;extra=Y;"}}
	for _, tc := range []struct {
		name string
		run  func(t *testing.T) ([]pointerHookRow, error)
	}{
		{"values", func(t *testing.T) ([]pointerHookRow, error) {
			var rows []pointerHookRow
			err := UnmarshalString(input, &rows)
			return rows, err
		}},
		{"pointers", func(t *testing.T) ([]pointerHookRow, error) {
			var rows []*pointerHookRow
			err := UnmarshalString(input, &rows)
			var values []pointerHookRow
			for _, r := range rows {
				values = append(values, *r)
			}
			if len(rows) == 2 && rows[0] == rows[1] {
				t.Fatal("rows share storage")
			}
			return values, err
		}},
		{"array", func(t *testing.T) ([]pointerHookRow, error) {
			var rows [2]*pointerHookRow
			err := UnmarshalString(input, &rows)
			var values []pointerHookRow
			for _, r := range rows {
				if r != nil {
					values = append(values, *r)
				}
			}
			return values, err
		}},
		{"channel", func(t *testing.T) ([]pointerHookRow, error) {
			ch := make(chan *pointerHookRow, 2)
			err := UnmarshalStringToChan(input, ch)
			var rows []pointerHookRow
			for r := range ch {
				rows = append(rows, *r)
			}
			return rows, err
		}},
		{"callback", func(t *testing.T) ([]pointerHookRow, error) {
			var rows []pointerHookRow
			err := UnmarshalStringToCallback(input, func(r *pointerHookRow) { rows = append(rows, *r) })
			return rows, err
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.run(t)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("got %#v, want %#v", got, want)
			}
		})
	}
}

func TestUnmarshallerRowHook(t *testing.T) {
	const input = "value,extra\none,\ntwo,y,unlabeled\n"
	wantFirst := pointerHookRow{"value=ONE;extra=;"}
	wantSecond := pointerHookRow{"value=TWO;extra=Y;"}
	for _, tc := range []struct {
		template, first, second interface{}
	}{
		{pointerHookRow{}, wantFirst, wantSecond},
		{&pointerHookRow{}, &wantFirst, &wantSecond},
	} {
		reader := csv.NewReader(strings.NewReader(input))
		reader.FieldsPerRecord = -1
		um, err := NewUnmarshaller(reader, tc.template)
		if err != nil {
			t.Fatal(err)
		}
		first, err := um.Read()
		if err != nil {
			t.Fatal(err)
		}
		second, unmatched, err := um.ReadUnmatched()
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(first, tc.first) || !reflect.DeepEqual(second, tc.second) {
			t.Errorf("template %T: got %#v and %#v, want %#v and %#v", tc.template, first, second, tc.first, tc.second)
		}
		if !reflect.DeepEqual(unmatched, map[string]string{"extra": "y"}) {
			t.Errorf("unexpected unmatched columns: %#v", unmatched)
		}
	}
}

func TestUnmarshallerRowHookError(t *testing.T) {
	reader := csv.NewReader(strings.NewReader("value,extra\none,invalid\ntwo,y\n"))
	um, err := NewUnmarshaller(reader, pointerHookRow{})
	if err != nil {
		t.Fatal(err)
	}
	if row, err := um.Read(); row != nil || !errors.Is(err, errPointerHook) {
		t.Fatalf("expected hook error and no row, got %#v, %v", row, err)
	}
	if row, err := um.Read(); err != nil || row != (pointerHookRow{"value=TWO;extra=Y;"}) {
		t.Fatalf("next row: got %#v, %v", row, err)
	}
}

func TestPointerRowHookErrors(t *testing.T) {
	const input = "value\ninvalid\n"
	for _, tc := range []struct {
		name string
		run  func(t *testing.T) error
	}{
		{"slice", func(t *testing.T) error { var rows []*pointerHookRow; return UnmarshalString(input, &rows) }},
		{"channel", func(t *testing.T) error {
			ch := make(chan *pointerHookRow, 1)
			err := UnmarshalStringToChan(input, ch)
			if len(ch) != 0 {
				t.Fatal("emitted rejected row")
			}
			return err
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.run(t)
			var pe *csv.ParseError
			if !errors.As(err, &pe) || !errors.Is(err, errPointerHook) {
				t.Fatalf("expected hook parse error, got %v", err)
			}
			if pe.Line != 2 || pe.Column != 1 {
				t.Fatalf("wrong location: %v", pe)
			}
		})
	}
}

func TestPointerRowHookErrorHandler(t *testing.T) {
	const input = "value,extra,last\none,invalid,x\ntwo,y,z\n"
	for _, tc := range []struct {
		name string
		run  func(ErrorHandler) ([]pointerHookRow, error)
	}{
		{"slice", func(h ErrorHandler) ([]pointerHookRow, error) {
			var rows []pointerHookRow
			err := UnmarshalWithErrorHandler(strings.NewReader(input), h, &rows)
			return rows, err
		}},
		{"channel", func(h ErrorHandler) ([]pointerHookRow, error) {
			ch := make(chan *pointerHookRow, 2)
			err := UnmarshalToChanWithErrorHandler(strings.NewReader(input), h, ch)
			var rows []pointerHookRow
			for row := range ch {
				rows = append(rows, *row)
			}
			return rows, err
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, proceed := range []bool{true, false} {
				var calls int
				rows, err := tc.run(func(pe *csv.ParseError) bool {
					calls++
					if pe.StartLine != 2 || pe.Line != 2 || pe.Column != 2 || !errors.Is(pe, errPointerHook) {
						t.Fatalf("unexpected hook error: %v", pe)
					}
					return proceed
				})
				if calls != 1 {
					t.Fatalf("handler called %d times, want 1", calls)
				}
				if !proceed {
					if !errors.Is(err, errPointerHook) {
						t.Fatalf("expected hook error, got %v", err)
					}
					continue
				}
				want := []pointerHookRow{{"value=ONE;last=X;"}, {"value=TWO;extra=Y;last=Z;"}}
				if err != nil || !reflect.DeepEqual(rows, want) {
					t.Fatalf("got %#v, %v, want %#v, nil", rows, err, want)
				}
			}
		})
	}
}
