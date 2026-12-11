package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/marekbrtkwcz/qakit/internal/packaging"
)

func main() {
	var (
		tag       string
		repo      string
		checksums string
		outDir    string
	)
	flag.StringVar(&tag, "tag", "", "Release tag (e.g. v0.8.0)")
	flag.StringVar(&repo, "repo", "marekbrtkwcz/qakit", "GitHub repository in owner/name format")
	flag.StringVar(&checksums, "checksums", "dist/checksums.txt", "Path to sha256sum output file")
	flag.StringVar(&outDir, "out", "dist/packaging", "Output directory for generated manifests")
	flag.Parse()

	if err := run(tag, repo, checksums, outDir); err != nil {
		fmt.Fprintf(os.Stderr, "gen-manifests: %v\n", err)
		os.Exit(1)
	}
}

func run(tag, repo, checksumsPath, outDir string) error {
	f, err := os.Open(checksumsPath)
	if err != nil {
		return fmt.Errorf("open checksums %s: %w", checksumsPath, err)
	}
	defer func() { _ = f.Close() }()

	sums, err := packaging.ParseChecksums(f)
	if err != nil {
		return err
	}

	return packaging.WriteAll(packaging.Config{
		Tag:       tag,
		Repo:      repo,
		Checksums: sums,
	}, outDir)
}
