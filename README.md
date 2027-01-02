Go CSV
=====

The GoCSV package aims to provide easy serialization and deserialization functions to use CSV in Golang

API and techniques inspired from https://godoc.org/gopkg.in/mgo.v2

[![GoDoc](https://godoc.org/github.com/gocarina/gocsv?status.png)](https://godoc.org/github.com/gocarina/gocsv)
[![Build Status](https://travis-ci.org/gocarina/gocsv.svg?branch=master)](https://travis-ci.org/gocarina/gocsv)

Installation
=====

```go get -u github.com/gocarina/gocsv```

Full example
=====

Consider the following CSV file

```csv

client_id,client_name,client_age
1,Jose,42
2,Daniel,26
3,Vincent,32

```

Easy binding in Go!
---

```go

package main

import (
	"fmt"
	"os"

	"github.com/gocarina/gocsv"
)

type NotUsed struct {
	Name string
}

type Client struct { // Our example struct, you can use "-" to ignore a field
	Id            string `csv:"client_id"`
	Name          string `csv:"client_name"`
	Age           string `csv:"client_age"`
	NotUsedString string `csv:"-"`
	NotUsedStruct NotUsed `csv:"-"` 
}

func main() {
	clientsFile, err := os.OpenFile("clients.csv", os.O_RDWR|os.O_CREATE, os.ModePerm)
	if err != nil {
		panic(err)
	}
	defer clientsFile.Close()

	clients := []*Client{}

	if err := gocsv.UnmarshalFile(clientsFile, &clients); err != nil { // Load clients from file
		panic(err)
	}
	for _, client := range clients {
		fmt.Println("Hello", client.Name)
	}

	if _, err := clientsFile.Seek(0, 0); err != nil { // Go to the start of the file
		panic(err)
	}

	clients = append(clients, &Client{Id: "12", Name: "John", Age: "21"}) // Add clients
	clients = append(clients, &Client{Id: "13", Name: "Fred"})
	clients = append(clients, &Client{Id: "14", Name: "James", Age: "32"})
	clients = append(clients, &Client{Id: "15", Name: "Danny"})
	csvContent, err := gocsv.MarshalString(&clients) // Get all clients as CSV string
	//err = gocsv.MarshalFile(&clients, clientsFile) // Use this to save the CSV back to the file
	if err != nil {
		panic(err)
	}
	fmt.Println(csvContent) // Display all clients as CSV string

}

```

Reading large CSV files
---

Pass an open `*os.File` directly to `gocsv.UnmarshalToCallback` to process
one record at a time without collecting all the rows in a slice. GoCSV
reads the header once and calls your function with each decoded struct.
The [runnable example](callback_example_test.go) totals the units ordered
by a customer whose name contains a comma.

If the callback returns an error, GoCSV stops calling it, drains the
parser and returns that error.

Customizable Converters
---

The date type below uses the same eight-digit layout for CSV and for display.
GoCSV checks `MarshalCSV` before the `MarshalText` method inherited from `time.Time`.

```go

type DateTime struct {
	time.Time
}

func (date DateTime) String() string {
	return date.Time.Format("20060102")
}

func (date DateTime) MarshalCSV() (string, error) {
	return date.String(), nil
}

// Convert the CSV string as internal date
func (date *DateTime) UnmarshalCSV(csv string) (err error) {
	date.Time, err = time.Parse("20060102", csv)
	return err
}

type Client struct { // Our example struct with a custom type (DateTime)
	Id       string   `csv:"id"`
	Name     string   `csv:"name"`
	Employed DateTime `csv:"employed"`
}

```

Nested structs
---

When decoding nested pointer structs, GoCSV allocates the pointers needed to
reach each field. An `omitempty` field still omits an empty leaf pointer value;
it does not prevent allocation of the enclosing structs.

By default, the fields of nested structs are prefixed with the parent field's
name. For example:

```go
type Foo struct {
	B Bar
	X int `csv:"x"`
}

type Bar struct {
	A int `csv:"a"`
	B int `csv:"b"`
}
```

produces columns `B.a, B.b, x`.

Use the `csv:"."` tag to inline the nested struct's fields without that prefix; for example:

```go
type Foo struct {
	B Bar `csv:"."`
	X int `csv:"x"`
}

type Bar struct {
	A int `csv:"a"`
	B int `csv:"b"`
}
```

produces columns `a, b, x`.

Sanitizing values before decoding
---

Use a custom `Decoder` with `UnmarshalDecoder` to normalize values before they
are converted to struct fields. Parse the CSV first, keep its header row, and
map only the data columns that need cleaning. For example, the
[runnable sanitizing example](sanitize_example_test.go) maps `N/A` to `NaN`
only in the `Height` column; quoted names, Unicode, other columns and ordinary
conversion errors keep their usual behavior.

The example uses `csv.Reader.ReadAll`, so it holds all records in memory. For
row-by-row processing, implement a `SimpleDecoder` whose `GetCSVRow` maps each
data row, then use `UnmarshalDecoderToChan` or `UnmarshalDecoderToCallback`. Neither
approach requires changing the process-wide `SetCSVReader` configuration.

For a CSV without a header row, use `UnmarshalToCallbackWithoutHeaders`.
It maps columns by struct field order and calls the callback for the first record as well.

Matching CSV headers to struct fields
---

`UnmarshalString` matches headers to struct tags case-sensitively by default.
For example, given a fresh destination and this row type:

```go
type Row struct {
    A string `csv:"a"`
    B string `csv:"b"`
}
```

* `"A,B\n1,2\n"` produces a row with two empty strings and no error.
  Use `gocsv.SetHeaderNormalizer(strings.ToLower)` to match both columns
  regardless of case. To detect missing matches instead, set
  `gocsv.FailIfUnmatchedStructTags = true` and check the returned error.
* `"a,a,b\n1,2,3\n"` sets `A` to `"2"` and `B` to `"3"`. Both
  `a` columns write to the same field, so the later value wins.
  To keep both values, declare two fields tagged `csv:"a"` and set
  `gocsv.ShouldAlignDuplicateHeadersWithStructFieldOrder = true`.

These settings are package-wide. Configure them before starting concurrent
decodes. Use `gocsv.SetHeaderNormalizer(gocsv.DefaultNameNormalizer())` to
restore case-sensitive matching.

Headers containing commas
---

Use a quoted header in the CSV and a different separator in the Go struct
tags. Set `TagSeparator` once, before reading or writing any CSV. It changes
the default writer's delimiter too, but it does not change the default
reader's delimiter.

To keep writing comma-delimited CSV, pass an explicit writer to `MarshalCSV`:

```go
package main

import (
	"encoding/csv"
	"os"

	"github.com/gocarina/gocsv"
)

func main() {
	gocsv.TagSeparator = "#"

	type row struct {
		A string `csv:"a"`
		B string `csv:"b,c"`
	}

	var rows []row
	if err := gocsv.UnmarshalString("a,\"b,c\"\n1,2\n", &rows); err != nil {
		panic(err)
	}

	writer := gocsv.NewSafeCSVWriter(csv.NewWriter(os.Stdout))
	if err := gocsv.MarshalCSV(rows, writer); err != nil {
		panic(err)
	}
}
```

This prints:

```csv
a,"b,c"
1,2
```

Customizable CSV Reader / Writer
---

```go

func main() {
        ...
	
        gocsv.SetCSVReader(func(in io.Reader) gocsv.CSVReader {
            r := csv.NewReader(in)
            r.Comma = '|'
            return r // Allows use pipe as delimiter
        })	
	
        ...
	
        gocsv.SetCSVReader(func(in io.Reader) gocsv.CSVReader {
            r := csv.NewReader(in)
            r.LazyQuotes = true
            r.Comma = '.'
            return r // Allows use dot as delimiter and use quotes in CSV
        })
	
        ...
	
        gocsv.SetCSVReader(func(in io.Reader) gocsv.CSVReader {
            //return csv.NewReader(in)
            return gocsv.LazyCSVReader(in) // Allows use of quotes in CSV
        })

        ...

        gocsv.UnmarshalFile(file, &clients)

        ...

        gocsv.SetCSVWriter(func(out io.Writer) *gocsv.SafeCSVWriter {
            writer := csv.NewWriter(out)
            writer.Comma = '|'
            return gocsv.NewSafeCSVWriter(writer)
        })

        ...

        gocsv.MarshalFile(&clients, file)

        ...
}

```
