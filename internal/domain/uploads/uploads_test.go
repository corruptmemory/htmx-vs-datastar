package uploads

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"testing/iotest"
)

func TestGenerateParseRoundTrip(t *testing.T) {
	a := Generate(7, 2000)
	if !bytes.Equal(a, Generate(7, 2000)) {
		t.Error("the same seed gave different bytes")
	}
	if bytes.Equal(a, Generate(8, 2000)) {
		t.Error("different seeds gave the same bytes")
	}
	res, err := Parse(bytes.NewReader(a))
	if err != nil {
		t.Fatal(err)
	}
	if res.Rows != 2000 {
		t.Fatalf("Rows = %d", res.Rows)
	}
	if n := len(res.Errors); n < 40 || n > 120 {
		t.Errorf("%d errors in 2000 rows, want 2%% to 6%%", n)
	}
	for _, size := range SampleSizes {
		if got, err := Parse(bytes.NewReader(Generate(1, size))); err != nil || got.Rows != size {
			t.Errorf("sample of %d: %+v, %v", size, got, err)
		}
	}
	recs, err := csv.NewReader(bytes.NewReader(a)).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	for _, rec := range recs[1:] {
		// The bad addresses have no "@" at all.
		if email := rec[2]; strings.Contains(email, "@") && !strings.HasSuffix(email, "@example.com") {
			t.Errorf("address %q is not on example.com", email)
		}
	}
	kinds := map[string]int{}
	for _, e := range res.Errors {
		for _, kind := range []string{"email", "plan", "date", "name"} {
			if strings.Contains(e.Message, "the "+kind) || strings.Contains(e.Message, "sign-up "+kind) {
				kinds[kind]++
			}
		}
	}
	for _, kind := range []string{"email", "plan", "date", "name"} {
		if kinds[kind] == 0 {
			t.Errorf("no bad row of kind %q among %d: %v", kind, len(res.Errors), kinds)
		}
	}
}

// TestParseReadError feeds Parse a reader that fails: the failure is returned
// wrapped, so that errors.Is finds it, and is not a *FileError, which would
// blame the file.
func TestParseReadError(t *testing.T) {
	boom := errors.New("disk on fire")
	head := strings.Join(Header, ",") + "\n"
	row := "1,Ann Lee,ann@example.com,Norway,team,2024-01-02\n"
	tests := []struct {
		name string
		r    io.Reader
	}{
		{"before anything", iotest.ErrReader(boom)},
		{"in the header", io.MultiReader(strings.NewReader("id,na"), iotest.ErrReader(boom))},
		{"after a row", io.MultiReader(strings.NewReader(head+row), iotest.ErrReader(boom))},
		{"mid row", io.MultiReader(strings.NewReader(head+row+"2,Bo"), iotest.ErrReader(boom))},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := Parse(tt.r)
			var fe *FileError
			if !errors.Is(err, boom) || errors.As(err, &fe) {
				t.Errorf("Parse = %v, want the read error, wrapped, and no *FileError", err)
			}
			if res.Rows != 0 || len(res.Errors) != 0 {
				t.Errorf("result = %+v with a read error", res)
			}
		})
	}
}

func TestParseFileErrors(t *testing.T) {
	head := strings.Join(Header, ",") + "\n"
	tooMany := head + strings.Repeat("1,Ann Lee,ann@example.com,Norway,team,2024-01-02\n", MaxRows+1)
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"empty", "", "The file is empty."},
		{"blank lines only", "\n\n", "The file is empty."},
		{"wrong header", "a,b\n1,2\n", "The first line must be the header id,name,email,country,plan,signed_up."},
		{"header order", "name,id,email,country,plan,signed_up\n", "The first line must be the header id,name,email,country,plan,signed_up."},
		{"header only", head, "The file has no rows after the header."},
		{"binary", "\x00\x01\x02\xff\xfe", "Line 1 is not valid CSV."},
		{"NUL in a row", head + "1,Ann\x00,ann@example.com,Norway,team,2024-01-02\n", "Line 2 is not valid CSV."},
		{"invalid UTF-8", head + "1,Ann,ann@example.com,Norway,team,2024-01-02\n2,\xff\xfe,b@example.com,Norway,team,2024-01-02\n", "Line 3 is not valid CSV."},
		{"bare quote", head + "1,An\"n,ann@example.com,Norway,team,2024-01-02\n", "Line 2 is not valid CSV."},
		{"unclosed quote", head + "1,\"Ann,ann@example.com,Norway,team,2024-01-02\n2,Bo,bo@example.com,Peru,team,2024-01-02\n3,Cy,cy@example.com,Peru,team,2024-01-02\n", "Line 2 is not valid CSV."},
		{"too few fields", head + "1,Ann,ann@example.com\n", "Line 2 is not valid CSV."},
		{"too many fields", head + "1,Ann,ann@example.com,Norway,team,2024-01-02,x\n", "Line 2 is not valid CSV."},
		{"20,001 rows", tooMany, "The file has more than 20,000 rows."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := Parse(strings.NewReader(tt.in))
			var fe *FileError
			if !errors.As(err, &fe) || fe.Message != tt.want || err.Error() != tt.want {
				t.Fatalf("err = %v, want %q", err, tt.want)
			}
			fe.Message = "changed by the caller"
			if _, again := Parse(strings.NewReader(tt.in)); again == nil || again.Error() != tt.want {
				t.Errorf("a second Parse gave %v after the first error was edited", again)
			}
			if res.Rows != 0 || len(res.Errors) != 0 {
				t.Errorf("result = %+v with a file error", res)
			}
		})
	}
}

// countingReader counts the bytes read from it.
type countingReader struct {
	r io.Reader
	n int
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += n
	return n, err
}

func TestParseStopsAtRow20001(t *testing.T) {
	head := strings.Join(Header, ",") + "\n"
	row := "1,Ann Lee,ann@example.com,Norway,team,2024-01-02\n"
	in := head + strings.Repeat(row, MaxRows+1) + strings.Repeat(row, 50000)
	cr := &countingReader{r: strings.NewReader(in)}
	if _, err := Parse(cr); err == nil {
		t.Fatal("no error")
	}
	if limit := len(head) + (MaxRows+1)*len(row) + 8192; cr.n > limit {
		t.Errorf("read %d bytes, more than %d: Parse kept reading", cr.n, limit)
	}
}

func TestParseAcceptsBOMAndPadding(t *testing.T) {
	good := "1, Ann Lee ,ann@example.com, Norway ,team,2024-01-02\n"
	tests := []struct {
		name string
		in   string
	}{
		{"BOM", "\xef\xbb\xbf" + strings.Join(Header, ",") + "\n" + good},
		{"padded header", " id , name,email,country,plan,signed_up \n" + good},
		{"CRLF and no final newline", strings.Join(Header, ",") + "\r\n" + strings.TrimSuffix(good, "\n")},
		{"quoted field with a comma", strings.Join(Header, ",") + "\n" + `1,"Lee, Ann",ann@example.com,Norway,team,2024-01-02` + "\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := Parse(strings.NewReader(tt.in))
			if err != nil || res.Rows != 1 || len(res.Errors) != 0 {
				t.Fatalf("Parse = %+v, %v", res, err)
			}
		})
	}
}

func TestRowErrors(t *testing.T) {
	in := strings.Join(Header, ",") + "\n" +
		"1,Ann Lee,ann@example.com,Norway,team,2024-01-02\n" +
		"2,Bo Kim,bo-at-example.com,Peru,team,2024-01-02\n" +
		"3,Cy Ode,cy@example.com,Peru,gold,2024-01-02\n" +
		"4,Di Fox,di@example.com,Peru,business,2024-13-02\n" +
		"5,   ,ed@example.com,Peru,starter,2024-01-02\n" +
		"6,Flo Ray,flo@example.com,Peru,starter,2024-02-30\n" +
		"7,,bad,Peru,nope,never\n" +
		"8,Gus Orr,gus@example,Peru,team,2024-01-02\n" +
		"9,Hal Poe,hal@example.com,Peru,Team,2024-01-02\n" +
		"10,Ida Roe,ida@example.com,Peru,gold,2024-13-45\n" +
		"11,,jo@example.com,Peru,team,tomorrow\n"
	res, err := Parse(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	want := []RowError{
		{2, "Row 2: the email is not valid."},
		{3, "Row 3: the plan must be starter, team or business."},
		{4, "Row 4: the sign-up date must be YYYY-MM-DD."},
		{5, "Row 5: the name is empty."},
		{6, "Row 6: the sign-up date must be YYYY-MM-DD."},
		{7, "Row 7: the email is not valid."},
		{8, "Row 8: the email is not valid."},
		{9, "Row 9: the plan must be starter, team or business."},
		{10, "Row 10: the plan must be starter, team or business."},
		{11, "Row 11: the sign-up date must be YYYY-MM-DD."},
	}
	if res.Rows != 11 || fmt.Sprint(res.Errors) != fmt.Sprint(want) {
		t.Errorf("Parse = %d rows, %v\nwant %v", res.Rows, res.Errors, want)
	}
}

func TestSpecSpreadsErrors(t *testing.T) {
	tests := []struct {
		name      string
		rows      int
		errRows   []int
		wantSteps int
		wantAt    map[int][]int // step -> rows
	}{
		{"2000 rows", 2000, []int{1, 100, 101, 2000}, 20, map[int][]int{1: {1, 100}, 2: {101}, 20: {2000}}},
		{"5 rows", 5, []int{1, 5}, 5, map[int][]int{1: {1}, 5: {5}}},
		{"21 rows", 21, []int{20, 21}, 20, map[int][]int{20: {20, 21}}},
		{"1 row", 1, []int{1}, 1, map[int][]int{1: {1}}},
		{"no errors", 300, nil, 20, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := Result{Rows: tt.rows}
			for _, r := range tt.errRows {
				res.Errors = append(res.Errors, RowError{r, fmt.Sprintf("Row %d: x", r)})
			}
			spec := res.Spec("f.csv")
			if spec.Steps != tt.wantSteps || spec.Name != "f.csv" || spec.FailAt != 0 {
				t.Fatalf("spec = %+v", spec)
			}
			if len(spec.StepErrors) != len(tt.wantAt) {
				t.Fatalf("StepErrors = %v, want steps %v", spec.StepErrors, tt.wantAt)
			}
			for step, rows := range tt.wantAt {
				var want []string
				for _, r := range rows {
					want = append(want, fmt.Sprintf("Row %d: x", r))
				}
				if fmt.Sprint(spec.StepErrors[step]) != fmt.Sprint(want) {
					t.Errorf("step %d = %v, want %v", step, spec.StepErrors[step], want)
				}
			}
		})
	}
}
