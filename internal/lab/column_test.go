package lab

import "testing"

func TestColumnLabel(t *testing.T) {
	tests := []struct {
		col  Column
		want string
	}{
		{DSSDK, "Datastar + SDK"},
		{DSRaw, "Datastar, raw"},
		{HTMX, "htmx 4"},
		{Column("elm"), "elm"},
	}
	for _, tt := range tests {
		if got := tt.col.Label(); got != tt.want {
			t.Errorf("Column(%q).Label() = %q, want %q", tt.col, got, tt.want)
		}
	}
}
