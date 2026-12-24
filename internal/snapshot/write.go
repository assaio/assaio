package snapshot

import (
	"bufio"
	"encoding/json"
	"io"
)

// Write emits the document: one JSON object per line, the manifest first.
func (s *Snapshot) Write(w io.Writer) error {
	buf := bufio.NewWriter(w)
	enc := json.NewEncoder(buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(&s.Manifest); err != nil {
		return err
	}
	if err := encodeAll(enc, s.Usage); err != nil {
		return err
	}
	if err := encodeAll(enc, s.Sessions); err != nil {
		return err
	}
	if err := encodeAll(enc, s.Steps); err != nil {
		return err
	}
	return buf.Flush()
}

func encodeAll[T any](enc *json.Encoder, records []T) error {
	for i := range records {
		if err := enc.Encode(&records[i]); err != nil {
			return err
		}
	}
	return nil
}
