package messagespostgres

import "testing"

func TestSubstringPattern(t *testing.T) {
	tests := []struct {
		name string
		text string
		want string
	}{
		{
			name: "ordinary text",
			text: "hello",
			want: "%hello%",
		},
		{
			name: "percent",
			text: "10%",
			want: "%10!%%",
		},
		{
			name: "underscore",
			text: "a_b",
			want: "%a!_b%",
		},
		{
			name: "escape character",
			text: "a!b",
			want: "%a!!b%",
		},
		{
			name: "combined characters",
			text: "!_%",
			want: "%!!!_!%%",
		},
		{
			name: "backslash is literal",
			text: `a\b`,
			want: `%a\b%`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := substringPattern(tt.text)

			if got != tt.want {
				t.Fatalf(
					"pattern = %q, want %q",
					got,
					tt.want,
				)
			}
		})
	}
}
