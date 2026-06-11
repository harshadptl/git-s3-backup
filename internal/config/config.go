package config

import (
	"errors"
	"flag"
	"os"
	"strings"
	"time"
)

// Config holds all runtime settings for the backup tool.
type Config struct {
	RepoPath   string        // local git repository to back up
	Bucket     string        // destination S3 bucket
	Prefix     string        // key prefix inside the bucket
	Region     string        // AWS region
	Endpoint   string        // optional custom S3 endpoint (must be https)
	Timeout    time.Duration // overall operation timeout
	DryRun     bool          // if true, do not upload anything
}

// Load reads configuration from command-line flags, falling back to
// environment variables. It enforces that any custom endpoint uses HTTPS.
func Load(args []string) (*Config, error) {
	fs := flag.NewFlagSet("git-s3-backup", flag.ContinueOnError)

	cfg := &Config{}
	fs.StringVar(&cfg.RepoPath, "repo", env("GSB_REPO", "."), "path to the local git repository")
	fs.StringVar(&cfg.Bucket, "bucket", env("GSB_BUCKET", ""), "destination S3 bucket")
	fs.StringVar(&cfg.Prefix, "prefix", env("GSB_PREFIX", "git-backups"), "key prefix inside the bucket")
	fs.StringVar(&cfg.Region, "region", env("GSB_REGION", os.Getenv("AWS_REGION")), "AWS region")
	fs.StringVar(&cfg.Endpoint, "endpoint", env("GSB_ENDPOINT", ""), "custom S3 endpoint (https only)")
	fs.DurationVar(&cfg.Timeout, "timeout", 30*time.Minute, "overall operation timeout")
	fs.BoolVar(&cfg.DryRun, "dry-run", env("GSB_DRY_RUN", "") == "1", "do not upload, just report")

	if err := fs.Parse(args); err != nil {
		return nil, err
	}

	if cfg.Bucket == "" {
		return nil, errors.New("a destination bucket is required (--bucket or GSB_BUCKET)")
	}
	if cfg.Endpoint != "" && !strings.HasPrefix(strings.ToLower(cfg.Endpoint), "https://") {
		return nil, errors.New("endpoint must use https://")
	}
	cfg.Prefix = strings.Trim(cfg.Prefix, "/")

	return cfg, nil
}

func env(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}
