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

//Override write
func (w *SafeCSVWriter) Write(row []string) error {
	w.m.Lock()
	defer w.m.Unlock()
	if w.out != nil && len(row) == 1 && row[0] == "" {
		// encoding/csv writes a lone empty field as a blank line, which its own
		// reader, and every other CSV reader, skips as an empty line instead of
		// reading it back as one empty field. Quoting it keeps the record a
		// record. The buffered writer is flushed first so the two writes keep
		// their order.
		w.Writer.Flush()
		if err := w.Writer.Error(); err != nil {
			return err
		}
		lineEnding := "\n"
		if w.Writer.UseCRLF {
			lineEnding = "\r\n"
		}
		_, err := io.WriteString(w.out, `""`+lineEnding)
		return err
	}
	return w.Writer.Write(row)
}

//Override flush
func (w *SafeCSVWriter) Flush() {
	w.m.Lock()
	w.Writer.Flush()
	w.m.Unlock()
}
