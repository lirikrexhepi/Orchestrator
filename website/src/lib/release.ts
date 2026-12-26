export interface ReleaseInfo {
  version: string
  downloadUrl: string
  releasePageUrl: string
  assetName: string
  sizeLabel: string
}

const RELEASE: ReleaseInfo = {
  version: 'v1.3.0',
  downloadUrl: 'https://github.com/lirikrexhepi/Orchestrator/releases/latest',
  releasePageUrl: 'https://github.com/lirikrexhepi/Orchestrator/releases',
  assetName: 'Windows installer',
  sizeLabel: '',
}

export function useLatestRelease(): ReleaseInfo {
  return RELEASE
}
