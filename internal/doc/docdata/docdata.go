// Package docdata holds the documentation that the bag3l binary carries, and
// the format of the file that carries it (sections 4.1 and 4.2 of
// specs/doc_cli.md): the JSON of section 7 of specs/docs.md, compact and
// gzipped. Encode and Decode are the two halves of that format, so that docgen,
// which writes the file, and the binary, which reads it, cannot disagree about
// it; Load decodes the file that the tag bag3ldocs embeds.
//
// The file, docs.json.gz, is not committed (R4): "make build" writes it with
// docgen and builds with the tag. A build without the tag has no documentation,
// and Load says so with ErrNoDocs (R5); a build with the tag and without the
// file does not compile.
//
// The package imports the model and the standard library only, so that the
// binary carries the documentation without the code that builds it (R3).
package docdata

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"

	"github.com/dcaiafa/bag3l/internal/doc/model"
)

// ErrNoDocs is the error of Load when the binary was built without the tag
// bag3ldocs (section 4.2 of specs/doc_cli.md).
var ErrNoDocs = errors.New(`bag3l was built without documentation; build it with "make build"`)

// loaded is the result of Load, which the first call computes and every other
// one returns.
var loaded = sync.OnceValues(func() (*model.Docs, error) {
	if len(compressed) == 0 {
		return nil, ErrNoDocs
	}
	return Decode(compressed)
})

// Load decodes the documentation that the binary embeds, once: every call
// returns the same model, which the callers must not change. It returns ErrNoDocs
// when nothing is embedded, which is a binary built without the tag bag3ldocs
// (section 4.2 of specs/doc_cli.md).
func Load() (*model.Docs, error) {
	return loaded()
}

// Decode decodes the gzipped JSON that docgen writes (section 4.2 of
// specs/doc_cli.md). It reads the whole stream, so that the checksum of gzip is
// checked and a file that is cut or damaged is an error. It rejects a schema other
// than model.Schema, which the binary cannot read, with both numbers in the
// error: also when the file does not decode as this schema, which is what a file
// of another one may well do.
func Decode(gz []byte) (*model.Docs, error) {
	data, err := decompress(gz)
	if err != nil {
		return nil, fmt.Errorf("docdata: decompressing the documentation: %w", err)
	}
	var d model.Docs
	err = json.Unmarshal(data, &d)
	if err != nil {
		// The schema alone is read only here, since it takes a pass of its own.
		schema, ok := schemaOf(data)
		if ok && schema != model.Schema {
			return nil, schemaError(schema)
		}
		return nil, fmt.Errorf("docdata: decoding the documentation: %w", err)
	}
	if d.Schema != model.Schema {
		return nil, schemaError(d.Schema)
	}
	return &d, nil
}

// schemaOf returns the schema of the documentation that data is the JSON of,
// whatever else it holds, and false when data is not the JSON of an object.
func schemaOf(data []byte) (int, bool) {
	var head struct {
		Schema int `json:"schema"`
	}
	err := json.Unmarshal(data, &head)
	return head.Schema, err == nil
}

// schemaError returns the error of Decode for documentation of the schema, which
// is not the one that this binary reads.
func schemaError(schema int) error {
	return fmt.Errorf("docdata: the documentation has schema %d, and this binary reads schema %d",
		schema, model.Schema)
}

// Encode is the inverse of Decode: the compact JSON of d, gzipped at its best
// compression, with nothing in the header of the gzip stream (no name and no
// time). The same d gives the same bytes (section 4.1 of specs/doc_cli.md).
func Encode(d *model.Docs) ([]byte, error) {
	data, err := json.Marshal(d)
	if err != nil {
		return nil, fmt.Errorf("docdata: encoding the documentation: %w", err)
	}
	gz, err := compress(data)
	if err != nil {
		return nil, fmt.Errorf("docdata: compressing the documentation: %w", err)
	}
	return gz, nil
}

// compress returns data as a gzip stream whose header is the zero one: Name,
// Comment, Extra and ModTime are not set, so that nothing in it depends on the
// file or on the time of the build.
func compress(data []byte) ([]byte, error) {
	var buf bytes.Buffer
	zw, err := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	if err != nil {
		return nil, err
	}
	_, err = zw.Write(data)
	if err != nil {
		return nil, err
	}
	err = zw.Close()
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// decompress returns what the gzip stream gz holds. It reads to the end of the
// stream, where gzip checks its checksum and its length.
func decompress(gz []byte) ([]byte, error) {
	zr, err := gzip.NewReader(bytes.NewReader(gz))
	if err != nil {
		return nil, err
	}
	return io.ReadAll(zr)
}
