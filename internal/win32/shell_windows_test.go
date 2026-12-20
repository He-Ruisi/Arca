//go:build windows

package win32

import "testing"

func TestIsURLTarget(t *testing.T) {
	cases := []struct {
		input string
		want  bool
	}{
		{"https://awesomemygo.dev", true},
		{"http://localhost:8080/app", true},
		{"ms-settings:display", true},
		{"mailto:a@b.com", true},
		{"file:///C:/test.html", true},
		{`C:\Program Files\app.exe`, false},
		{`.\app.exe`, false},
		{"", false},
	}
	for _, tc := range cases {
		if got := isURLTarget(tc.input); got != tc.want {
			t.Errorf("isURLTarget(%q) = %v, want %v", tc.input, got, tc.want)
		}
	}
}
