// Command licences writes THIRD_PARTY_NOTICES for the Go code in the binaries and fails when a module has a licence that
// is not allowed (or none that can be recognised). The image build runs it; "make notices" writes the file locally.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// allowed are the licences compatible with distributing Dream Social under PolyForm Shield: permissive ones, and the
// file-level copyleft of MPL, whose files stay under MPL with their source public upstream.
var allowed = []string{"MIT", "Apache-2.0", "BSD-2-Clause", "BSD-3-Clause", "ISC", "MPL-2.0"}

type module struct{ Path, Version, Dir string }

// classify names every licence whose text appears in a licence file.
func classify(text string) []string {
	t := strings.ToLower(strings.Join(strings.Fields(text), " "))
	has := func(s string) bool { return strings.Contains(t, s) }
	var out []string
	if has("apache license") && has("version 2.0") {
		out = append(out, "Apache-2.0")
	}
	if has("mozilla public license") && has("2.0") {
		out = append(out, "MPL-2.0")
	}
	if has("permission is hereby granted, free of charge") {
		out = append(out, "MIT")
	}
	if has("redistribution and use in source and binary forms") {
		if has("neither the name") || has("names of its contributors") || has("the name of the author may not be used") {
			out = append(out, "BSD-3-Clause")
		} else {
			out = append(out, "BSD-2-Clause")
		}
	}
	if has("permission to use, copy, modify, and/or distribute this software") || has("permission to use, copy, modify, and distribute this software for any purpose with or without fee") {
		out = append(out, "ISC")
	}
	// The MPL names the GNU licences as compatible secondary ones; only a text that is one of them counts.
	if !slices.Contains(out, "MPL-2.0") && (has("gnu general public license version") || has("gnu general public license, version") || has("gnu general public license as published")) {
		out = append(out, "GPL")
	}
	if !slices.Contains(out, "MPL-2.0") && (has("gnu lesser general public license") || has("gnu library general public license")) {
		out = append(out, "LGPL")
	}
	return out
}

// check returns why a module with these licences may not be shipped, or "".
func check(licences []string) string {
	if len(licences) == 0 {
		return "no licence could be recognised"
	}
	for _, l := range licences {
		if !slices.Contains(allowed, l) {
			return l + " is not on the allowed list"
		}
	}
	return ""
}

// modules lists the modules whose packages are linked into the binaries of ./cmd for the platform of the images.
func modules(ctx context.Context, root string) ([]module, error) {
	cmd := exec.CommandContext(ctx, "go", "list", "-deps", "-json=Module", "./cmd/...") //nolint:gosec // G204: fixed arguments
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GOOS=linux", "CGO_ENABLED=0")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go list: %w: %s", err, stderr.String())
	}
	seen := map[string]module{}
	dec := json.NewDecoder(bytes.NewReader(out))
	for {
		var p struct {
			Module *struct {
				module
				Main bool
			}
		}
		if err := dec.Decode(&p); err == io.EOF {
			break
		} else if err != nil {
			return nil, err
		}
		if p.Module != nil && !p.Module.Main {
			seen[p.Module.Path] = p.Module.module
		}
	}
	list := make([]module, 0, len(seen))
	for _, m := range seen {
		list = append(list, m)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Path < list[j].Path })
	return list, nil
}

// licenceFiles are the licence and notice texts at the top of a module.
func licenceFiles(dir string) (names []string, err error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		n := strings.ToUpper(e.Name())
		if !e.IsDir() && (strings.HasPrefix(n, "LICENSE") || strings.HasPrefix(n, "LICENCE") || strings.HasPrefix(n, "COPYING") || strings.HasPrefix(n, "NOTICE") || strings.HasPrefix(n, "PATENTS")) {
			names = append(names, e.Name())
		}
	}
	return names, nil
}

// generate builds the notices; problems lists what may not be shipped.
func generate(ctx context.Context, root string) (notices []byte, problems []string, err error) {
	list, err := modules(ctx, root)
	if err != nil {
		return nil, nil, err
	}
	goroot, err := exec.CommandContext(ctx, "go", "env", "GOROOT").Output()
	if err != nil {
		return nil, nil, err
	}
	dir := strings.TrimSpace(string(goroot))
	if _, err := os.Stat(filepath.Join(dir, "LICENSE")); err != nil {
		dir = filepath.Dir(dir) // some packagers keep the licence beside the toolchain directory
	}
	list = append([]module{{Path: "Go standard library and runtime", Dir: dir}}, list...)
	var b bytes.Buffer
	b.WriteString("Third-party notices for the Go programs of Dream Social (api, worker, scheduler, mcp-server).\n" +
		"Each component below is under its own licence, reproduced here; none of it is under the licence of Dream Social.\n")
	for _, m := range list {
		names, err := licenceFiles(m.Dir)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", m.Path, err)
		}
		var found []string
		var texts bytes.Buffer
		for _, n := range names {
			raw, err := os.ReadFile(filepath.Join(m.Dir, n)) //nolint:gosec // G304: files of the module cache
			if err != nil {
				return nil, nil, err
			}
			if !strings.HasPrefix(strings.ToUpper(n), "NOTICE") && !strings.HasPrefix(strings.ToUpper(n), "PATENTS") {
				found = append(found, classify(string(raw))...)
			}
			fmt.Fprintf(&texts, "\n--- %s ---\n\n%s\n", n, bytes.TrimSpace(raw))
		}
		slices.Sort(found)
		found = slices.Compact(found)
		if why := check(found); why != "" {
			problems = append(problems, m.Path+" "+m.Version+": "+why)
		}
		fmt.Fprintf(&b, "\n%s\n%s %s (%s)\n%s\n%s", strings.Repeat("=", 78), m.Path, m.Version, strings.Join(found, ", "), strings.Repeat("=", 78), texts.String())
	}
	return b.Bytes(), problems, nil
}

func main() {
	out := flag.String("out", "THIRD_PARTY_NOTICES", "file to write")
	flag.Parse()
	notices, problems, err := generate(context.Background(), ".")
	if err != nil {
		fmt.Fprintln(os.Stderr, "licences:", err)
		os.Exit(1)
	}
	if len(problems) > 0 {
		fmt.Fprintln(os.Stderr, "licences: these dependencies may not be shipped as they are:\n  "+strings.Join(problems, "\n  "))
		os.Exit(1)
	}
	if err := os.WriteFile(*out, notices, 0o644); err != nil { //nolint:gosec // G306: public licence texts
		fmt.Fprintln(os.Stderr, "licences:", err)
		os.Exit(1)
	}
}
