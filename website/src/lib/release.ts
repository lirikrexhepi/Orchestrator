export interface ReleaseInfo {
  version: string
  downloadUrl: string
  releasePageUrl: string
  phoneAppUrl: string
  repoUrl: string
  assetName: string
  sizeLabel: string
}

const RELEASE: ReleaseInfo = {
  version: 'v1.3.1',
  downloadUrl: 'https://github.com/lirikrexhepi/Orchestrator/releases/latest',
  releasePageUrl: 'https://github.com/lirikrexhepi/Orchestrator/releases',
  phoneAppUrl: 'https://orchestrator-mobile.vercel.app',
  repoUrl: 'https://github.com/lirikrexhepi/Orchestrator',
  assetName: 'Windows installer',
  sizeLabel: '',
}

export function useLatestRelease(): ReleaseInfo {
  return RELEASE
}
