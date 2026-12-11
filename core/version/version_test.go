package version

import (
	"testing"
	"time"
)

func TestVersionNormalization(t *testing.T) {
	tests := []struct {
		name       string
		rawVersion string
		wantClean  string
		wantFull   string
		wantUpper  string
	}{
		{"pure semantic", "1.0.1", "1.0.1", "v1.0.1", "V1.0.1"},
		{"with lower v", "v1.0.1", "1.0.1", "v1.0.1", "V1.0.1"},
		{"with upper V", "V1.0.1", "1.0.1", "v1.0.1", "V1.0.1"},
		{"with duplicate Vv", "Vv1.0.1", "1.0.1", "v1.0.1", "V1.0.1"},
		{"with whitespace", "  v1.0.2 \n", "1.0.2", "v1.0.2", "V1.0.2"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			orig := Version
			defer func() { Version = orig }()
			Version = tt.rawVersion

			if got := Clean(); got != tt.wantClean {
				t.Errorf("Clean() = %v, want %v", got, tt.wantClean)
			}
			if got := Full(); got != tt.wantFull {
				t.Errorf("Full() = %v, want %v", got, tt.wantFull)
			}
			if got := Format("V"); got != tt.wantUpper {
				t.Errorf("Format('V') = %v, want %v", got, tt.wantUpper)
			}
		})
	}
}

func TestFormatVariants(t *testing.T) {
	orig := Version
	defer func() { Version = orig }()
	Version = "1.0.1"

	cases := []struct {
		name   string
		prefix string
		want   string
	}{
		{"upper V", "V", "V1.0.1"},
		{"lower v", "v", "v1.0.1"},
		{"duplicate Vv", "Vv", "V1.0.1"},
		{"duplicate vv", "vv", "v1.0.1"},
		{"empty prefix", "", "v1.0.1"},
		{"whitespace around prefix", "  V  ", "V1.0.1"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Format(c.prefix); got != c.want {
				t.Errorf("Format(%q) = %v, want %v", c.prefix, got, c.want)
			}
		})
	}
}

func TestUptime(t *testing.T) {
	orig := StartTime
	defer func() { StartTime = orig }()

	StartTime = time.Now().Add(-25 * time.Hour)
	up := Uptime()
	if up == "" {
		t.Errorf("Uptime() should not be empty")
	}
}
