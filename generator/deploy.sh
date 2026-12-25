#!/usr/bin/env bash
set -euo pipefail

if [[ $# -lt 1 || $# -gt 2 || -z ${1:-} ]]; then
  printf 'Usage: bash generator/deploy.sh PROJECT_ID [REGION]\n' >&2
  exit 2
fi

project=$1
region=${2:-northamerica-northeast2}
service=quiz-night-generator
runtime_account="$service@$project.iam.gserviceaccount.com"
openai_version=${QUIZ_OPENAI_SECRET_VERSION:-1}
token_version=${QUIZ_TOKEN_SECRET_VERSION:-1}
source_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"

if [[ ! $openai_version =~ ^[1-9][0-9]*$ || ! $token_version =~ ^[1-9][0-9]*$ ]]; then
  printf 'Secret versions must be positive numbers.\n' >&2
  exit 2
fi

gcloud run deploy "$service" --source "$source_dir" \
  --project="$project" --region="$region" \
  --service-account="$runtime_account" --no-invoker-iam-check \
  --set-secrets="OPENAI_API_KEY=OPENAI_API_KEY:$openai_version,QUIZ_NIGHT_TOKEN=QUIZ_NIGHT_TOKEN:$token_version" \
  --max=1 --concurrency=4 --timeout=95s

service_url="$(gcloud run services describe "$service" \
  --project="$project" --region="$region" --format='value(status.url)')"

if [[ -z $service_url ]]; then
  printf 'Cloud Run did not return a service URL.\n' >&2
  exit 1
fi

printf 'Service URL: %s\n' "$service_url"
health_status="$(curl --silent --show-error --max-time 15 --retry 3 \
  --output /dev/null --write-out '%{http_code}' "${service_url%/}/health")"
if [[ $health_status != 204 ]]; then
  printf 'Health check returned HTTP %s, expected 204.\n' "$health_status" >&2
  exit 1
fi
printf 'Health check passed (HTTP 204).\n'
