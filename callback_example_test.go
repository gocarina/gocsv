package gocsv_test

import (
	"fmt"
	"strings"

	"github.com/gocarina/gocsv"
)

func ExampleUnmarshalToCallback() {
	type order struct {
		Customer string `csv:"customer"`
		Units    int64  `csv:"units"`
	}

	// For a large CSV, use an open *os.File as the input.
	input := strings.NewReader(`customer,units
"Chen, Lin",2
"Lee, Jo",4
"Chen, Lin",3`)

	var total int64
	err := gocsv.UnmarshalToCallback(input, func(row order) {
		if row.Customer == "Chen, Lin" {
			total += row.Units
		}
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(total)
	// Output: 5
}
