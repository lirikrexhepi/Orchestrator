# Orchestrator Website

Product page for **Orchestrator**, built with Vite, React 19, TypeScript, Tailwind CSS v4, and Motion.

Live site: https://lirikrexhepi.github.io/Orchestrator/

## Development

```bash
npm install
npm run dev      # local dev server
npm run build    # type-check (tsc --noEmit) and build dist/
npm run preview  # preview production build locally
```

To build for the GitHub Pages subpath:

```bash
VITE_BASE=/Orchestrator/ npm run build
```

## Layout

- `src/components/`: `Header`, `HeroSection`, `MultiAgentSection`, `WorkspaceSection`, `BotsSection`, `MeshSection`, `FooterSection`
- `src/lib/`: asset URL helper (`asset.ts`), glass material presets (`glass.ts`), release links (`release.ts`), and screenshot preloading (`preload.ts`)
- `src/assets/fonts/`: bundled Geist and Geist Mono variable fonts
- `src/styles/index.css`: fonts, tokens, and layout helpers
- `public/`: golden Mojave dune backdrop (`assets/dune.webp`), app and provider icons, 2x screenshots (`assets/shots/`), and `og.jpg`
- `tools/`: Playwright screenshot scripts for regenerating real UI captures against mocked backends

## Deploying

Push changes on `dev`, then run `.\scripts\publish-website.ps1` from the repo root. It updates `website/`, `.github/workflows/website.yml`, and `README.md` on `main` without touching the hosted phone app, and GitHub Actions deploys `website/dist` to GitHub Pages.

## Regenerating screenshots

```bash
cd tools
npm install
node shoot-desktop.mjs
```

Raw 2x PNG captures land in `shots/raw/` (gitignored). Optimized `1000w` and `2000w` WebP files and `og.jpg` are written to `public/assets/shots/` and `public/assets/og.jpg`.
