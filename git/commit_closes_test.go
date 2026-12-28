package git

import "testing"

func TestMessageClosing(t *testing.T) {
	cases := []struct {
		name, intent, want string
	}{
		{"closes", "# T\n\n## Request\n\nCloses: o/r#5\n\nFix\n", "T\n\nCloses o/r#5\n\nKogen-Intent: s\n"},
		{"later line", "## Request\n\nFix\n\nCloses: o/r#5\n", "T\n\nKogen-Intent: s\n"},
		{"bare number", "## Request\n\nCloses: #5\n", "T\n\nKogen-Intent: s\n"},
		{"zero", "## Request\n\nCloses: o/r#0\n", "T\n\nKogen-Intent: s\n"},
		{"above heading", "Closes: o/r#5\n\n## Request\n\nFix\n", "T\n\nKogen-Intent: s\n"},
		{"no intent", "", "T\n\nKogen-Intent: s\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := messageClosing("T", "s", tc.intent); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}
