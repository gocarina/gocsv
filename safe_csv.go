package gocsv

//Wraps around SafeCSVWriter and makes it thread safe.
import (
	"bufio"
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
	buf *bufio.Writer
	err error
	m   sync.Mutex
}

// NewSafeCSVWriter wraps a csv.Writer the caller built. A csv.Writer keeps its
// own buffer private, so this constructor cannot reach the writer underneath it
// and a lone empty field is written as a blank line (see Write). Use
// NewSafeCSVWriterTo when the record has to survive the round trip.
func NewSafeCSVWriter(original *csv.Writer) *SafeCSVWriter {
	return &SafeCSVWriter{
		Writer: original,
	}
}

// NewSafeCSVWriterTo builds the writer around out and keeps the buffer
// csv.Writer writes through, which is what lets Write express a record
// encoding/csv cannot: a single field that is empty. The default writer is
// built this way; this is the constructor for a custom one.
func NewSafeCSVWriterTo(out io.Writer) *SafeCSVWriter {
	buf := bufio.NewWriter(out)
	return newSafeCSVWriterFor(csv.NewWriter(buf), buf)
}

// newSafeCSVWriterFor keeps the buffer csv.Writer writes through, so that a
// record encoding/csv cannot express can go into the same buffer (see Write).
func newSafeCSVWriterFor(original *csv.Writer, buf *bufio.Writer) *SafeCSVWriter {
	return &SafeCSVWriter{
		Writer: original,
		buf:    buf,
	}
}

// Override write
func (w *SafeCSVWriter) Write(row []string) error {
	w.m.Lock()
	defer w.m.Unlock()
	if w.buf != nil && len(row) == 1 && row[0] == "" {
		// encoding/csv writes a lone empty field as a blank line, which its own
		// reader, and every other CSV reader, skips as an empty line instead of
		// reading it back as one empty field. Quoting it keeps the record a
		// record. The bytes go into the same buffer csv.Writer writes through, so
		// the record keeps its place in the stream and costs no write of its own.
		// csv.Writer writes through this same buffer, so the record keeps its
		// place in the stream and needs no flush of its own.
		if _, err := w.buf.WriteString(w.quotedEmptyRecord()); err != nil {
			return w.fail(err)
		}
		return nil
	}
	return w.Writer.Write(row)
}

// WriteAll writes every row through Write, so a lone empty field keeps its
// place here too. The embedded csv.Writer.WriteAll would bypass it and write a
// blank line instead. Like csv.Writer.WriteAll, it flushes before returning and
// reports what the destination said, so a caller that relies on WriteAll to
// flush still gets its bytes and its write errors.
func (w *SafeCSVWriter) WriteAll(rows [][]string) error {
	for _, row := range rows {
		if err := w.Write(row); err != nil {
			return err
		}
	}
	w.Flush()
	return w.Error()
}

// quotedEmptyRecord is the record encoding/csv cannot write.
func (w *SafeCSVWriter) quotedEmptyRecord() string {
	if w.Writer.UseCRLF {
		return "\"\"\r\n"
	}
	return "\"\"\n"
}

// writeEmptyRecord writes a record of n empty fields, the shape a nil row has
// always had. It skips the lone-empty-field quoting, which is about a value
// that is empty rather than a row that is not there.
func (w *SafeCSVWriter) writeEmptyRecord(n int) error {
	w.m.Lock()
	defer w.m.Unlock()
	return w.Writer.Write(make([]string, n))
}

// Flush writes the buffer csv.Writer fills and the buffer under it.
func (w *SafeCSVWriter) Flush() {
	w.m.Lock()
	defer w.m.Unlock()
	w.Writer.Flush()
	if w.buf != nil {
		if err := w.buf.Flush(); err != nil {
			w.fail(err)
		}
	}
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

func (w *SafeCSVWriter) fail(err error) error {
	if w.err == nil {
		w.err = err
	}
	return err
}

// emptyRecordWriter is a CSVWriter that can write a record of empty fields
// without the lone-empty-field quoting.
type emptyRecordWriter interface {
	writeEmptyRecord(n int) error
}

func writeEmptyRecord(writer CSVWriter, n int) error {
	if w, ok := writer.(emptyRecordWriter); ok {
		return w.writeEmptyRecord(n)
	}
	return writer.Write(make([]string, n))
}
