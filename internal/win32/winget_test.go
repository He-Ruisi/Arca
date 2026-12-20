//go:build windows

package win32

import "testing"

func TestParseWingetUpgradeOutput(t *testing.T) {
	sample := "   -\r   \\\r   |\r\n" +
		"名称                    ID                       版本        可用        源\r\n" +
		"----------------------------------------------------------------------------------\r\n" +
		"Git                     Git.Git                  2.56.0.3    2.56.1.2    winget\r\n" +
		"7-Zip 24.08 (x64)       7zip.7zip                24.08       24.09       winget\r\n" +
		"微信                    Tencent.WeChat           < 3.9.10    3.9.12      winget\r\n" +
		"Microsoft Edge          Microsoft.Edge           131.0.1     131.0.2     msstore\r\n" +
		"4 个可用升级。\r\n"

	got := ParseWingetUpgradeOutput(sample)
	if len(got) != 4 {
		t.Fatalf("len(got) = %d, want 4: %+v", len(got), got)
	}
	if got[0].ID != "Git.Git" || got[0].Version != "2.56.0.3" || got[0].Available != "2.56.1.2" || got[0].Source != "winget" {
		t.Errorf("unexpected row 0: %+v", got[0])
	}
	if got[1].Name != "7-Zip 24.08 (x64)" || got[1].ID != "7zip.7zip" {
		t.Errorf("unexpected row 1: %+v", got[1])
	}
	if got[2].Name != "微信" || got[2].Version != "< 3.9.10" || got[2].Available != "3.9.12" {
		t.Errorf("unexpected row 2: %+v", got[2])
	}
	if got[3].ID != "Microsoft.Edge" || got[3].Source != "msstore" {
		t.Errorf("unexpected row 3: %+v", got[3])
	}
}
