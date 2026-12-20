package service

import (
	"testing"

	"arca/internal/model"
	"arca/internal/win32"
)

func TestMatchWingetUpgrade(t *testing.T) {
	upgrades := []win32.WingetUpgrade{
		{Name: "Git", ID: "Git.Git", Version: "2.56.0", Available: "2.56.1", Source: "winget"},
		{Name: "7-Zip", ID: "7zip.7zip", Version: "24.08", Available: "24.09", Source: "winget"},
		{Name: "微信", ID: "Tencent.WeChat", Version: "3.9.10", Available: "3.9.12", Source: "winget"},
	}

	cases := []struct {
		app    model.MergedApp
		wantID string
		wantOK bool
	}{
		{model.MergedApp{RawName: "Git"}, "Git.Git", true},
		{model.MergedApp{RawName: "7-Zip 24.08 (x64)"}, "7zip.7zip", true},
		{model.MergedApp{RawName: "微信 (64-bit)"}, "Tencent.WeChat", true},
		{model.MergedApp{RawName: "Some Unrelated App"}, "", false},
	}

	for _, tc := range cases {
		got, ok := MatchWingetUpgrade(tc.app, upgrades)
		if ok != tc.wantOK || got.ID != tc.wantID {
			t.Errorf("MatchWingetUpgrade(%q) = (%q, %v), want (%q, %v)", tc.app.RawName, got.ID, ok, tc.wantID, tc.wantOK)
		}
	}
}
