package termoji

import (
	"bytes"
	"fmt"
	"io"
)

// Writer buffers terminal output until a line is complete, then renders emoji
// before forwarding the line to the wrapped writer.
type Writer struct {
	dst      io.Writer
	renderer *Renderer
	buf      bytes.Buffer
}

// Write implements io.Writer.
func (w *Writer) Write(p []byte) (int, error) {
	if _, err := w.buf.Write(p); err != nil {
		return 0, fmt.Errorf("buffer output: %w", err)
	}

	prefixLen := w.buf.Len() - len(p)
	processedRaw := 0

	for {
		data := w.buf.Bytes()
		index := bytes.IndexByte(data, '\n')
		if index < 0 {
			return len(p), nil
		}

		line := string(data[:index])

		if _, err := io.WriteString(w.dst, w.renderer.Render(line)+"\n"); err != nil {
			writtenFromP := processedRaw - prefixLen
			if writtenFromP < 0 {
				writtenFromP = 0
			}
			if writtenFromP > len(p) {
				writtenFromP = len(p)
			}

			return writtenFromP, err
		}

		w.buf.Next(index + 1)
		processedRaw += index + 1
	}
}

// Flush renders and writes any buffered partial line.
func (w *Writer) Flush() error {
	if w.buf.Len() == 0 {
		return nil
	}

	if _, err := io.WriteString(w.dst, w.renderer.Render(w.buf.String())); err != nil {
		return err
	}

	w.buf.Reset()
	return nil
}
