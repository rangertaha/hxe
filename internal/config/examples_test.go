package config

import (
	"path/filepath"
	"testing"
)

// Every program file shipped in examples/ must parse.
func TestExamplePrograms(t *testing.T) {
	files, _ := filepath.Glob("../../examples/*/*.hcl")
	if len(files) == 0 {
		t.Fatal("no example program files found")
	}
	for _, f := range files {
		progs, err := LoadProgramConfig(f)
		if err != nil {
			t.Errorf("%s: %v", f, err)
			continue
		}
		for _, p := range progs {
			if p.Name == "" || p.Exec == "" {
				t.Errorf("%s: program %q needs a name and exec", f, p.Name)
			}
		}
	}
}

// The default agent config written on first run must parse.
func TestDefaultAgentConfig(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, AGENT_CONFIG_FILE)
	if err := createFileIfNotExists(file, DefaultAgentConfig); err != nil {
		t.Fatal(err)
	}
	cfg, err := NewAgentConfig(AgentFileOpts(file))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Server.Host != "127.0.0.1" || len(cfg.Services) != 1 {
		t.Errorf("unexpected default config: %+v", cfg)
	}
}

// A relative pwd in a program file is relative to the file.
func TestRelativePwd(t *testing.T) {
	progs, err := LoadProgramConfig("../../examples/python/program.hcl")
	if err != nil {
		t.Fatal(err)
	}
	want, _ := filepath.Abs("../../examples/python")
	if progs[0].Dir != want {
		t.Errorf("pwd = %q, want %q", progs[0].Dir, want)
	}
}
