package main

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/rogpeppe/go-internal/testscript"
)

func TestMain(m *testing.M) {
	testscript.Main(m, fakeCommands())
}

func TestScripts(t *testing.T) {
	ralphHome, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	testscript.Run(t, testscript.Params{
		Dir:                 filepath.Join("..", "..", "testdata", "script"),
		RequireExplicitExec: true,
		Setup: func(env *testscript.Env) error {
			env.Setenv("RALPH_HOME", ralphHome)
			env.Setenv("RALPH_HOME_REPO", ralphHome)
			return setupFakes(env)
		},
		Cmds: map[string]func(ts *testscript.TestScript, neg bool, args []string){
			"install-ralph": installRalph,
			"fake-vm-tools": fakeVMTools,
		},
	})
}

// installRalph puts a copy of the ralph binary into a folder: install-ralph <dir> creates <dir>/ralph.
func installRalph(ts *testscript.TestScript, neg bool, args []string) {
	if neg || len(args) != 1 {
		ts.Fatalf("usage: install-ralph <dir>")
	}
	src, err := exec.LookPath("ralph")
	ts.Check(err)
	dir := ts.MkAbs(args[0])
	ts.Check(os.MkdirAll(dir, 0o755))
	ts.Check(copyFile(src, filepath.Join(dir, "ralph")))
}

func copyFile(src, dst string) (err error) {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, in.Close()) }()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, out.Close()) }()
	_, err = io.Copy(out, in)
	return err
}
