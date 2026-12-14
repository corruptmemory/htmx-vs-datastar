package users

import (
	"net/url"
	"reflect"
	"strings"
	"testing"
)

func TestParseQueryNormalizes(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want Query
	}{
		{"empty", "", Query{Sort: SortName, Page: 1}},
		{"big page kept", "page=999", Query{Sort: SortName, Page: 999}},
		{"negative page", "page=-3", Query{Sort: SortName, Page: 1}},
		{"junk page", "page=x", Query{Sort: SortName, Page: 1}},
		{"bogus sort", "sort=bogus", Query{Sort: SortName, Page: 1}},
		{"bogus role", "role=nobody", Query{Sort: SortName, Page: 1}},
		{"known role", "role=editor", Query{Role: RoleEditor, Sort: SortName, Page: 1}},
		{"desc maybe", "desc=maybe", Query{Sort: SortName, Page: 1}},
		{"desc 1", "desc=1", Query{Sort: SortName, Desc: true, Page: 1}},
		{"desc true", "desc=true", Query{Sort: SortName, Desc: true, Page: 1}},
		{"long q", "q=" + strings.Repeat("x", 500), Query{Q: strings.Repeat("x", MaxQuery), Sort: SortName, Page: 1}},
		{"long multibyte q", "q=" + strings.Repeat("é", 500), Query{Q: strings.Repeat("é", MaxQuery), Sort: SortName, Page: 1}},
		{"trimmed q", "q=" + url.QueryEscape("  ada  "), Query{Q: "ada", Sort: SortName, Page: 1}},
		{"long q cut at a space", "q=" + url.QueryEscape(strings.Repeat("x", MaxQuery-1)+" y"), Query{Q: strings.Repeat("x", MaxQuery-1), Sort: SortName, Page: 1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v, err := url.ParseQuery(tt.in)
			if err != nil {
				t.Fatal(err)
			}
			if got := ParseQuery(v); got != tt.want {
				t.Errorf("ParseQuery(%q) = %+v, want %+v", tt.in, got, tt.want)
			}
		})
	}
}

func TestValuesRoundTrip(t *testing.T) {
	tests := []struct {
		name string
		q    Query
	}{
		{"role", Query{Role: RoleAdmin}},
		{"q", Query{Q: "ada lee"}},
		{"sort desc", Query{Sort: SortCreated, Desc: true}},
		{"page", Query{Page: 7}},
		{"everything", Query{Q: "x&y=z", Role: RoleViewer, Sort: SortEmail, Desc: true, Page: 3}},
		{"unnormalized", Query{Q: "  pad ", Role: "nobody", Sort: "bogus", Page: -2}},
		{"long q cut at a space", Query{Q: strings.Repeat("x", MaxQuery-1) + " y"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ParseQuery(tt.q.Values())
			if want := tt.q.Normalize(); got != want {
				t.Errorf("round trip = %+v, want %+v", got, want)
			}
		})
	}
	if v := (Query{}).Normalize().Values(); len(v) != 0 {
		t.Errorf("default Values = %v, want empty", v)
	}
	if v := (Query{}).Values(); len(v) != 0 {
		t.Errorf("zero Values = %v, want empty", v)
	}
	want := url.Values{"q": {"a"}, "role": {"admin"}, "sort": {"email"}, "desc": {"1"}, "page": {"2"}}
	got := Query{Q: "a", Role: RoleAdmin, Sort: SortEmail, Desc: true, Page: 2}.Values()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Values = %v, want %v", got, want)
	}
}

func TestValidationError(t *testing.T) {
	e := &ValidationError{Errors: []FieldError{{"name", "Enter a name."}, {"role", "Choose a role."}}}
	if e.For("name") != "Enter a name." || e.For("email") != "" || e.For("role") != "Choose a role." {
		t.Errorf("For: %q %q %q", e.For("name"), e.For("email"), e.For("role"))
	}
	if !strings.Contains(e.Error(), "Enter a name.") {
		t.Errorf("Error = %q", e.Error())
	}
}
