---
title: GitHub Actions
description: Build, publish, and run RayPulse with GitHub Actions
---

## Enable Actions in the fork

Open the **Actions** tab in the RayPulse fork and enable workflows. Check that the organization allows the actions listed in `.github/workflows/`. CI tests Go and builds the documentation on pull requests and pushes to `main`.

## Publish a release

1. Create a Docker Hub repository called `raypulse` in your account or organization.
2. In GitHub **Settings → Secrets and variables → Actions**, create the variable `DOCKERHUB_NAMESPACE` with that account or organization name. Set the secrets `DOCKERHUB_USERNAME` and `DOCKERHUB_TOKEN` to a login and token with permission to push the image.
3. For optional Docker Hub README sync, set `DOCKERHUB_DESCRIPTION_TOKEN` using a read/write/delete token and a login with Admin access to the Docker Hub repository. Run **Update Docker Hub Description** from the Actions tab after the first image is published.
4. Push a SemVer tag such as `v0.1.0` on a tested commit in the fork. **Release** uses the built-in `GITHUB_TOKEN` and its `contents: write` permission. **Build Docker images** publishes Linux amd64 and arm64 with the Git tag. Tags with a prerelease suffix have their own image tag. Stable tags also update `:latest`.

Releases on GitHub work before Docker Hub has been configured. The Docker jobs are skipped until `DOCKERHUB_NAMESPACE` is set. Provide a pinned image tag in production to make rollbacks predictable.

## Run periodic checks

To check a private subscription from a trusted repository, store `SUBSCRIPTION_URL` and `METRICS_PUSH_URL` as Actions secrets. Replace `peakoravpn` and `vX.Y.Z` with your published namespace and tag. Use a Pushgateway reachable from the runner. `RUN_ONCE` pushes the completed check cycle and exits.

```yaml
name: RayPulse checks
on:
  schedule:
    - cron: "*/15 * * * *"
  workflow_dispatch:

permissions:
  contents: read

jobs:
  check:
    runs-on: ubuntu-latest
    env:
      SUBSCRIPTION_URL: ${{ secrets.SUBSCRIPTION_URL }}
      METRICS_PUSH_URL: ${{ secrets.METRICS_PUSH_URL }}
      METRICS_INSTANCE: github-actions
      RUN_ONCE: "true"
    steps:
      - run: |
          docker run --rm -e SUBSCRIPTION_URL -e METRICS_PUSH_URL \
            -e METRICS_INSTANCE -e RUN_ONCE peakoravpn/raypulse:vX.Y.Z
```
