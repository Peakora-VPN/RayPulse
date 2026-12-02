# RayPulse documentation

The documentation uses Astro and Starlight. Sources live in [English](src/content/docs), [Russian](src/content/docs/ru), and [Persian](src/content/docs/fa).

From this directory, with Node.js 26 LTS:

```bash
npm ci
npm run dev
npm run build
```

Use `pnpm install --frozen-lockfile` and `pnpm build` for the pnpm workflow. Deploy the resulting `dist/` directory to a static host. Set `DOCS_SITE_URL` to the public site URL in the build environment for canonical URLs and the sitemap.
