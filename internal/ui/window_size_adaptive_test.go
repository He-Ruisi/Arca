//go:build windows

package ui

import "testing"

func TestComputeAdaptiveWindowSize(t *testing.T) {
	tests := []struct {
		name      string
		workW     int
		workH     int
		wantInitW int
		wantInitH int
	}{
		{name: "fallback zero", workW: 0, workH: 0, wantInitW: 1200, wantInitH: 850},
		{name: "4K display", workW: 2560, workH: 1392, wantInitW: 1200, wantInitH: 850},
		{name: "1080p 100%", workW: 1920, workH: 1040, wantInitW: 1200, wantInitH: 850},
		{name: "1080p 125%", workW: 1536, workH: 824, wantInitW: 1200, wantInitH: 725},
		{name: "1080p 150%", workW: 1280, workH: 680, wantInitW: 1152, wantInitH: 598},
		{name: "small screen", workW: 1024, workH: 600, wantInitW: 921, wantInitH: 552},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			initW, initH, minW, minH := computeAdaptiveWindowSize(tc.workW, tc.workH)
			if initW != tc.wantInitW || initH != tc.wantInitH {
				t.Fatalf("computeAdaptiveWindowSize(%d, %d) init = %dx%d, want %dx%d", tc.workW, tc.workH, initW, initH, tc.wantInitW, tc.wantInitH)
			}
			if minW <= 0 || minH <= 0 || minW > initW || minH > initH {
				t.Fatalf("invalid minimum size %dx%d for init %dx%d", minW, minH, initW, initH)
			}
			if tc.workW > 0 && tc.workH > 0 {
				if initW > tc.workW || initH > tc.workH {
					t.Fatalf("init size %dx%d exceeds work area %dx%d", initW, initH, tc.workW, tc.workH)
				}
			}
		})
	}
}

