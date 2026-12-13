// Package uploads makes and checks made-up customer CSV files. [Generate]
// builds a file with a few bad rows, [Parse] reads a file and checks every
// row, and [Result.Spec] turns the checked file into a [jobs.Spec] whose
// steps report the bad rows.
package uploads

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/jobs"
)

const (
	// MaxBytes is the largest upload, 5 MiB. The caller enforces it, for
	// example with http.MaxBytesReader; [Parse] does not count bytes.
	MaxBytes = 5 << 20
	// MaxRows is the most data rows a file may have.
	MaxRows = 20000
)

// Header is the first line of every file.
var Header = []string{"id", "name", "email", "country", "plan", "signed_up"}

// SampleSizes lists the row counts of the sample files, smallest first.
var SampleSizes = []int{200, 2000, 20000}

// plans lists the plans a row may name.
var plans = []string{"starter", "team", "business"}

const dateLayout = "2006-01-02"

// RowError is a problem with one data row.
type RowError struct {
	// Row counts data rows from 1, not counting the header.
	Row int
	// Message starts with "Row <n>: " and says what is wrong.
	Message string
}

// Result is what [Parse] found in a file that could be read.
type Result struct {
	// Rows is the number of data rows, from 1 to [MaxRows].
	Rows int
	// Errors lists the bad rows in row order, one message for each row.
	Errors []RowError
}

// FileError reports a file that cannot be processed at all. Its message is
// fit to show to the person who chose the file.
type FileError struct{ Message string }

// Error returns the message.
func (e *FileError) Error() string { return e.Message }

// Each file error is built fresh, so a caller editing a returned message
// changes nothing else.
func errEmpty() *FileError { return &FileError{"The file is empty."} }
func errHeader() *FileError {
	return &FileError{"The first line must be the header " + strings.Join(Header, ",") + "."}
}
func errNoRows() *FileError  { return &FileError{"The file has no rows after the header."} }
func errTooMany() *FileError { return &FileError{"The file has more than 20,000 rows."} }

// errNotValid returns the error for a record on line that is not valid CSV.
func errNotValid(line int) *FileError {
	return &FileError{fmt.Sprintf("Line %d is not valid CSV.", line)}
}

// Parse reads a CSV of at most [MaxRows] data rows and checks every row. A
// leading byte-order mark and spaces around fields are ignored. A file that
// cannot be processed at all gives a [*FileError] and a zero Result: an empty
// file, a wrong header, no rows, a record that is not valid CSV (including
// NUL bytes, invalid UTF-8 and a wrong number of fields), or more than
// [MaxRows] rows, which Parse notices at row 20,001 without reading further.
// Any other error is a failure to read r.
//
// The country is not checked. A Result from Parse always has Rows >= 1.
func Parse(r io.Reader) (Result, error) {
	br := bufio.NewReader(r)
	if bom, err := br.Peek(3); err == nil && bytes.Equal(bom, []byte("\xef\xbb\xbf")) {
		br.Discard(3)
	}
	rd := csv.NewReader(br)
	head, err := readRecord(rd)
	switch {
	case errors.Is(err, io.EOF):
		return Result{}, errEmpty()
	case err != nil:
		return Result{}, err
	}
	if !slices.Equal(head, Header) {
		return Result{}, errHeader()
	}
	rd.FieldsPerRecord = len(Header)

	var res Result
	for {
		rec, err := readRecord(rd)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return Result{}, err
		}
		if res.Rows == MaxRows {
			return Result{}, errTooMany()
		}
		res.Rows++
		if msg := checkRow(rec); msg != "" {
			res.Errors = append(res.Errors, RowError{res.Rows, fmt.Sprintf("Row %d: %s", res.Rows, msg)})
		}
	}
	if res.Rows == 0 {
		return Result{}, errNoRows()
	}
	return res, nil
}

// readRecord reads the next record with its fields trimmed. It returns
// io.EOF at the end, a [*FileError] for a record that is not valid CSV and
// the reader's own error for a failed read.
func readRecord(rd *csv.Reader) ([]string, error) {
	rec, err := rd.Read()
	var pe *csv.ParseError
	switch {
	case errors.As(err, &pe):
		return nil, errNotValid(pe.StartLine)
	case err != nil:
		if errors.Is(err, io.EOF) {
			return nil, io.EOF
		}
		return nil, fmt.Errorf("reading the file: %w", err)
	}
	for i, f := range rec {
		if !utf8.ValidString(f) || strings.ContainsRune(f, 0) {
			line, _ := rd.FieldPos(i)
			return nil, errNotValid(line)
		}
		rec[i] = strings.TrimSpace(f)
	}
	return rec, nil
}

// checkRow returns the first problem with a record, in the order email, plan,
// date, name, or "" when it has none.
func checkRow(rec []string) string {
	switch {
	case !validEmail(rec[2]):
		return "the email is not valid."
	case !slices.Contains(plans, rec[4]):
		return "the plan must be starter, team or business."
	case !validDate(rec[5]):
		return "the sign-up date must be YYYY-MM-DD."
	case rec[1] == "":
		return "the name is empty."
	}
	return ""
}

// validDate reports whether s is a real date written YYYY-MM-DD.
func validDate(s string) bool {
	_, err := time.Parse(dateLayout, s)
	return err == nil
}

// validEmail reports whether s has one "@" with text on both sides and a dot
// after it, with text around the dot, and no spaces. It is the rule the users,
// customers and wizard domains apply.
func validEmail(s string) bool {
	local, domain, ok := strings.Cut(s, "@")
	if !ok || local == "" || strings.ContainsAny(s, " \t") || strings.Contains(domain, "@") {
		return false
	}
	dot := strings.LastIndex(domain, ".")
	return dot > 0 && dot < len(domain)-1
}

// Spec turns a result into a job named name of [jobs.DefaultSteps] steps, or
// Rows steps when there are fewer rows, whose StepErrors hold each bad row's
// message on the step that processes that row: row r goes to step
// ceil(r*steps/rows). It expects Rows >= 1, which [Parse] guarantees.
func (r Result) Spec(name string) jobs.Spec {
	steps := min(jobs.DefaultSteps, r.Rows)
	spec := jobs.Spec{Steps: steps, Name: name}
	for _, e := range r.Errors {
		step := (e.Row*steps + r.Rows - 1) / r.Rows
		if spec.StepErrors == nil {
			spec.StepErrors = map[int][]string{}
		}
		spec.StepErrors[step] = append(spec.StepErrors[step], e.Message)
	}
	return spec
}

var (
	firstNames = []string{"Ada", "Ben", "Cleo", "Dev", "Eli", "Fay", "Gus", "Hana", "Ivo", "Jun", "Kai", "Lena", "Max", "Nia", "Omar", "Pia"}
	lastNames  = []string{"Adler", "Brook", "Cole", "Dunn", "Ellis", "Frost", "Gray", "Hale", "Irwin", "Joy", "Knox", "Lund", "Moss", "Nash", "Orr", "Pike"}
	countries  = []string{"Norway", "Peru", "Japan", "Kenya", "Canada", "Brazil", "India", "Spain"}
)

// Generate returns a CSV of rows made-up customers from seed, header first.
// About 4% of rows are bad, in one of four ways: an email that is not valid,
// an unknown plan, a date that is not YYYY-MM-DD, or an empty name. The same
// seed and size give the same bytes.
func Generate(seed uint64, rows int) []byte {
	rng := rand.New(rand.NewPCG(seed, 0x75706c6f616473))
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	w.Write(Header)
	base := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 1; i <= rows; i++ {
		first, last := firstNames[rng.IntN(len(firstNames))], lastNames[rng.IntN(len(lastNames))]
		name := first + " " + last
		email := strings.ToLower(first+"."+last) + strconv.Itoa(i) + "@example.com"
		plan := plans[rng.IntN(len(plans))]
		date := base.AddDate(0, 0, rng.IntN(700)).Format(dateLayout)
		if rng.IntN(100) < 4 {
			switch rng.IntN(4) {
			case 0:
				email = strings.ToLower(first) + strconv.Itoa(i) + "-at-example.com"
			case 1:
				plan = "platinum"
			case 2:
				date = base.AddDate(0, 0, rng.IntN(700)).Format("02/01/2006")
			case 3:
				name = ""
			}
		}
		w.Write([]string{strconv.Itoa(i), name, email, countries[rng.IntN(len(countries))], plan, date})
	}
	w.Flush()
	return buf.Bytes()
}
