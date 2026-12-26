package gocsv

//Wraps around SafeCSVWriter and makes it thread safe.
import (
	"encoding/csv"
	"io"
	"sync"
)

type CSVWriter interface {
	Write(row []string) error
	Flush()
	Error() error
}

type SafeCSVWriter struct {
	*csv.Writer
	out io.Writer
	raw []byte
	err error
	m   sync.Mutex
}

func NewSafeCSVWriter(original *csv.Writer) *SafeCSVWriter {
	return &SafeCSVWriter{
		Writer: original,
	}
}

// newSafeCSVWriterFor keeps the destination as well, so that a record
// encoding/csv cannot represent can be written to it directly (see Write).
func newSafeCSVWriterFor(original *csv.Writer, out io.Writer) *SafeCSVWriter {
	return &SafeCSVWriter{
		Writer: original,
		out:    out,
	}
}

// Override write
func (w *SafeCSVWriter) Write(row []string) error {
	w.m.Lock()
	defer w.m.Unlock()
	if w.out != nil && len(row) == 1 && row[0] == "" {
		return w.writeQuotedEmptyField()
	}
	if err := w.flushRaw(); err != nil {
		return err
	}
	return w.Writer.Write(row)
}

// writeQuotedEmptyField holds the one record encoding/csv cannot express:
// it writes a lone empty field as a blank line, which its own reader, and
// every other CSV reader, skips as an empty line instead of reading it back
// as one empty field. Quoting it keeps the record a record. The record is
// held in raw and written out with the next flush, so a run of empty rows
// costs one flush and one write instead of two writes per row.
func (w *SafeCSVWriter) writeQuotedEmptyField() error {
	if len(w.raw) == 0 {
		// Nothing of ours is waiting, so the buffered writer has to go out
		// first: the bytes below belong after everything it holds.
		w.Writer.Flush()
		if err := w.Writer.Error(); err != nil {
			return err
		}
	}
	w.raw = append(w.raw, '"', '"')
	if w.Writer.UseCRLF {
		w.raw = append(w.raw, '\r', '\n')
	} else {
		w.raw = append(w.raw, '\n')
	}
	return nil
}

// flushRaw writes the held records to the destination.
func (w *SafeCSVWriter) flushRaw() error {
	if len(w.raw) == 0 {
		return nil
	}
	_, err := w.out.Write(w.raw)
	w.raw = w.raw[:0]
	if err != nil {
		w.err = err
	}
	return err
}

// WriteEmptyRecord writes a record of n empty fields, the shape a nil row has
// always had. It skips the lone-empty-field quoting, which is about a value
// that is empty rather than a row that is not there.
func (w *SafeCSVWriter) WriteEmptyRecord(n int) error {
	w.m.Lock()
	defer w.m.Unlock()
	if err := w.flushRaw(); err != nil {
		return err
	}
	return w.Writer.Write(make([]string, n))
}

// Flush writes the held records and the buffered writer, in that order.
func (w *SafeCSVWriter) Flush() {
	w.m.Lock()
	defer w.m.Unlock()
	if err := w.flushRaw(); err != nil {
		return
	}
	w.Writer.Flush()
}

// Error reports the first error seen by either writer.
func (w *SafeCSVWriter) Error() error {
	w.m.Lock()
	defer w.m.Unlock()
	if w.err != nil {
		return w.err
	}
	return w.Writer.Error()
}

// emptyRecordWriter is a CSVWriter that can write a record of empty fields
// without the lone-empty-field quoting.
type emptyRecordWriter interface {
	WriteEmptyRecord(n int) error
}

func writeEmptyRecord(writer CSVWriter, n int) error {
	if w, ok := writer.(emptyRecordWriter); ok {
		return w.WriteEmptyRecord(n)
	}
	return writer.Write(make([]string, n))
}
