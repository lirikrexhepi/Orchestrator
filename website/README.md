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
- `src/lib/`: asset URL helper (`asset.ts`), shared backdrops and surface presets (`glass.ts`), release links (`release.ts`), and media preloading (`preload.ts`)
- `src/assets/fonts/`: bundled Geist and Geist Mono variable fonts
- `src/styles/index.css`: fonts, tokens, transparent navbar styling, and layout helpers
- `public/`: stage wallpapers (`assets/wallpapers/`), app and provider icons, 2x golden-dune app screenshots (`assets/shots/`), recorded UI videos (`assets/videos/`), and `og.jpg`
- `tools/`: Playwright scripts for screenshots (`shoot-desktop.mjs`) and real UI videos (`record-videos.mjs`)

## Deploying

Push changes on `dev`, then run `.\scripts\publish-website.ps1` from the repo root. It updates `website/`, `.github/workflows/website.yml`, and `README.md` on `main` without touching the hosted phone app, and GitHub Actions deploys `website/dist` to GitHub Pages.

## Regenerating media

```bash
cd tools
npm install
node shoot-desktop.mjs
node record-videos.mjs
```
