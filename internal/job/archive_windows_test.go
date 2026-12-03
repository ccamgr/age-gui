package job

import "testing"

func TestArchivePathAcrossVolumes(t *testing.T) {
	for _, tc := range []struct {
		root, output string
		inside       bool
	}{
		{`C:\photos`, `D:\backup\photos.tar.age`, false},
		{`C:\photos`, `C:\photos\output.tar.age`, true},
		{`C:\photos`, `C:\photos.tar.age`, false},
		{`\\server\one\photos`, `\\server\two\photos.tar.age`, false},
	} {
		got, err := pathInside(tc.root, tc.output)
		if err != nil || got != tc.inside {
			t.Errorf("pathInside(%q, %q) = %v, %v", tc.root, tc.output, got, err)
		}
	}
}
