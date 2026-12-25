# Quiz Night generator

The Go service exposes `POST /v1/generate` and requires `Authorization: Bearer <Quiz Night token>`. The OpenAI API key stays on the service. `GET /healthz` returns HTTP 204 without making an OpenAI request.

Run the endpoint tests from the repository root with `go -C generator test ./...`. They use a simulated Responses API, so no account credentials or paid requests are needed.

## Deploy from Cloud Shell

Use a checkout that includes this directory and select your Google Cloud project. The project must have billing enabled and a Secret Manager entry called `OPENAI_API_KEY`.

From the repository root, set your project ID and region. Enable the services and create a runtime service account. Run the account creation once per project.

```bash
quiz_project=YOUR_PROJECT_ID
quiz_region=us-central1
quiz_runtime="quiz-night-generator@${quiz_project}.iam.gserviceaccount.com"

gcloud services enable run.googleapis.com cloudbuild.googleapis.com \
  artifactregistry.googleapis.com secretmanager.googleapis.com iam.googleapis.com \
  --project="$quiz_project"

gcloud iam service-accounts create quiz-night-generator \
  --display-name="Quiz Night generator runtime" --project="$quiz_project"
```

Create a separate access token once. This passes the generated token directly into Secret Manager without printing it in Cloud Shell. Retrieve its value from Secret Manager when configuring Quiz Night and keep it in your password manager.

```bash
openssl rand -hex 32 | gcloud secrets create QUIZ_NIGHT_TOKEN \
  --data-file=- --replication-policy=automatic --project="$quiz_project"

for quiz_secret in OPENAI_API_KEY QUIZ_NIGHT_TOKEN; do
  gcloud secrets add-iam-policy-binding "$quiz_secret" \
    --member="serviceAccount:$quiz_runtime" --role=roles/secretmanager.secretAccessor \
    --project="$quiz_project"
done
```

Deploy the service. These commands assume both secrets use version 1. If you already rotated a secret, use its current version. The URL accepts HTTPS without a Google sign-in so Quiz Night can connect from other computers. The generation route verifies the Quiz Night token before calling OpenAI.

```bash
gcloud run deploy quiz-night-generator --source generator \
  --project="$quiz_project" --region="$quiz_region" \
  --service-account="$quiz_runtime" --no-invoker-iam-check \
  --set-secrets="OPENAI_API_KEY=OPENAI_API_KEY:1,QUIZ_NIGHT_TOKEN=QUIZ_NIGHT_TOKEN:1" \
  --max=1 --concurrency=4 --timeout=95s
```

If the build service account lacks permissions, see the [Cloud Run source deployment roles](https://docs.cloud.google.com/run/docs/deploying-source-code#roles-required-to-deploy-from-source). The service uses a per-instance limit of 30 authorized generation requests per minute. The limit resets on instance restart and does not set a spending cap.

Verify the deployed URL before sending a generation request.

```bash
quiz_url="$(gcloud run services describe quiz-night-generator \
  --project="$quiz_project" --region="$quiz_region" --format='value(status.url)')"
curl -i "$quiz_url/healthz"
```

A real authenticated generation request uses your OpenAI account. For example, send a JSON body such as `{"kind":"categories","count":2,"difficulty":"normal","exclude":["Capitals"]}`. For clues, use `kind: "clues"`, add a `category`, and request one, three or five clues. The service returns categories or clue text, expected answers and acceptable variants for review.
