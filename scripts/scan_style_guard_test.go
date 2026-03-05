package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAnalyzeTypeFileNameConsistency_WithCompanionTestFile(t *testing.T) {
	root := t.TempDir()
	mainPath := filepath.Join(root, "cvd_file_mgr.go")
	if err := os.WriteFile(mainPath, []byte("package cvd\n"), 0644); err != nil {
		t.Fatalf("write main file: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "cvd_file_mgr_test.go"), []byte("package cvd\n"), 0644); err != nil {
		t.Fatalf("write test file: %v", err)
	}

	issues := analyzeTypeFileNameConsistency(mainPath, "cvd_file_mgr.go", "cvd_file_mgr", []declaredType{
		{
			Name: "CvdFileManager",
			Line: 8,
		},
	})

	if len(issues) != 2 {
		t.Fatalf("expected 2 issues, got %d: %+v", len(issues), issues)
	}
	if issues[0].Rule != "type_file_name_out_of_sync" {
		t.Fatalf("expected first rule type_file_name_out_of_sync, got %q", issues[0].Rule)
	}
	if issues[1].Rule != "type_test_file_name_out_of_sync" {
		t.Fatalf("expected second rule type_test_file_name_out_of_sync, got %q", issues[1].Rule)
	}
}

func TestAnalyzeTypeFileNameConsistency_NoIssueWhenMatched(t *testing.T) {
	root := t.TempDir()
	mainPath := filepath.Join(root, "cvd_file_manager.go")
	if err := os.WriteFile(mainPath, []byte("package cvd\n"), 0644); err != nil {
		t.Fatalf("write main file: %v", err)
	}

	issues := analyzeTypeFileNameConsistency(mainPath, "cvd_file_manager.go", "cvd_file_manager", []declaredType{
		{
			Name: "CvdFileManager",
			Line: 4,
		},
	})
	if len(issues) != 0 {
		t.Fatalf("expected no issues, got %+v", issues)
	}
}

func TestAnalyzePackageName_BlacklistToken(t *testing.T) {
	issues := analyzePackageName(
		"internal/cvd/file.go",
		1,
		"cvdfilemgr",
		map[string]bool{},
		map[string]bool{"mgr": true},
	)

	if len(issues) != 1 {
		t.Fatalf("expected 1 issue, got %d: %+v", len(issues), issues)
	}
	if issues[0].Rule != "package_name_blacklist_token" {
		t.Fatalf("expected package_name_blacklist_token, got %q", issues[0].Rule)
	}
}

func TestIsLikelyTypeDerivedFile(t *testing.T) {
	if !isLikelyTypeDerivedFile("cvd_file_mgr", "cvd_file_manager") {
		t.Fatal("expected cvd_file_mgr and cvd_file_manager to be treated as derived names")
	}
	if isLikelyTypeDerivedFile("service", "cvd_file_manager") {
		t.Fatal("expected unrelated names to be false")
	}
}
