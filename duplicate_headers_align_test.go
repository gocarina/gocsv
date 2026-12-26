package gocsv

import (
	"encoding/csv"
	"strings"
	"testing"
)

func TestAlignDuplicateHeadersAcrossEquivalentNames(t *testing.T) {
	prevAlign := ShouldAlignDuplicateHeadersWithStructFieldOrder
	prevDouble := FailIfDoubleHeaderNames
	ShouldAlignDuplicateHeadersWithStructFieldOrder = true
	FailIfDoubleHeaderNames = false
	defer func() {
		ShouldAlignDuplicateHeadersWithStructFieldOrder = prevAlign
		FailIfDoubleHeaderNames = prevDouble
	}()

	type dupPair struct {
		First  string `csv:"a,b"`
		Second string `csv:"a,b"`
	}
	type mixedAlias struct {
		AB string `csv:"a,b"`
		A  string `csv:"a"`
	}
	type partialPair struct {
		First  string `csv:"price,partial"`
		Second string `csv:"price,partial"`
	}

	for _, headers := range []string{"a, a ", "a,\u200Ba", "a,b"} {
		t.Run(headers, func(t *testing.T) {
			input := headers + "\n1,2\n"
			want := dupPair{First: "1", Second: "2"}
			var got []dupPair
			if err := UnmarshalString(input, &got); err != nil {
				t.Fatal(err)
			}
			if len(got) != 1 || got[0] != want {
				t.Fatalf("UnmarshalString: got %+v, want [%+v]", got, want)
			}

			ch := make(chan dupPair, 1)
			if err := UnmarshalStringToChan(input, ch); err != nil {
				t.Fatal(err)
			}
			if row := <-ch; row != want {
				t.Fatalf("UnmarshalStringToChan: got %+v, want %+v", row, want)
			}

			um, err := NewUnmarshaller(csv.NewReader(strings.NewReader(input)), dupPair{})
			if err != nil {
				t.Fatal(err)
			}
			row, err := um.Read()
			if err != nil {
				t.Fatal(err)
			}
			if gotRow := row.(dupPair); gotRow != want {
				t.Fatalf("NewUnmarshaller: got %+v, want %+v", gotRow, want)
			}
		})

	}

	t.Run("alias followed by shared key", func(t *testing.T) {
		const input = "b,a\n1,2\n"
		want := mixedAlias{AB: "1", A: "2"}

		var got []mixedAlias
		if err := UnmarshalString(input, &got); err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 || got[0] != want {
			t.Fatalf("UnmarshalString: got %+v, want [%+v]", got, want)
		}
	})

	t.Run("partial matches", func(t *testing.T) {
		const input = "unit_price,total_price\n10,20\n"
		want := partialPair{First: "10", Second: "20"}

		var got []partialPair
		if err := UnmarshalString(input, &got); err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 || got[0] != want {
			t.Fatalf("UnmarshalString: got %+v, want [%+v]", got, want)
		}
	})

	t.Run("extra duplicate header remains unmatched", func(t *testing.T) {
		const input = "a, a ,a\n1,2,3\n"
		want := dupPair{First: "1", Second: "2"}

		um, err := NewUnmarshaller(csv.NewReader(strings.NewReader(input)), dupPair{})
		if err != nil {
			t.Fatal(err)
		}
		row, unmatched, err := um.ReadUnmatched()
		if err != nil {
			t.Fatal(err)
		}
		if gotRow := row.(dupPair); gotRow != want {
			t.Fatalf("NewUnmarshaller: got %+v, want %+v", gotRow, want)
		}
		if len(unmatched) != 1 || unmatched["a"] != "3" {
			t.Fatalf("unmatched: got %+v, want map[a:3]", unmatched)
		}
	})
}

func TestDuplicateHeadersDefaultDisabledUnchanged(t *testing.T) {
	prevAlign := ShouldAlignDuplicateHeadersWithStructFieldOrder
	prevDouble := FailIfDoubleHeaderNames
	ShouldAlignDuplicateHeadersWithStructFieldOrder = false
	FailIfDoubleHeaderNames = false
	defer func() {
		ShouldAlignDuplicateHeadersWithStructFieldOrder = prevAlign
		FailIfDoubleHeaderNames = prevDouble
	}()

	type dupPair struct {
		First  string `csv:"a"`
		Second string `csv:"a"`
	}
	var got []dupPair
	if err := UnmarshalString("a, a \n1,2\n", &got); err != nil {
		t.Fatal(err)
	}
	want := dupPair{First: "2", Second: ""}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("got %+v, want [%+v]", got, want)
	}
}
