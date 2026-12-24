package verify

import (
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

func TestRT62_AfterRunSkipsWalkDotFolderAndOutsideProject(t *testing.T) {
	rd := "d"
	proj := "/repo"
	cwd := "/repo"
	seq := int64(3)
	same := store.CallStateSame
	cases := []struct {
		name     string
		paths    []string
		wantNil  bool
		wantMove bool
	}{
		{"dot-folder", []string{".conf/app.py"}, false, false},
		{"nested-dot-folder", []string{"pkg/.cargo/config.toml"}, false, false},
		{"outside-project", []string{"../other/file.py"}, false, false},
		{"normal-ignored-file", []string{"build/ignored.log"}, true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := &store.Declaration{
				Seq:      1,
				ToolName: "Bash",
				DeclarationV5: store.DeclarationV5{
					Project:      &proj,
					CWD:          &cwd,
					WrittenPaths: tc.paths,
				},
				Shape: shape.Shape{
					AfterRun: &shape.AfterRun{Paths: len(tc.paths)},
				},
			}
			x := &store.Execution{Seq: &seq, RunnerDigest: &rd, CallState: &same}
			ar, _, moved := afterRunOf(d, x)
			if (ar == nil) != tc.wantNil || moved != tc.wantMove {
				t.Errorf("%s: got ar=%+v moved=%v, want nil=%v moved=%v", tc.name, ar, moved, tc.wantNil, tc.wantMove)
			}
		})
	}
}
