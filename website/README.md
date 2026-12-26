# Orchestrator Website

Product page for **Orchestrator**, built with Vite, React 19, TypeScript, Tailwind CSS v4, Motion, and the vendored `@lirikrexhepi/liquid-glass` WebGL2 engine (`src/vendor/liquid-glass/`).

Deploy this directory as its own Vercel project (root directory `website`). `vercel.json` is preconfigured for Vite (`npm run build` -> `dist/`).

## Development

```bash
npm install
npm run dev      # local dev server
npm run build    # type-check (tsc --noEmit) and build dist/
npm run preview  # preview production build locally
```

## Layout

- `src/components/`: `Header`, `HeroSection`, `WorkflowSection`, `MeshSection`, `CraftSection`, `FooterSection`
- `src/vendor/liquid-glass/`: vendored `@lirikrexhepi/liquid-glass` v0.1.4 + `.d.ts` declarations (no private registry auth needed on Vercel)
- `src/lib/`: static release metadata (`release.ts`) and eager screenshot preloading (`preload.ts`)
- `src/styles/index.css`: Geist fonts, gallery tokens, frosted header capsule, and crossfade utilities
- `public/`: golden Mojave dune backdrop (`assets/dune.webp`), app/provider icons, 2x screenshots (`assets/shots/`), `og.jpg`, and Geist variable fonts (`fonts/`)
- `tools/`: Playwright screenshot scripts for regenerating real UI captures against mocked backends

## Regenerating screenshots

The screenshots capture the real Orchestrator desktop app over the golden Mojave dune wallpaper (`builtin-5`) against mocked Wails bindings in `tools/desktop.mjs`:

```bash
cd tools
npm install
node shoot-desktop.mjs
```

Raw 2x PNG captures land in `shots/raw/` (gitignored). Optimized `1000w` / `2000w` WebP files and `og.jpg` are written to `public/assets/shots/` and `public/assets/og.jpg`.
