// Package uploadtest helps test the upload example's handlers: it builds
// multipart upload requests as a browser sends them, and lists the bad
// uploads every column answers with a message and no job.
package uploadtest

import (
	"bytes"
	"context"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/uploads"
	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
)

// Part is one part of a multipart form.
type Part struct {
	// Name is the part's form field name.
	Name string
	// File makes the part a file part, named Filename. A browser sends a
	// file input with no file chosen as a file part with an empty Filename.
	File bool
	// Filename is the file's name, for a file part.
	Filename string
	// Content is the part's body.
	Content []byte
}

// File returns the part of the form's file input holding content as a file
// called filename.
func File(filename string, content []byte) Part {
	return Part{Name: "file", File: true, Filename: filename, Content: content}
}

// Request returns POST /upload in session sess with parts as its
// multipart/form-data body, and ctx as its context.
func Request(ctx context.Context, sess session.ID, parts ...Part) *http.Request {
	var b bytes.Buffer
	mw := multipart.NewWriter(&b)
	for _, p := range parts {
		create := mw.CreateFormField
		if p.File {
			create = func(name string) (io.Writer, error) { return mw.CreateFormFile(name, p.Filename) }
		}
		w, err := create(p.Name)
		if err != nil {
			panic(err) // writing to a bytes.Buffer cannot fail
		}
		w.Write(p.Content)
	}
	mw.Close()
	r := httptest.NewRequestWithContext(session.With(ctx, sess), "POST", "/upload", &b)
	r.Header.Set("Content-Type", mw.FormDataContentType())
	return r
}

// Problem is a bad upload and the message every column answers it with.
type Problem struct {
	// Name says what is wrong with the upload.
	Name string
	// Parts are the upload's form parts.
	Parts []Part
	// Message is what the person uploading is told.
	Message string
}

// png is the start of a PNG image: its signature and the start of its
// header chunk.
const png = "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15\xc4\x89"

// Problems returns the bad uploads: no file part, no file chosen, an empty
// file, a header alone, a wrong header, an image, more than
// [uploads.MaxRows] rows, a file over [uploads.MaxBytes], and a body over
// it with a small file.
func Problems() []Problem {
	head := strings.Join(uploads.Header, ",") + "\n"
	row := "1,Ann Lee,ann@example.com,Norway,team,2024-01-02\n"
	return []Problem{
		{"no file part", []Part{{Name: "note", Content: []byte("hello")}}, "Choose a file to upload."},
		{"no file chosen", []Part{File("", nil)}, "Choose a file to upload."},
		{"empty file", []Part{File("empty.csv", nil)}, "The file is empty."},
		{"header only", []Part{File("head.csv", []byte(head))}, "The file has no rows after the header."},
		{"wrong header", []Part{File("people.csv", []byte("name,email\nAnn,ann@example.com\n"))},
			"The first line must be the header id,name,email,country,plan,signed_up."},
		{"image", []Part{File("photo.png", []byte(png))}, "Line 1 is not valid CSV."},
		{"20,001 rows", []Part{File("big.csv", []byte(head+strings.Repeat(row, uploads.MaxRows+1)))},
			"The file has more than 20,000 rows."},
		{"file over MaxBytes", []Part{File("huge.csv", bytes.Repeat([]byte("a"), uploads.MaxBytes+1))},
			"The file is over 5 MiB."},
		{"body over MaxBytes", []Part{
			File("small.csv", uploads.Generate(7, 200)),
			{Name: "note", Content: bytes.Repeat([]byte("a"), uploads.MaxBytes)},
		}, "The file is over 5 MiB."},
	}
}
