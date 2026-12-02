---
title: GitHub Actions
description: ساخت، انتشار و اجرای RayPulse با GitHub Actions
---

## فعال‌سازی Actions در مخزن فورک

در تب **Actions** مخزن RayPulse گردش‌های کاری را فعال کنید. سیاست سازمان باید اکشن‌های موجود در `.github/workflows/` را مجاز بداند. گردش کاری CI تست‌های Go و ساخت مستندات را برای درخواست‌های ادغام و push به `main` اجرا می‌کند.

## انتشار نسخه

1. یک مخزن با نام `raypulse` در حساب یا سازمان Docker Hub ایجاد کنید.
2. در گیت‌هاب به **Settings → Secrets and variables → Actions** بروید. نام حساب یا سازمان Docker Hub را در متغیر `DOCKERHUB_NAMESPACE` قرار دهید. نام کاربری و توکن دارای مجوز انتشار را در اسرار `DOCKERHUB_USERNAME` و `DOCKERHUB_TOKEN` ذخیره کنید.
3. برای همگام‌سازی اختیاری README از توکن جداگانه `DOCKERHUB_DESCRIPTION_TOKEN` با دسترسی read/write/delete و حساب دارای نقش Admin روی مخزن Docker Hub استفاده کنید.
4. یک تگ SemVer مثل `v0.1.0` را روی کامیت تست‌شده منتشر کنید. گردش کاری **Release** از `GITHUB_TOKEN` داخلی با مجوز `contents: write` استفاده می‌کند. گردش کاری Docker تصویر Linux را برای amd64 و arm64 با همان تگ منتشر می‌کند. نسخه پایدار تگ `:latest` را هم به‌روز می‌کند.

بدون تنظیم `DOCKERHUB_NAMESPACE` فقط انتشار در GitHub Releases انجام می‌شود.

## بررسی دوره‌ای

`SUBSCRIPTION_URL` و `METRICS_PUSH_URL` را در یک مخزن مورد اعتماد به عنوان secret ذخیره کنید. نام و تگ تصویر منتشرشده را در مثال زیر جایگزین کنید. Pushgateway باید از runner قابل دسترس باشد. با `RUN_ONCE`، RayPulse پس از ارسال نتایج یک دور بررسی خارج می‌شود.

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
