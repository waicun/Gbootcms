package upgrade

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompareVersions(t *testing.T) {
	tests := []struct {
		v1       string
		v2       string
		expected int
	}{
		{"v1.0.1", "v1.0.0", 1},
		{"v1.0.0", "v1.0.1", -1},
		{"v1.0.0", "v1.0.0", 0},
		{"1.0.10", "1.0.2", 1},
		{"v1.1.0", "v1.0.9", 1},
		{"1.0", "1.0.0", 0},
		{"v2.0.0", "v1.9.9", 1},
	}

	for _, tt := range tests {
		res := CompareVersions(tt.v1, tt.v2)
		if res != tt.expected {
			t.Errorf("CompareVersions(%s, %s) = %d, expected %d", tt.v1, tt.v2, res, tt.expected)
		}
	}
}

func TestMatchTargetAsset(t *testing.T) {
	assets := []ReleaseAsset{
		{Name: "gbootcms-linux.tar.gz", BrowserDownloadURL: "https://example.com/linux.tar.gz"},
		{Name: "gbootcms-windows.zip", BrowserDownloadURL: "https://example.com/windows.zip"},
	}

	linuxAsset := MatchTargetAsset(assets, "linux", "amd64")
	if linuxAsset == nil || linuxAsset.Name != "gbootcms-linux.tar.gz" {
		t.Errorf("Expected linux asset, got %v", linuxAsset)
	}

	winAsset := MatchTargetAsset(assets, "windows", "amd64")
	if winAsset == nil || winAsset.Name != "gbootcms-windows.zip" {
		t.Errorf("Expected windows asset, got %v", winAsset)
	}

	unknownAsset := MatchTargetAsset(assets, "darwin", "arm64")
	if unknownAsset != nil {
		t.Errorf("Expected nil for darwin, got %v", unknownAsset)
	}
}

func TestExtractBinaryFromTarGz(t *testing.T) {
	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gw)

	content := []byte("#!/bin/sh\necho ok")
	hdr := &tar.Header{
		Name: "bin/gbootcms",
		Mode: 0755,
		Size: int64(len(content)),
	}
	if err := tw.WriteHeader(hdr); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(content); err != nil {
		t.Fatal(err)
	}
	tw.Close()
	gw.Close()

	extracted, err := ExtractBinaryFromTarGz(buf.Bytes())
	if err != nil {
		t.Fatalf("ExtractBinaryFromTarGz failed: %v", err)
	}
	if !bytes.Equal(extracted, content) {
		t.Errorf("Extracted bytes mismatch: got %s, expected %s", string(extracted), string(content))
	}
}

func TestExtractBinaryFromZip(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	content := []byte("MZdummyexe")
	f, err := zw.Create("bin/gbootcms.exe")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write(content); err != nil {
		t.Fatal(err)
	}
	zw.Close()

	extracted, err := ExtractBinaryFromZip(buf.Bytes())
	if err != nil {
		t.Fatalf("ExtractBinaryFromZip failed: %v", err)
	}
	if !bytes.Equal(extracted, content) {
		t.Errorf("Extracted bytes mismatch: got %s, expected %s", string(extracted), string(content))
	}
}

func TestMatchTargetAssetExactArch(t *testing.T) {
	assets := []ReleaseAsset{
		{Name: "gbootcms-linux-arm64.tar.gz", BrowserDownloadURL: "https://example.com/arm64.tar.gz"},
		{Name: "gbootcms-linux-amd64.tar.gz", BrowserDownloadURL: "https://example.com/amd64.tar.gz"},
		{Name: "gbootcms-windows-amd64.zip", BrowserDownloadURL: "https://example.com/win-amd64.zip"},
		{Name: "gbootcms-windows-arm64.zip", BrowserDownloadURL: "https://example.com/win-arm64.zip"},
	}

	linuxAmd := MatchTargetAsset(assets, "linux", "amd64")
	if linuxAmd == nil || linuxAmd.Name != "gbootcms-linux-amd64.tar.gz" {
		t.Fatalf("Expected linux-amd64, got %v", linuxAmd)
	}

	linuxArm := MatchTargetAsset(assets, "linux", "arm64")
	if linuxArm == nil || linuxArm.Name != "gbootcms-linux-arm64.tar.gz" {
		t.Fatalf("Expected linux-arm64, got %v", linuxArm)
	}

	winAmd := MatchTargetAsset(assets, "windows", "amd64")
	if winAmd == nil || winAmd.Name != "gbootcms-windows-amd64.zip" {
		t.Fatalf("Expected windows-amd64, got %v", winAmd)
	}

	winArm := MatchTargetAsset(assets, "windows", "arm64")
	if winArm == nil || winArm.Name != "gbootcms-windows-arm64.zip" {
		t.Fatalf("Expected windows-arm64, got %v", winArm)
	}
}

func TestCheckWritePermission(t *testing.T) {
	tempDir := t.TempDir()
	dummyExec := filepath.Join(tempDir, "gbootcms")
	if err := os.WriteFile(dummyExec, []byte("dummy-bin"), 0755); err != nil {
		t.Fatalf("Failed to create dummy binary: %v", err)
	}

	// 驗證正常目錄可寫
	if err := CheckWritePermission(dummyExec); err != nil {
		t.Fatalf("CheckWritePermission should succeed, got error: %v", err)
	}

	// 驗證臨時測試檔案已被及時清理
	entries, err := os.ReadDir(tempDir)
	if err != nil {
		t.Fatalf("Failed to read dir: %v", err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".perm_test_") {
			t.Fatalf("Temporary permission file was not cleaned up: %s", entry.Name())
		}
	}
}

func TestBackupAndRestoreBinary(t *testing.T) {
	tempDir := t.TempDir()
	dummyExec := filepath.Join(tempDir, "gbootcms")
	originalContent := []byte("original-binary-v1.0.0")
	if err := os.WriteFile(dummyExec, originalContent, 0755); err != nil {
		t.Fatalf("Failed to create dummy binary: %v", err)
	}

	// 1. 測試建立備份
	bakPath, err := BackupCurrentBinary(dummyExec)
	if err != nil {
		t.Fatalf("BackupCurrentBinary failed: %v", err)
	}
	if bakPath != dummyExec+".bak" {
		t.Fatalf("Expected bakPath to be %s, got %s", dummyExec+".bak", bakPath)
	}

	bakData, err := os.ReadFile(bakPath)
	if err != nil {
		t.Fatalf("Failed to read backup file: %v", err)
	}
	if !bytes.Equal(bakData, originalContent) {
		t.Fatalf("Backup content mismatch: got %s, expected %s", string(bakData), string(originalContent))
	}

	// 2. 模擬更新失敗或二進制損壞
	brokenContent := []byte("broken-binary-corrupted")
	if err := os.WriteFile(dummyExec, brokenContent, 0755); err != nil {
		t.Fatalf("Failed to write broken binary: %v", err)
	}

	// 3. 測試還原備份
	if err := RestoreBackupBinary(bakPath, dummyExec); err != nil {
		t.Fatalf("RestoreBackupBinary failed: %v", err)
	}

	restoredData, err := os.ReadFile(dummyExec)
	if err != nil {
		t.Fatalf("Failed to read restored binary: %v", err)
	}
	if !bytes.Equal(restoredData, originalContent) {
		t.Fatalf("Restored content mismatch: got %s, expected %s", string(restoredData), string(originalContent))
	}
}
