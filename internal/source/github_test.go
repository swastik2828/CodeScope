package source

import "testing"

func TestParseTarget(t *testing.T) {
	tests := []struct {
		input      string
		wantOwner  string
		wantRepo   string
		wantBranch string
		wantErr    bool
	}{
		{"https://github.com/swastik2828/CodeScope", "swastik2828", "CodeScope", "", false},
		{"https://www.github.com/swastik2828/CodeScope.git", "swastik2828", "CodeScope", "", false},
		{"https://github.com/swastik2828/CodeScope/tree/feature/multi-lang", "swastik2828", "CodeScope", "feature/multi-lang", false},
		{"https://github.com/swastik2828/CodeScope?tab=readme-ov-file#top", "swastik2828", "CodeScope", "", false},
		{"github.com/swastik2828/CodeScope/", "swastik2828", "CodeScope", "", false},
		{"git@github.com:swastik2828/CodeScope.git", "swastik2828", "CodeScope", "", false},
		{"swastik2828/CodeScope", "swastik2828", "CodeScope", "", false},
		{"not-a-repo", "", "", "", true},
		{"https://github.com/onlyowner/", "", "", "", true},
	}

	for _, tc := range tests {
		owner, repo, branch, err := ParseTarget(tc.input)
		if tc.wantErr {
			if err == nil {
				t.Errorf("ParseTarget(%q): expected error, got nil", tc.input)
			}
			continue
		}
		if err != nil {
			t.Errorf("ParseTarget(%q): unexpected error: %v", tc.input, err)
			continue
		}
		if owner != tc.wantOwner || repo != tc.wantRepo || branch != tc.wantBranch {
			t.Errorf("ParseTarget(%q) = (%q, %q, %q), want (%q, %q, %q)",
				tc.input, owner, repo, branch, tc.wantOwner, tc.wantRepo, tc.wantBranch)
		}
	}
}
