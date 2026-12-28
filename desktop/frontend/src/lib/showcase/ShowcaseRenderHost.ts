import { EventsOn } from '../../../wailsjs/runtime/runtime';
import { renderShowcaseVideo } from './renderer';
import type { ShowcaseManifest, ShowcaseRenderRequest } from './types';

async function runShowcaseJob(req: ShowcaseRenderRequest): Promise<void> {
  try {
    const manifestRes = await fetch(req.manifestUrl, { cache: 'no-store' });
    if (!manifestRes.ok) {
      throw new Error(`Failed to fetch showcase manifest (HTTP ${manifestRes.status})`);
    }
    const manifest = (await manifestRes.json()) as ShowcaseManifest;
    const output = await renderShowcaseVideo(manifest);

    const uploadRes = await fetch(req.resultUrl, {
      method: 'POST',
      headers: {
        'Content-Type': 'video/mp4',
        'X-Showcase-Duration-Ms': String(output.durationMs),
        'X-Showcase-Frames': String(output.outputFrames),
        'X-Showcase-Width': String(output.width),
        'X-Showcase-Height': String(output.height),
      },
      body: output.buffer,
    });
    if (!uploadRes.ok) {
      throw new Error(`Failed to upload showcase video (HTTP ${uploadRes.status})`);
    }
  } catch (err) {
    const message = err instanceof Error ? err.message : String(err);
    await fetch(req.errorUrl, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ error: message }),
    }).catch(() => {});
  }
}

export function installShowcaseRenderHost(): () => void {
  const off = EventsOn('browser:showcase_render', (payload: unknown) => {
    const req = payload as ShowcaseRenderRequest | null;
    if (!req || !req.manifestUrl || !req.resultUrl || !req.errorUrl) return;
    void runShowcaseJob(req);
  });
  return () => {
    if (typeof off === 'function') off();
  };
}
