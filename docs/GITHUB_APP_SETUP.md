# Branded `garuda[bot]` GitHub App Setup

Garuda Dev / PR review terminology: the open-source GitHub Action and optional branded GitHub App token post a PR Change Brief. The hosted Teams GitHub App is a distinct commercial candidate. The brief includes supported changed-symbol and service impact, coverage, ownership and reverse paths; inspect actual output rather than assuming every line is analyzed.

By default, GitHub Actions workflows post PR comments with `GITHUB_TOKEN`, which GitHub displays as **`github-actions[bot]`**.

To have Garuda post PR Change Briefs under your own branded **`garuda[bot]`** identity and logo, create a lightweight GitHub App (2 minutes) and add two repository secrets. `.github/workflows/garuda-gate.yml` automatically detects those secrets and switches to your GitHub App token, falling back cleanly to `GITHUB_TOKEN` when they are not set.

## 1. Create the GitHub App

1. Open **GitHub → Settings → Developer settings → GitHub Apps → New GitHub App**.
2. Fill in:
   - **GitHub App name:** `garuda-bot` (or `garuda-ci` / `garuda-teams`)
   - **Homepage URL:** `https://getgaruda.in`
   - **Webhook:** Uncheck **Active** (not needed for Actions-driven PR comments).
3. Under **Permissions → Repository permissions**, set:
   - **Contents:** `Read-only`
   - **Pull requests:** `Read and write` *(required to post/update the PR Change Brief comment)*
   - **Issues:** `Read and write` *(GitHub's PR comment endpoint uses the Issues API)*
   - **Checks:** `Read and write` *(optional, for future Garuda Teams check runs)*
4. Click **Create GitHub App**.
5. On the App settings page:
   - Upload **`assets/garuda-logo.png`** as the App's display avatar.
   - Note the **App ID** (numeric) at the top of the page.
   - Click **Generate a private key** to download the `.pem` file.
6. Click **Install App** in the left sidebar and install it on `myshra777-ai/garuda` (or your organization's repositories).

## 2. Add the Two Repository Secrets

In **GitHub → `myshra777-ai/garuda` → Settings → Secrets and variables → Actions → New repository secret**, add:

| Secret Name | Value |
| :--- | :--- |
| `GARUDA_APP_ID` | Numeric App ID from step 5 |
| `GARUDA_APP_PRIVATE_KEY` | Full contents of the downloaded `.pem` private key file |

## 3. Verify on Your Next Pull Request

No workflow edits are needed—`.github/workflows/garuda-gate.yml` checks for `GARUDA_APP_ID` and `GARUDA_APP_PRIVATE_KEY`, mints a short-lived installation token via `actions/create-github-app-token@v2`, and posts the idempotent `<!-- garuda-pr-brief -->` comment as **`garuda-bot[bot]`** with the Garuda emblem.
