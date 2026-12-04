package main

import "testing"

func TestParseAuthArgs(t *testing.T) {
	opts, help, err := parseAuthArgs([]string{"--env", "hpc", "-ghz", "--non-interactive"})
	if err != nil || help {
		t.Fatalf("parseAuthArgs(-ghz) = (%+v, %v, %v)", opts, help, err)
	}
	if opts.Env != "hpc" || !opts.GitHub || !opts.HF || !opts.Zenodo || !opts.NonInteractive {
		t.Fatalf("unexpected opts: %+v", opts)
	}

	_, help, err = parseAuthArgs([]string{"-h"})
	if err != nil || !help {
		t.Fatalf("parseAuthArgs(-h) should request help, got help=%v err=%v", help, err)
	}

	opts, help, err = parseAuthArgs([]string{"hf", "zenodo", "--env=codespace", "--suffix", "PROJR"})
	if err != nil || help {
		t.Fatalf("parseAuthArgs(positional) = (%+v, %v, %v)", opts, help, err)
	}
	if opts.Env != "codespace" || opts.Suffix != "PROJR" || opts.GitHub || !opts.HF || !opts.Zenodo {
		t.Fatalf("unexpected positional opts: %+v", opts)
	}
}
