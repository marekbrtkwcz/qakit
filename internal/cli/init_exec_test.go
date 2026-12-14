package cli

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestRunCommandInDirHelper is not a real test: runCommandInDir re-executes the
// test binary as the child command and reads its behavior from env.
func TestRunCommandInDirHelper(t *testing.T) {
	if os.Getenv("QAKIT_INIT_HELPER") != "1" {
		t.Skip("helper process")
	}
	if os.Getenv("QAKIT_INIT_HELPER_FAIL") == "1" {
		os.Exit(3)
	}
	if err := os.WriteFile("marker.txt", []byte("ran\n"), 0o644); err != nil {
		os.Exit(2)
	}
	os.Exit(0)
}

func TestRunCommandInDirRunsInTargetDir(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("QAKIT_INIT_HELPER", "1")

	var out bytes.Buffer
	if err := runCommandInDir(dir, os.Args[0], []string{"-test.run=^TestRunCommandInDirHelper$"}, "helper", &out, &out); err != nil {
		t.Fatalf("runCommandInDir: %v (output: %s)", err, out.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "marker.txt")); err != nil {
		t.Fatalf("command did not run inside %s: %v", dir, err)
	}
}

func TestRunCommandInDirMissingBinary(t *testing.T) {
	err := runCommandInDir(t.TempDir(), "qakit-missing-binary-for-tests", []string{"--version"}, "npm install", io.Discard, io.Discard)
	if err == nil {
		t.Fatal("expected an error for a missing binary")
	}
	for _, want := range []string{"not found on PATH", "npm install"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error must mention %q so the user knows how to fix it: %v", want, err)
		}
	}
}

func TestRunCommandInDirReportsFailure(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("QAKIT_INIT_HELPER", "1")
	t.Setenv("QAKIT_INIT_HELPER_FAIL", "1")

	err := runCommandInDir(dir, os.Args[0], []string{"-test.run=^TestRunCommandInDirHelper$"}, "npm install", io.Discard, io.Discard)
	if err == nil {
		t.Fatal("expected an error for a failing command")
	}
	for _, want := range []string{"npm install", dir, "failed"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error must name %q, got: %v", want, err)
		}
	}
}

// writeFakeBinary installs a no-op executable named name into dir, so the
// default runners can be exercised without a real Node.js toolchain.
func writeFakeBinary(t *testing.T, dir, name string, code int) {
	t.Helper()
	if runtime.GOOS == "windows" {
		path := filepath.Join(dir, name+".cmd")
		script := fmt.Sprintf("@echo off\r\nexit /b %d\r\n", code)
		if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
			t.Fatalf("write fake %s: %v", name, err)
		}
		return
	}
	path := filepath.Join(dir, name)
	script := fmt.Sprintf("#!/bin/sh\nexit %d\n", code)
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatalf("write fake %s: %v", name, err)
	}
}

// isolatedPATH points PATH at dir only, so a leftover real npm/npx on the
// developer machine cannot make these tests pass or fail by accident.
func isolatedPATH(t *testing.T, dir string) {
	t.Helper()
	t.Setenv("PATH", dir)
	if runtime.GOOS == "windows" {
		t.Setenv("PATHEXT", ".COM;.EXE;.BAT;.CMD")
	}
}

func TestDefaultInstallRunnersRunThroughPATH(t *testing.T) {
	bin := t.TempDir()
	writeFakeBinary(t, bin, "npm", 0)
	writeFakeBinary(t, bin, "npx", 0)
	isolatedPATH(t, bin)

	dir := t.TempDir()
	var out bytes.Buffer
	if err := defaultRunNPMInstall(dir, &out, &out); err != nil {
		t.Fatalf("defaultRunNPMInstall: %v (output: %s)", err, out.String())
	}
	if err := defaultRunPlaywrightInstall(dir, &out, &out); err != nil {
		t.Fatalf("defaultRunPlaywrightInstall: %v (output: %s)", err, out.String())
	}
}

func TestDefaultInstallRunnersReportMissingToolchain(t *testing.T) {
	isolatedPATH(t, t.TempDir())
	dir := t.TempDir()

	npmErr := defaultRunNPMInstall(dir, io.Discard, io.Discard)
	if npmErr == nil || !strings.Contains(npmErr.Error(), "not found on PATH") {
		t.Fatalf("expected a missing-npm error, got %v", npmErr)
	}
	npxErr := defaultRunPlaywrightInstall(dir, io.Discard, io.Discard)
	if npxErr == nil || !strings.Contains(npxErr.Error(), "playwright install chromium") {
		t.Fatalf("expected a missing-npx error naming the command, got %v", npxErr)
	}
}

func TestDefaultInstallRunnersPropagateFailure(t *testing.T) {
	bin := t.TempDir()
	writeFakeBinary(t, bin, "npm", 7)
	writeFakeBinary(t, bin, "npx", 8)
	isolatedPATH(t, bin)
	dir := t.TempDir()

	npmErr := defaultRunNPMInstall(dir, io.Discard, io.Discard)
	if npmErr == nil || !strings.Contains(npmErr.Error(), "npm install") || !strings.Contains(npmErr.Error(), "failed") {
		t.Fatalf("expected npm install to fail with context, got %v", npmErr)
	}
	npxErr := defaultRunPlaywrightInstall(dir, io.Discard, io.Discard)
	if npxErr == nil || !strings.Contains(npxErr.Error(), "failed") {
		t.Fatalf("expected the playwright install to fail with context, got %v", npxErr)
	}
}
