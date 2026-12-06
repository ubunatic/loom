// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

// Command dep-tree compares Go dependency trees, source/module sizes, and
// estimated "go install" binary sizes with and without "-tags cati".
//
// Usage:
//
//	go run ./scripts/dep-tree [flags] [pkg]
//
// Defaults to ./cmd/loom when no package is specified.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type goModule struct {
	Path    string `json:"Path"`
	Version string `json:"Version"`
	Dir     string `json:"Dir"`
	Main    bool   `json:"Main"`
}

type goPackage struct {
	ImportPath string    `json:"ImportPath"`
	Name       string    `json:"Name"`
	Dir        string    `json:"Dir"`
	Standard   bool      `json:"Standard"`
	Module     *goModule `json:"Module"`
	Imports    []string  `json:"Imports"`
	GoFiles    []string  `json:"GoFiles"`
}

type depReport struct {
	Target      string
	Tags        string
	Root        *goPackage
	Packages    map[string]*goPackage
	Modules     map[string]*goModule
	ModSizes    map[string]int64
	PkgSizes    map[string]int64
	NonStdCount int
	NonStdBytes int64
	StdCount    int
	BinaryBytes int64
	BuildTime   time.Duration
	IsMain      bool
}

func main() {
	cold := flag.Bool("cold", false, "measure cold-cache build time using a temporary GOCACHE")
	maxDepth := flag.Int("depth", 4, "maximum tree depth to print (0 = unlimited)")
	flag.Parse()

	target := "./cmd/loom"
	if flag.NArg() > 0 {
		target = flag.Arg(0)
	}

	without, err := analyze(target, "", *cold)
	if err != nil {
		fmt.Fprintf(os.Stderr, "dep-tree: %v\n", err)
		os.Exit(1)
	}
	withCati, err := analyze(target, "cati", *cold)
	if err != nil {
		fmt.Fprintf(os.Stderr, "dep-tree (-tags cati): %v\n", err)
		os.Exit(1)
	}

	printComparison(os.Stdout, without, withCati, *maxDepth)
}

func analyze(target, tags string, cold bool) (*depReport, error) {
	args := []string{"list", "-json", "-deps"}
	if tags != "" {
		args = append(args, "-tags", tags)
	}
	args = append(args, target)

	out, err := exec.Command("go", args...).Output()
	if err != nil {
		return nil, fmt.Errorf("go %s: %w", strings.Join(args, " "), err)
	}

	rep := &depReport{
		Target:   target,
		Tags:     tags,
		Packages: make(map[string]*goPackage),
		Modules:  make(map[string]*goModule),
		ModSizes: make(map[string]int64),
		PkgSizes: make(map[string]int64),
	}

	dec := json.NewDecoder(bytes.NewReader(out))
	var ordered []*goPackage
	for {
		var pkg goPackage
		if err := dec.Decode(&pkg); err == io.EOF {
			break
		} else if err != nil {
			return nil, fmt.Errorf("decode go list json: %w", err)
		}
		rep.Packages[pkg.ImportPath] = &pkg
		ordered = append(ordered, &pkg)
		if pkg.Standard {
			rep.StdCount++
			continue
		}
		rep.NonStdCount++
		psize := sumGoFiles(pkg.Dir, pkg.GoFiles)
		rep.PkgSizes[pkg.ImportPath] = psize
		rep.NonStdBytes += psize
		if pkg.Module != nil {
			if _, ok := rep.Modules[pkg.Module.Path]; !ok {
				rep.Modules[pkg.Module.Path] = pkg.Module
				if pkg.Module.Dir != "" {
					rep.ModSizes[pkg.Module.Path] = dirSize(pkg.Module.Dir)
				}
			}
		}
	}
	if len(ordered) > 0 {
		rep.Root = ordered[len(ordered)-1]
		rep.IsMain = rep.Root.Name == "main"
	}

	if rep.IsMain {
		binBytes, dur, err := measureInstallBuild(target, tags, cold)
		if err != nil {
			return nil, err
		}
		rep.BinaryBytes = binBytes
		rep.BuildTime = dur
	}
	return rep, nil
}

func measureInstallBuild(target, tags string, cold bool) (int64, time.Duration, error) {
	tmpDir, err := os.MkdirTemp("", "loom-deptree-*")
	if err != nil {
		return 0, 0, err
	}
	defer os.RemoveAll(tmpDir)

	binPath := filepath.Join(tmpDir, "app")
	args := []string{"build", "-o", binPath}
	if tags != "" {
		args = append(args, "-tags", tags)
	}
	args = append(args, target)

	cmd := exec.Command("go", args...)
	if cold {
		cmd.Env = append(os.Environ(), "GOCACHE="+filepath.Join(tmpDir, "gocache"))
	}
	start := time.Now()
	if out, err := cmd.CombinedOutput(); err != nil {
		return 0, 0, fmt.Errorf("go %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	dur := time.Since(start)
	info, err := os.Stat(binPath)
	if err != nil {
		return 0, 0, err
	}
	return info.Size(), dur, nil
}

func sumGoFiles(dir string, files []string) int64 {
	var total int64
	for _, f := range files {
		if info, err := os.Stat(filepath.Join(dir, f)); err == nil {
			total += info.Size()
		}
	}
	return total
}

func dirSize(root string) int64 {
	var total int64
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if info, err := d.Info(); err == nil {
			total += info.Size()
		}
		return nil
	})
	return total
}

func printComparison(w io.Writer, without, withCati *depReport, maxDepth int) {
	fmt.Fprintf(w, "Dependency & \"go install\" Comparison for %s\n", without.Target)
	fmt.Fprintln(w, strings.Repeat("=", 72))

	printSection(w, "WITHOUT cati (default)", without, maxDepth)
	fmt.Fprintln(w)
	printSection(w, "WITH -tags cati", withCati, maxDepth)
	fmt.Fprintln(w)

	fmt.Fprintln(w, "Summary & Delta (+cati vs default)")
	fmt.Fprintln(w, strings.Repeat("-", 72))
	fmt.Fprintf(w, "  %-28s %14s %14s %12s\n", "Metric", "Default", "-tags cati", "Delta")
	fmt.Fprintf(w, "  %-28s %14d %14d %+12d\n", "Non-stdlib packages", without.NonStdCount, withCati.NonStdCount, withCati.NonStdCount-without.NonStdCount)
	fmt.Fprintf(w, "  %-28s %14d %14d %+12d\n", "External modules", len(without.Modules), len(withCati.Modules), len(withCati.Modules)-len(without.Modules))
	fmt.Fprintf(w, "  %-28s %14s %14s %12s\n", "Non-stdlib Go source", formatBytes(without.NonStdBytes), formatBytes(withCati.NonStdBytes), formatDeltaBytes(withCati.NonStdBytes-without.NonStdBytes))
	if without.IsMain {
		fmt.Fprintf(w, "  %-28s %14s %14s %12s\n", "go install binary size", formatBytes(without.BinaryBytes), formatBytes(withCati.BinaryBytes), formatDeltaBytes(withCati.BinaryBytes-without.BinaryBytes))
		fmt.Fprintf(w, "  %-28s %14s %14s %12s\n", "go build duration", without.BuildTime.Round(time.Millisecond), withCati.BuildTime.Round(time.Millisecond), (withCati.BuildTime - without.BuildTime).Round(time.Millisecond))
	} else {
		estDefault := without.NonStdBytes + 4*1024*1024
		estCati := withCati.NonStdBytes + 4*1024*1024
		fmt.Fprintf(w, "  %-28s %14s %14s %12s\n", "Est. binary delta (library)", "~"+formatBytes(estDefault), "~"+formatBytes(estCati), formatDeltaBytes(withCati.NonStdBytes-without.NonStdBytes))
	}
}

func printSection(w io.Writer, title string, rep *depReport, maxDepth int) {
	fmt.Fprintf(w, "%s\n", title)
	fmt.Fprintln(w, strings.Repeat("-", len(title)))
	fmt.Fprintf(w, "  Packages: %d non-stdlib (%s Go source), %d stdlib\n", rep.NonStdCount, formatBytes(rep.NonStdBytes), rep.StdCount)
	if rep.IsMain {
		fmt.Fprintf(w, "  Est. \"go install %s\": %s binary (build %s)\n", rep.Target, formatBytes(rep.BinaryBytes), rep.BuildTime.Round(time.Millisecond))
	}

	fmt.Fprintln(w, "  Modules:")
	mods := make([]string, 0, len(rep.Modules))
	for m := range rep.Modules {
		mods = append(mods, m)
	}
	sort.Strings(mods)
	for _, m := range mods {
		mod := rep.Modules[m]
		ver := mod.Version
		if mod.Main {
			ver = "(main)"
		}
		fmt.Fprintf(w, "    - %-36s %-10s %10s\n", mod.Path, ver, formatBytes(rep.ModSizes[m]))
	}

	if rep.Root != nil {
		fmt.Fprintln(w, "  Dependency tree (non-stdlib):")
		seen := make(map[string]bool)
		printTree(w, rep, rep.Root.ImportPath, "    ", true, 0, maxDepth, seen)
	}
}

func printTree(w io.Writer, rep *depReport, path, prefix string, isLast bool, depth, maxDepth int, seen map[string]bool) {
	pkg, ok := rep.Packages[path]
	if !ok || pkg.Standard {
		return
	}
	connector := "├── "
	nextPrefix := prefix + "│   "
	if depth == 0 {
		connector = ""
		nextPrefix = prefix
	} else if isLast {
		connector = "└── "
		nextPrefix = prefix + "    "
	}

	already := seen[path]
	seen[path] = true
	suffix := ""
	if already {
		suffix = " (seen)"
	}
	fmt.Fprintf(w, "%s%s%s (%s)%s\n", prefix, connector, path, formatBytes(rep.PkgSizes[path]), suffix)
	if already || (maxDepth > 0 && depth >= maxDepth) {
		return
	}

	var children []string
	for _, imp := range pkg.Imports {
		if child, ok := rep.Packages[imp]; ok && !child.Standard {
			children = append(children, imp)
		}
	}
	sort.Strings(children)
	for i, child := range children {
		printTree(w, rep, child, nextPrefix, i == len(children)-1, depth+1, maxDepth, seen)
	}
}

func formatBytes(b int64) string {
	switch {
	case b >= 1<<20:
		return fmt.Sprintf("%.2f MiB", float64(b)/float64(1<<20))
	case b >= 1<<10:
		return fmt.Sprintf("%.1f KiB", float64(b)/float64(1<<10))
	default:
		return fmt.Sprintf("%d B", b)
	}
}

func formatDeltaBytes(b int64) string {
	sign := "+"
	if b < 0 {
		sign = "-"
		b = -b
	}
	return sign + formatBytes(b)
}
