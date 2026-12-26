# Quiz Night generator

The Go service exposes `POST /v1/generate` and requires `Authorization: Bearer <Quiz Night token>`. The OpenAI API key stays on the service. `GET /health` returns HTTP 204 without making an OpenAI request.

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

Deploy or redeploy from the checkout you want to publish. The script defaults to Toronto and checks `/health` after deployment. The HTTPS URL accepts requests without a Google sign-in, and the generation route requires the Quiz Night token.

```bash
bash generator/deploy.sh YOUR_PROJECT_ID
```

You can pass a different region as the second argument. The script pins both secrets to version 1 by default. After a rotation, set `QUIZ_OPENAI_SECRET_VERSION` and/or `QUIZ_TOKEN_SECRET_VERSION` to the new version numbers when deploying.

If the build service account lacks permissions, see the [Cloud Run source deployment roles](https://docs.cloud.google.com/run/docs/deploying-source-code#roles-required-to-deploy-from-source). The service uses a per-instance limit of 30 authorized generation requests per minute. The limit resets on instance restart and does not set a spending cap.

The default generation model is `gpt-6-luna`. If the logs report a provider HTTP 404, check whether the configured model is still available to your OpenAI project. Set the Cloud Run environment variable `OPENAI_MODEL` to override the default. An existing override takes precedence when you redeploy.

A real authenticated generation request uses your OpenAI account. For example, send a JSON body such as `{"kind":"categories","count":2,"difficulty":"normal","exclude":["Capitals"]}`. For clues, use `kind: "clues"`, add a `category`, and request one, three or five clues. The service returns categories or clue text, expected answers and acceptable variants for review.

Clue requests may set `verifyOnline: true` to add up to one OpenAI web search call using reference domains. This adds web search charges and returns the URLs consulted during that request. Category suggestions use no web search. The service also rejects generated clues that contain the expected answer or an accepted variant.
