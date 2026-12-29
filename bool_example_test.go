package gocsv_test

import (
	"fmt"

	"github.com/gocarina/gocsv"
)

type GermanBool bool

func (b GermanBool) MarshalCSV() (string, error) {
	if b {
		return "Ja", nil
	}
	return "Nein", nil
}

func ExampleTypeMarshaller() {
	type row struct {
		Localized GermanBool `csv:"localized"`
		Original  bool       `csv:"original"`
	}
	rows := []row{
		{Localized: true, Original: true},
		{Localized: false, Original: false},
	}
	out, err := gocsv.MarshalString(rows)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Print(out)
	// Output:
	// localized,original
	// Ja,true
	// Nein,false
}
