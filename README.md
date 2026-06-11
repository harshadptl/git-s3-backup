# git-s3-backup

Backs up **all** git branches and tags to S3 over **HTTPS**. It is **append-only**: the tool has no delete code path and never modifies the source repository, so a branch can never be deleted by this program.

## How it works

1. Enumerates every local branch (`refs/heads`) and tag (`refs/tags`).
2. Creates a single self-contained `git bundle --all` (full history) and verifies it.
3. Uploads the bundle plus a JSON manifest to S3 under a **timestamped key**, so prior backups are never overwritten and nothing is deleted.

## Safety guarantees

- **No deletes:** the S3 layer (`internal/s3backup`) exposes only `Put`. There is no `DeleteObject` call anywhere.
- **No branch loss:** backups use read-only git plumbing (`for-each-ref`, `bundle create`). The repo is never written to.
- **HTTPS only:** custom endpoints are rejected unless they start with `https://`; the AWS SDK uses HTTPS for standard endpoints (`DisableHTTPS = false`).
- **Versioned keys:** every run writes to `prefix/<UTC-timestamp>/...`, so history accumulates rather than being clobbered.

## Installation

Requires **Go 1.23+**.

```bash
git clone https://github.com/harshadptl/git-s3-backup.git
cd git-s3-backup
make build
# Binary is available at ./bin/backup
```

To install to your `GOBIN`:
```bash
make install
```

## Usage

```bash
./bin/backup \
  --repo /path/to/repo \
  --bucket my-backup-bucket \
  --region us-east-1 \
  --prefix git-backups
```

Or with environment variables:

```bash
export GSB_REPO=/path/to/repo
export GSB_BUCKET=my-backup-bucket
export GSB_REGION=us-east-1
./bin/backup
```

### Flags

| Flag | Env | Default | Description |
|------|-----|---------|-------------|
| `--repo` | `GSB_REPO` | `.` | Local git repository |
| `--bucket` | `GSB_BUCKET` | (required) | Destination S3 bucket |
| `--prefix` | `GSB_PREFIX` | `git-backups` | Key prefix |
| `--region` | `GSB_REGION` | `$AWS_REGION` | AWS region |
| `--endpoint` | `GSB_ENDPOINT` | (none) | Custom S3 endpoint (https only) |
| `--timeout` | | `30m` | Overall timeout |
| `--dry-run` | `GSB_DRY_RUN=1` | `false` | Report without uploading |

Credentials are resolved via the standard AWS chain (env, shared config, IAM role).

## Restore

```bash
aws s3 cp s3://my-backup-bucket/git-backups/<timestamp>/all-refs.bundle .
git clone all-refs.bundle restored-repo
# branches and tags are all present:
cd restored-repo && git branch -a && git tag
```

## Recommended bucket hardening

Pair the append-only client with bucket-side protection for defense in depth:

- Enable **S3 Versioning** and **Object Lock (compliance mode)** so objects cannot be deleted or overwritten even by privileged credentials.
- Restrict the IAM policy to `s3:PutObject` / `s3:GetObject` only — omit `s3:DeleteObject`.
