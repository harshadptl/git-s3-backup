package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/harshadptl/git-s3-backup/internal/config"
	"github.com/harshadptl/git-s3-backup/internal/git"
	"github.com/harshadptl/git-s3-backup/internal/s3backup"
)

// manifest is uploaded alongside the bundle so each backup is self-describing.
type manifest struct {
	CreatedAt time.Time `json:"created_at"`
	Repo      string    `json:"repo"`
	Branches  []git.Ref `json:"branches"`
	Tags      []git.Ref `json:"tags"`
	BundleKey string    `json:"bundle_key"`
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		log.Fatalf("backup failed: %v", err)
	}
}

func run(args []string) error {
	cfg, err := config.Load(args)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), cfg.Timeout)
	defer cancel()

	repo, err := git.Open(ctx, cfg.RepoPath)
	if err != nil {
		return err
	}

	branches, err := repo.Branches(ctx)
	if err != nil {
		return err
	}
	tags, err := repo.Tags(ctx)
	if err != nil {
		return err
	}
	log.Printf("found %d branches and %d tags", len(branches), len(tags))

	// Build a single timestamped, append-only key prefix. Because each run is
	// timestamped, no prior backup is ever overwritten, and nothing is deleted.
	stamp := time.Now().UTC().Format("2006-01-02T15-04-05Z")
	base := strings.Trim(cfg.Prefix+"/"+stamp, "/")
	bundleKey := base + "/all-refs.bundle"
	manifestKey := base + "/manifest.json"

	// Create the bundle in a temp file.
	tmpDir, err := os.MkdirTemp("", "git-s3-backup-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmpDir)
	bundlePath := filepath.Join(tmpDir, "all-refs.bundle")

	log.Printf("creating bundle of all branches and tags...")
	if err := repo.Bundle(ctx, bundlePath); err != nil {
		return err
	}

	m := manifest{
		CreatedAt: time.Now().UTC(),
		Repo:      cfg.RepoPath,
		Branches:  branches,
		Tags:      tags,
		BundleKey: bundleKey,
	}
	manifestBytes, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}

	if cfg.DryRun {
		log.Printf("[dry-run] would upload bundle -> s3://%s/%s", cfg.Bucket, bundleKey)
		log.Printf("[dry-run] would upload manifest -> s3://%s/%s", cfg.Bucket, manifestKey)
		fmt.Println(string(manifestBytes))
		return nil
	}

	up, err := s3backup.New(ctx, s3backup.Options{
		Bucket:   cfg.Bucket,
		Region:   cfg.Region,
		Endpoint: cfg.Endpoint,
	})
	if err != nil {
		return err
	}

	bundleFile, err := os.Open(bundlePath)
	if err != nil {
		return err
	}
	defer bundleFile.Close()

	log.Printf("uploading bundle over https -> s3://%s/%s", cfg.Bucket, bundleKey)
	if err := up.Put(ctx, bundleKey, bundleFile, "application/x-git-bundle"); err != nil {
		return err
	}

	log.Printf("uploading manifest -> s3://%s/%s", cfg.Bucket, manifestKey)
	if err := up.Put(ctx, manifestKey, strings.NewReader(string(manifestBytes)), "application/json"); err != nil {
		return err
	}

	log.Printf("backup complete: %d branches, %d tags archived. No refs were deleted.", len(branches), len(tags))
	return nil
}
