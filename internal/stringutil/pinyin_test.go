package stringutil

import "testing"

func TestPinyinInitials(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{in: "记事本", want: "jsb"},
		{in: "微信", want: "wx"},
		{in: "计算器", want: "jsq"},
		{in: "腾讯QQ", want: "txqq"},
		{in: "Everything 1.4", want: "everything14"},
	}
	for _, tc := range tests {
		if got := PinyinInitials(tc.in); got != tc.want {
			t.Fatalf("PinyinInitials(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestMatchesQuery(t *testing.T) {
	if !MatchesQuery("jsb", "记事本", `C:\Windows\notepad.exe`) {
		t.Fatal("expected pinyin initials query 'jsb' to match '记事本'")
	}
	if !MatchesQuery("wx", "微信 (WeChat)") {
		t.Fatal("expected 'wx' to match '微信 (WeChat)'")
	}
	if !MatchesQuery("notepad", "记事本", `C:\Windows\notepad.exe`) {
		t.Fatal("expected substring 'notepad' to match path")
	}
	if MatchesQuery("xyz", "记事本", `C:\Windows\notepad.exe`) {
		t.Fatal("did not expect 'xyz' to match")
	}
}

