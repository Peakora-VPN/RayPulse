---
title: GitHub Actions
description: Сборка, публикация и запуск RayPulse в GitHub Actions
---

## Включение Actions в форке

В репозитории RayPulse откройте вкладку **Actions** и включите workflows. Проверьте, что политика организации разрешает действия из `.github/workflows/`. CI запускает Go-тесты и собирает документацию на PR и при push в `main`.

## Публикация релиза

1. Создайте репозиторий `raypulse` в своём аккаунте или организации на Docker Hub.
2. В GitHub откройте **Settings → Secrets and variables → Actions**. Создайте переменную `DOCKERHUB_NAMESPACE` с именем аккаунта или организации Docker Hub. В секретах `DOCKERHUB_USERNAME` и `DOCKERHUB_TOKEN` укажите логин и токен с правом записи образа.
3. Для синхронизации README добавьте отдельный `DOCKERHUB_DESCRIPTION_TOKEN` с правами read/write/delete. У пользователя должна быть роль Admin в Docker Hub-репозитории. После первой публикации запустите **Update Docker Hub Description** вручную на вкладке Actions.
4. Поставьте SemVer-тег, например `v0.1.0`, на проверенный коммит форка и отправьте тег в `origin`. **Release** использует встроенный `GITHUB_TOKEN` с разрешением `contents: write`. **Build Docker images** публикует Linux-образы для amd64 и arm64 с Git-тегом. Стабильный тег обновляет ещё и `:latest`, prerelease получает собственный тег.

GitHub Releases работает и без Docker Hub. Задания Docker пропускаются, пока не задана переменная `DOCKERHUB_NAMESPACE`. В рабочем окружении указывайте тег релиза, чтобы можно было вернуться к конкретной версии.

## Запуск проверки по расписанию

В доверенном репозитории сохраните `SUBSCRIPTION_URL` и `METRICS_PUSH_URL` в секретах Actions. В примере подставьте своё пространство имён и тег опубликованного образа. Pushgateway должен быть доступен с раннера. С `RUN_ONCE` RayPulse передаёт результаты одного цикла проверки и завершает работу.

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
