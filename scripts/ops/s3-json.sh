#!/usr/bin/env bash
# Writes the settings of the S3 bucket that Dream Social stores files in: the access policy of its key, CORS and the
# lifecycle rule. Usage: scripts/ops/s3-json.sh <bucket> <https://your-domain> [folder]
set -euo pipefail
bucket=${1:?usage: s3-json.sh <bucket> <https://your-domain> [folder]}
origin=${2:?usage: s3-json.sh <bucket> <https://your-domain> [folder]}
out=${3:-var/install}
[[ $bucket =~ ^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$ ]] || { echo "not a bucket name: $bucket" >&2; exit 1; }
[[ $origin =~ ^https?://[^/\"]+$ ]] || { echo "give the address without a path: https://your-domain" >&2; exit 1; }
mkdir -p "$out"

# For an IAM user that only this installation uses. ListBucket has no prefix condition on purpose: without it, asking
# for a file that is not there is answered "forbidden" instead of "not found".
cat >"$out/s3-policy.json" <<JSON
{
  "Version": "2012-10-17",
  "Statement": [
    {"Sid": "Files", "Effect": "Allow", "Action": ["s3:GetObject", "s3:PutObject", "s3:DeleteObject"], "Resource": "arn:aws:s3:::$bucket/*"},
    {"Sid": "List", "Effect": "Allow", "Action": "s3:ListBucket", "Resource": "arn:aws:s3:::$bucket"}
  ]
}
JSON
cat >"$out/s3-cors.json" <<JSON
{
  "CORSRules": [
    {"AllowedOrigins": ["$origin"], "AllowedMethods": ["GET", "HEAD", "PUT"], "AllowedHeaders": ["content-type", "range"], "ExposeHeaders": ["ETag"], "MaxAgeSeconds": 3000}
  ]
}
JSON
cat >"$out/s3-lifecycle.json" <<JSON
{
  "Rules": [
    {"ID": "remove-unfinished-uploads", "Filter": {"Prefix": "incoming/"}, "Status": "Enabled", "Expiration": {"Days": 1}, "AbortIncompleteMultipartUpload": {"DaysAfterInitiation": 1}}
  ]
}
JSON
echo "written: $out/s3-policy.json $out/s3-cors.json $out/s3-lifecycle.json"
