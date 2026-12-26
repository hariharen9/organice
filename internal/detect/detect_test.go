package detect

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func TestCompoundExt(t *testing.T) {
	cases := map[string]string{
		"backup.tar.gz":   ".tar.gz",
		"archive.TAR.BZ2": ".tar.bz2",
		"types.d.ts":      ".d.ts",
		"app.env.local":   ".env.local",
		"photo.JPG":       ".jpg",
		"README":          "",
	}
	for in, want := range cases {
		if got := CompoundExt(in); got != want {
			t.Errorf("CompoundExt(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestClassifyByHeuristic(t *testing.T) {
	cases := []struct {
		name string
		want string
	}{
		{"IMG_4821_backup", "Images"},
		{"Screen Shot 2026-01-01", "Images"},
		{"README", "Documents & Text"},
		{"Dockerfile", "Code & Scripts"},
		{"Makefile", "Code & Scripts"},
		{".gitignore", "Data & Config"},
		{"MyApp_Setup_v2", "Applications & Archives"},
		{"random_blob_xyz", ""},
	}
	for _, tc := range cases {
		got, _ := ClassifyByHeuristic(tc.name)
		if got != tc.want {
			t.Errorf("ClassifyByHeuristic(%q) = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestMagicDetection(t *testing.T) {
	dir := t.TempDir()

	writeFile := func(name string, data []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}

	pdf := writeFile("resume_backup", []byte("%PDF-1.7\n1 0 obj\n"))
	if res, ok := Magic(pdf); !ok || res.Category != "PDF Documents" {
		t.Errorf("PDF magic failed: ok=%v res=%+v", ok, res)
	}

	png := writeFile("mystery_img", append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 32)...))
	if res, ok := Magic(png); !ok || res.Category != "Images" {
		t.Errorf("PNG magic failed: ok=%v res=%+v", ok, res)
	}

	sqlite := writeFile("mydata", append([]byte("SQLite format 3\x00"), make([]byte, 64)...))
	if res, ok := Magic(sqlite); !ok || res.Category != "Databases" {
		t.Errorf("SQLite magic failed: ok=%v res=%+v", ok, res)
	}

	script := writeFile("deploy", []byte("#!/usr/bin/env python3\nprint('hi')\n"))
	if res, ok := Magic(script); !ok || res.Category != "Code & Scripts" {
		t.Errorf("shebang magic failed: ok=%v res=%+v", ok, res)
	}

	jsonF := writeFile("payload", []byte(`{"hello": "world", "count": 42}`))
	if res, ok := Magic(jsonF); !ok || res.Category != "Data & Config" {
		t.Errorf("JSON magic failed: ok=%v res=%+v", ok, res)
	}

	// DOCX container inside extensionless ZIP
	docxPath := filepath.Join(dir, "unnamed_doc")
	f, err := os.Create(docxPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, _ := zw.Create("word/document.xml")
	_, _ = w.Write([]byte("<w:document/>"))
	_ = zw.Close()
	_ = f.Close()

	if res, ok := Magic(docxPath); !ok || res.Category != "Word Documents" {
		t.Errorf("DOCX container magic failed: ok=%v res=%+v", ok, res)
	}
}
