package ir

import "testing"

func TestCountLinesAndPythonLines(t *testing.T) {
	goSrc := []byte("// comment\n\npackage main\n/* block\ncomment */\nfunc main() {}\n")
	m := CountLines(goSrc, "//", "/*", "*/")
	if m.Total != 6 || m.Blank != 1 || m.Comment != 3 || m.Code != 2 {
		t.Errorf("unexpected Go line metrics: %+v", m)
	}

	pySrc := []byte("# comment\n\n\"\"\"doc\nstring\"\"\"\ndef f():\n    return 1\n")
	pm := CountPythonLines(pySrc)
	if pm.Total != 6 || pm.Blank != 1 || pm.Comment != 3 || pm.Code != 2 {
		t.Errorf("unexpected Python line metrics: %+v", pm)
	}
}
