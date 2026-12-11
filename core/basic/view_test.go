package basic

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestProcessPongo2Constants_AppVersion(t *testing.T) {
	testCases := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "bare APP_VERSION",
			input:    "<title>{CMSNAME}-{APP_VERSION}</title>",
			expected: "<title>{{ CmsName }}-{{ AppVersion }}</title>",
		},
		{
			name:     "uppercase V prefix",
			input:    "<span class=\"layui-badge\">V{APP_VERSION}</span>",
			expected: "<span class=\"layui-badge\">{{ AppVersion }}</span>",
		},
		{
			name:     "lowercase v prefix",
			input:    "<span class=\"layui-badge\">v{APP_VERSION}</span>",
			expected: "<span class=\"layui-badge\">{{ AppVersion }}</span>",
		},
		{
			name:     "mixed template with V{APP_VERSION} and {APP_VERSION}",
			input:    "<title>{CMSNAME}-{APP_VERSION}-{RELEASE_TIME}</title> Logo: V{APP_VERSION}",
			expected: "<title>{{ CmsName }}-{{ AppVersion }}-{{ ReleaseTime }}</title> Logo: {{ AppVersion }}",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			output := processPongo2Constants(tc.input)
			if output != tc.expected {
				t.Errorf("processPongo2Constants(%q)\n got:  %q\n want: %q", tc.input, output, tc.expected)
			}
			if strings.Contains(output, "V{{ AppVersion }}") || strings.Contains(output, "v{{ AppVersion }}") {
				t.Errorf("output contains duplicate V: %q", output)
			}
		})
	}
}

func TestConvertPbootToPongo2_AppVersion(t *testing.T) {
	inputs := []string{
		`<title>{CMSNAME}管理中心-{APP_VERSION}-{RELEASE_TIME}</title>`,
		`{CMSNAME} <span class="layui-badge">V{APP_VERSION}</span>`,
		`{CMSNAME} <span class="layui-badge">v{APP_VERSION}</span>`,
		`{CMSNAME} <span class="layui-badge">{APP_VERSION}</span>`,
	}

	for _, in := range inputs {
		out := convertPbootToPongo2(in)
		if strings.Contains(out, "V{{ AppVersion }}") || strings.Contains(out, "v{{ AppVersion }}") {
			t.Errorf("convertPbootToPongo2(%q) produced duplicate 'V' prefix in output: %q", in, out)
		}
		if !strings.Contains(out, "{{ AppVersion }}") {
			t.Errorf("convertPbootToPongo2(%q) missing {{ AppVersion }}: %q", in, out)
		}
	}
}

func TestCompileAdminViews_UpgradeAndHome(t *testing.T) {
	InitViewEngine("../../template", "../../apps/admin/view")

	views := []string{
		"system/upgrade.html",
		"system/home.html",
		"index.html",
		"common/head.html",
	}

	for _, v := range views {
		t.Run(v, func(t *testing.T) {
			tmpl, err := compileAdminView(v)
			if err != nil {
				t.Fatalf("Failed to compile view %s: %v", v, err)
			}
			if tmpl == nil {
				t.Fatalf("Compiled template %s is nil", v)
			}
			// Test execution with empty / standard context
			rendered, err := tmpl.Execute(map[string]interface{}{
				"CmsName":     "Gbootcms",
				"AppVersion":  "v1.0.1",
				"ReleaseTime": "2026-10-30",
				"GitCommit":   "abcdef1",
				"Repo":        "test/repo",
				"GoVersion":   "go1.23",
				"OS":          "linux",
				"Arch":        "amd64",
			})
			if err != nil {
				t.Fatalf("Failed to execute template %s: %v", v, err)
			}
			if strings.Contains(rendered, "Vv") || strings.Contains(rendered, "VV") {
				t.Fatalf("Duplicate 'V' detected in rendered output of %s", v)
			}
			if strings.Contains(rendered, "v1.0.1") && !strings.Contains(rendered, "Gbootcms") {
				t.Fatalf("Expected CmsName to be present in %s", v)
			}
		})
	}
}

func TestSetDebug_ControlsDiskOutput(t *testing.T) {
	InitViewEngine("../../template", "../../apps/admin/view")

	tmpDir := t.TempDir()
	t.Cleanup(func() {
		SetDebug(false, "runtime")
	})

	// 1. debug=false -> must not write any pongo2_debug_*.html file
	SetDebug(false, tmpDir)
	if _, err := compileAdminView("index.html"); err != nil {
		t.Fatalf("compileAdminView failed: %v", err)
	}
	entries, err := os.ReadDir(tmpDir)
	if err != nil {
		t.Fatalf("ReadDir failed: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("expected no debug files when debug=false, got %d", len(entries))
	}

	// 2. debug=true -> must write pongo2_debug_index.html into configured runtimeDir
	SetDebug(true, tmpDir)
	if _, err := compileAdminView("index.html"); err != nil {
		t.Fatalf("compileAdminView failed: %v", err)
	}
	debugFile := filepath.Join(tmpDir, "pongo2_debug_index.html")
	if _, err := os.Stat(debugFile); err != nil {
		t.Fatalf("expected debug file %s to exist when debug=true: %v", debugFile, err)
	}
}
