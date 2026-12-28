import { BACKGROUND_PRESETS, FRAME_STYLES, formatDisplayUrl } from './presets';
import { clamp } from './timeline';
import type { ShowcaseFrameStyle, ShowcaseOptions, ShowcaseSampleState, UrlChangeState } from './types';

export interface WindowLayout {
  winX: number;
  winY: number;
  winW: number;
  winH: number;
  titleBarH: number;
  viewX: number;
  viewY: number;
  viewW: number;
  viewH: number;
  radius: number;
}

export function computeWindowLayout(
  canvasW: number,
  canvasH: number,
  viewportW: number,
  viewportH: number,
  frameStyle: ShowcaseFrameStyle,
): WindowLayout {
  const cfg = FRAME_STYLES[frameStyle] || FRAME_STYLES.macos;
  const safeVW = Math.max(1, viewportW);
  const safeVH = Math.max(1, viewportH);

  if (frameStyle === 'none') {
    return {
      winX: 0,
      winY: 0,
      winW: canvasW,
      winH: canvasH,
      titleBarH: 0,
      viewX: 0,
      viewY: 0,
      viewW: canvasW,
      viewH: canvasH,
      radius: 0,
    };
  }

  const padX = canvasW * cfg.paddingRatio;
  const padY = canvasH * cfg.paddingRatio;
  const maxWinW = Math.max(200, canvasW - padX * 2);
  const maxWinH = Math.max(160, canvasH - padY * 2);
  const scaleFactor = clamp(Math.min(canvasW / 1920, canvasH / 1080), 0.5, 1.25);
  const titleBarH = Math.round(cfg.titleBarHeight * scaleFactor);
  const radius = Math.round(cfg.cornerRadius * scaleFactor);

  const availViewW = maxWinW;
  const availViewH = Math.max(120, maxWinH - titleBarH);
  const aspect = safeVW / safeVH;

  let viewW = availViewW;
  let viewH = viewW / aspect;
  if (viewH > availViewH) {
    viewH = availViewH;
    viewW = viewH * aspect;
  }

  const winW = Math.round(viewW);
  const winH = Math.round(viewH + titleBarH);
  const winX = Math.round((canvasW - winW) / 2);
  const winY = Math.round((canvasH - winH) / 2);

  return {
    winX,
    winY,
    winW,
    winH,
    titleBarH,
    viewX: winX,
    viewY: winY + titleBarH,
    viewW: winW,
    viewH: Math.round(viewH),
    radius,
  };
}

function traceRoundRect(
  ctx: CanvasRenderingContext2D,
  x: number,
  y: number,
  w: number,
  h: number,
  r: number,
): void {
  const rad = Math.min(r, w / 2, h / 2);
  ctx.beginPath();
  if (rad <= 0) {
    ctx.rect(x, y, w, h);
    return;
  }
  ctx.moveTo(x + rad, y);
  ctx.lineTo(x + w - rad, y);
  ctx.quadraticCurveTo(x + w, y, x + w, y + rad);
  ctx.lineTo(x + w, y + h - rad);
  ctx.quadraticCurveTo(x + w, y + h, x + w - rad, y + h);
  ctx.lineTo(x + rad, y + h);
  ctx.quadraticCurveTo(x, y + h, x, y + h - rad);
  ctx.lineTo(x, y + rad);
  ctx.quadraticCurveTo(x, y, x + rad, y);
  ctx.closePath();
}

function drawBackground(
  ctx: CanvasRenderingContext2D,
  width: number,
  height: number,
  options: ShowcaseOptions,
  bgImage: CanvasImageSource | null,
  bgW: number,
  bgH: number,
): void {
  const preset = BACKGROUND_PRESETS[options.background] || BACKGROUND_PRESETS['night-dune'];

  if (bgImage && bgW > 0 && bgH > 0) {
    const scale = Math.max(width / bgW, height / bgH);
    const drawW = bgW * scale;
    const drawH = bgH * scale;
    ctx.drawImage(bgImage, (width - drawW) / 2, (height - drawH) / 2, drawW, drawH);
  } else {
    const grad = ctx.createRadialGradient(
      width * 0.5,
      height * 0.35,
      width * 0.05,
      width * 0.5,
      height * 0.5,
      Math.max(width, height) * 0.78,
    );
    grad.addColorStop(0, preset.gradientStops[0]);
    grad.addColorStop(0.55, preset.gradientStops[1]);
    grad.addColorStop(1, preset.gradientStops[2]);
    ctx.fillStyle = grad;
    ctx.fillRect(0, 0, width, height);
  }

  if (preset.vignetteAlpha > 0) {
    const vig = ctx.createRadialGradient(
      width * 0.5,
      height * 0.5,
      Math.min(width, height) * 0.25,
      width * 0.5,
      height * 0.5,
      Math.max(width, height) * 0.75,
    );
    vig.addColorStop(0, 'rgba(0,0,0,0)');
    vig.addColorStop(1, `rgba(0,0,0,${preset.vignetteAlpha})`);
    ctx.fillStyle = vig;
    ctx.fillRect(0, 0, width, height);
  }
}

function drawMacTitleBar(
  ctx: CanvasRenderingContext2D,
  layout: WindowLayout,
  frameStyle: ShowcaseFrameStyle,
  displayUrl: string,
  urlHighlight = 0,
): void {
  const cfg = FRAME_STYLES[frameStyle] || FRAME_STYLES.macos;
  if (layout.titleBarH <= 0) return;

  ctx.fillStyle = cfg.chromeBg;
  ctx.fillRect(layout.winX, layout.winY, layout.winW, layout.titleBarH);

  // Hairline separating chrome from viewport
  ctx.fillStyle = cfg.isLight ? 'rgba(0,0,0,0.08)' : 'rgba(255,255,255,0.07)';
  ctx.fillRect(layout.winX, layout.winY + layout.titleBarH - 1, layout.winW, 1);

  const scale = layout.titleBarH / 40;
  const cy = layout.winY + layout.titleBarH / 2;
  const dotR = 6 * scale;
  const dotGap = 20 * scale;
  const startX = layout.winX + 20 * scale;
  const colors = ['#ff5f57', '#febc2e', '#28c840'];

  for (let i = 0; i < 3; i++) {
    ctx.beginPath();
    ctx.arc(startX + i * dotGap, cy, dotR, 0, Math.PI * 2);
    ctx.fillStyle = colors[i];
    ctx.fill();
  }

  // Centered URL pill
  const pillW = clamp(layout.winW * 0.36, 180 * scale, 420 * scale);
  const pillH = 24 * scale;
  const pillX = layout.winX + (layout.winW - pillW) / 2;
  const pillY = cy - pillH / 2;

  traceRoundRect(ctx, pillX, pillY, pillW, pillH, pillH / 2);
  ctx.fillStyle = cfg.urlBg;
  ctx.fill();
  if (urlHighlight > 0.01) {
    ctx.save();
    ctx.lineWidth = 1;
    ctx.strokeStyle = cfg.isLight
      ? `rgba(0, 0, 0, ${0.16 * urlHighlight})`
      : `rgba(255, 255, 255, ${0.22 * urlHighlight})`;
    ctx.stroke();
    ctx.restore();
  }

  const fontSize = Math.round(12 * scale);
  ctx.font = `500 ${fontSize}px Geist, "Segoe UI", system-ui, sans-serif`;
  ctx.fillStyle = cfg.urlText;
  ctx.textAlign = 'center';
  ctx.textBaseline = 'middle';
  ctx.fillText(displayUrl, layout.winX + layout.winW / 2, cy + 0.5, pillW - 24 * scale);
}

function drawCursorAndRipples(
  ctx: CanvasRenderingContext2D,
  layout: WindowLayout,
  state: ShowcaseSampleState,
  canvasW: number,
): void {
  const { cursor } = state;
  if (!cursor.visible) return;
  const unit = clamp(canvasW / 1920, 0.55, 1.35);

  for (const r of cursor.ripples) {
    const rx = layout.viewX + r.x * layout.viewW;
    const ry = layout.viewY + r.y * layout.viewH;
    const radius = (10 + r.progress * 44) * unit;
    ctx.save();
    ctx.beginPath();
    ctx.arc(rx, ry, radius, 0, Math.PI * 2);
    ctx.fillStyle = `rgba(255, 255, 255, ${r.opacity * 0.22})`;
    ctx.fill();
    ctx.lineWidth = Math.max(1.5, 2.5 * (1 - r.progress * 0.5) * unit);
    ctx.strokeStyle = `rgba(255, 255, 255, ${r.opacity})`;
    ctx.stroke();
    ctx.restore();
  }

  if (cursor.opacity <= 0.01) return;

  const cx = layout.viewX + cursor.x * layout.viewW;
  const cy = layout.viewY + cursor.y * layout.viewH;
  const s = 1.65 * unit * cursor.scale;

  ctx.save();
  ctx.globalAlpha *= clamp(cursor.opacity, 0, 1);
  ctx.translate(cx, cy);
  if (cursor.tiltRad) {
    ctx.rotate(cursor.tiltRad);
  }
  ctx.scale(s, s);

  ctx.shadowColor = 'rgba(0, 0, 0, 0.42)';
  ctx.shadowBlur = 6;
  ctx.shadowOffsetX = 1;
  ctx.shadowOffsetY = 2;

  ctx.beginPath();
  ctx.moveTo(0, 0);
  ctx.lineTo(0, 20.5);
  ctx.lineTo(5.2, 16.2);
  ctx.lineTo(8.8, 23.2);
  ctx.lineTo(12.2, 21.6);
  ctx.lineTo(8.5, 14.5);
  ctx.lineTo(14.8, 14.5);
  ctx.closePath();

  ctx.lineWidth = 1.75;
  ctx.lineJoin = 'round';
  ctx.strokeStyle = '#ffffff';
  ctx.stroke();
  ctx.shadowColor = 'transparent';
  ctx.fillStyle = '#0d0e11';
  ctx.fill();
  ctx.restore();
}

function drawCaption(
  ctx: CanvasRenderingContext2D,
  width: number,
  height: number,
  text: string,
  opacity: number,
): void {
  if (!text || opacity <= 0.01) return;
  const scale = clamp(width / 1920, 0.6, 1.2);
  const fontSize = Math.round(20 * scale);
  ctx.save();
  ctx.globalAlpha = opacity;
  ctx.font = `500 ${fontSize}px Geist, "Segoe UI", system-ui, sans-serif`;
  const metrics = ctx.measureText(text);
  const padX = 24 * scale;
  const pillW = Math.min(width * 0.72, metrics.width + padX * 2);
  const pillH = 44 * scale;
  const x = (width - pillW) / 2;
  const y = height - pillH - 36 * scale;

  ctx.shadowColor = 'rgba(0, 0, 0, 0.35)';
  ctx.shadowBlur = 24 * scale;
  ctx.shadowOffsetY = 8 * scale;
  traceRoundRect(ctx, x, y, pillW, pillH, pillH / 2);
  ctx.fillStyle = 'rgba(18, 19, 23, 0.84)';
  ctx.fill();

  ctx.shadowColor = 'transparent';
  ctx.lineWidth = 1;
  ctx.strokeStyle = 'rgba(255, 255, 255, 0.14)';
  ctx.stroke();

  ctx.fillStyle = 'rgba(255, 255, 255, 0.94)';
  ctx.textAlign = 'center';
  ctx.textBaseline = 'middle';
  ctx.fillText(text, width / 2, y + pillH / 2 + 0.5, pillW - padX * 1.5);
  ctx.restore();
}

function drawUrlChangeToast(
  ctx: CanvasRenderingContext2D,
  width: number,
  layout: WindowLayout,
  frameStyle: ShowcaseFrameStyle,
  urlChange: UrlChangeState,
): void {
  if (!urlChange.url || urlChange.opacity <= 0.01) return;
  const scale = clamp(width / 1920, 0.6, 1.2);
  const fontSize = Math.round(14 * scale);
  const iconSize = 11 * scale;
  const iconGap = 9 * scale;
  const padX = 16 * scale;
  const pillH = 34 * scale;

  ctx.save();
  ctx.globalAlpha = urlChange.opacity;
  ctx.font = `500 ${fontSize}px Geist, "Segoe UI", system-ui, sans-serif`;
  const textW = Math.min(layout.winW * 0.68, ctx.measureText(urlChange.url).width);
  const pillW = Math.min(layout.winW - 32 * scale, textW + iconSize + iconGap + padX * 2);
  const centerX = layout.winX + layout.winW / 2;
  const topBase = frameStyle === 'none' ? 24 * scale : layout.viewY + 18 * scale;
  const x = centerX - pillW / 2;
  const y = topBase + urlChange.slideY * scale;

  ctx.shadowColor = 'rgba(0, 0, 0, 0.36)';
  ctx.shadowBlur = 20 * scale;
  ctx.shadowOffsetY = 6 * scale;
  traceRoundRect(ctx, x, y, pillW, pillH, pillH / 2);
  ctx.fillStyle = 'rgba(16, 16, 18, 0.88)';
  ctx.fill();

  ctx.shadowColor = 'transparent';
  ctx.lineWidth = 1;
  ctx.strokeStyle = 'rgba(255, 255, 255, 0.14)';
  ctx.stroke();

  const cy = y + pillH / 2;
  const ix = x + padX;
  ctx.beginPath();
  ctx.moveTo(ix, cy);
  ctx.lineTo(ix + iconSize * 0.82, cy);
  ctx.moveTo(ix + iconSize * 0.48, cy - iconSize * 0.32);
  ctx.lineTo(ix + iconSize * 0.85, cy);
  ctx.lineTo(ix + iconSize * 0.48, cy + iconSize * 0.32);
  ctx.lineWidth = Math.max(1.2, 1.5 * scale);
  ctx.lineCap = 'round';
  ctx.lineJoin = 'round';
  ctx.strokeStyle = 'rgba(255, 255, 255, 0.62)';
  ctx.stroke();

  ctx.fillStyle = 'rgba(255, 255, 255, 0.94)';
  ctx.textAlign = 'left';
  ctx.textBaseline = 'middle';
  ctx.fillText(urlChange.url, ix + iconSize + iconGap, cy + 0.5, pillW - padX * 2 - iconSize - iconGap);
  ctx.restore();
}

function drawIntroCard(
  ctx: CanvasRenderingContext2D,
  width: number,
  height: number,
  options: ShowcaseOptions,
  state: ShowcaseSampleState,
): void {
  const title = (options.title || '').trim();
  if (!title || state.introOpacity <= 0.01) return;
  const subtitle = (options.subtitle || '').trim();
  const scale = clamp(width / 1920, 0.55, 1.25);

  ctx.save();
  ctx.globalAlpha = state.introOpacity;
  ctx.fillStyle = 'rgba(8, 9, 12, 0.52)';
  ctx.fillRect(0, 0, width, height);

  ctx.translate(width / 2, height / 2);
  ctx.scale(state.introScale, state.introScale);

  const titleSize = Math.round(64 * scale);
  ctx.font = `600 ${titleSize}px Geist, "Segoe UI", system-ui, sans-serif`;
  ctx.fillStyle = 'rgba(255, 255, 255, 0.96)';
  ctx.textAlign = 'center';
  ctx.textBaseline = 'middle';
  const titleY = subtitle ? -20 * scale : 0;
  ctx.fillText(title, 0, titleY, width * 0.8);

  if (subtitle) {
    const subSize = Math.round(26 * scale);
    ctx.font = `400 ${subSize}px Geist, "Segoe UI", system-ui, sans-serif`;
    ctx.fillStyle = 'rgba(255, 255, 255, 0.68)';
    ctx.fillText(subtitle, 0, 34 * scale, width * 0.72);
  }
  ctx.restore();
}

export function renderShowcaseFrame(
  ctx: CanvasRenderingContext2D,
  width: number,
  height: number,
  options: ShowcaseOptions,
  frameImage: CanvasImageSource,
  frameW: number,
  frameH: number,
  state: ShowcaseSampleState,
  bgImage: CanvasImageSource | null,
  bgW: number,
  bgH: number,
): void {
  ctx.save();
  ctx.imageSmoothingEnabled = true;
  ctx.imageSmoothingQuality = 'high';
  ctx.clearRect(0, 0, width, height);

  // Full background drawn first so edges are always rich even during intro crossfade.
  drawBackground(ctx, width, height, options, bgImage, bgW, bgH);

  const layout = computeWindowLayout(
    width,
    height,
    state.frame.width || frameW || 1280,
    state.frame.height || frameH || 800,
    options.frame,
  );

  if (state.contentOpacity > 0.01) {
    ctx.save();
    ctx.globalAlpha = state.contentOpacity;

    const cam = state.camera;
    if (cam.scale > 1.001) {
      const targetX = layout.viewX + cam.focusX * layout.viewW;
      const targetY = layout.viewY + cam.focusY * layout.viewH;
      const halfW = width / (2 * cam.scale);
      const halfH = height / (2 * cam.scale);
      const camX = clamp(targetX, halfW, Math.max(halfW, width - halfW));
      const camY = clamp(targetY, halfH, Math.max(halfH, height - halfH));
      ctx.translate(width / 2, height / 2);
      ctx.scale(cam.scale, cam.scale);
      ctx.translate(-camX, -camY);
    }

    const cfg = FRAME_STYLES[options.frame] || FRAME_STYLES.macos;
    if (options.frame !== 'none') {
      ctx.save();
      traceRoundRect(ctx, layout.winX, layout.winY, layout.winW, layout.winH, layout.radius);
      ctx.shadowColor = 'rgba(0, 0, 0, 0.48)';
      ctx.shadowBlur = Math.round(56 * clamp(width / 1920, 0.6, 1.2));
      ctx.shadowOffsetY = Math.round(22 * clamp(height / 1008, 0.6, 1.2));
      ctx.fillStyle = cfg.chromeBg;
      ctx.fill();
      ctx.restore();
    }

    ctx.save();
    traceRoundRect(ctx, layout.winX, layout.winY, layout.winW, layout.winH, layout.radius);
    ctx.clip();

    drawMacTitleBar(ctx, layout, options.frame, formatDisplayUrl(state.frame.url), state.inIntro ? 0 : (state.urlChange?.highlight ?? 0));
    ctx.drawImage(frameImage, layout.viewX, layout.viewY, layout.viewW, layout.viewH);
    ctx.restore();

    if (options.frame !== 'none') {
      ctx.save();
      traceRoundRect(ctx, layout.winX + 0.5, layout.winY + 0.5, layout.winW - 1, layout.winH - 1, layout.radius);
      ctx.lineWidth = 1;
      ctx.strokeStyle = cfg.chromeBorder;
      ctx.stroke();
      ctx.restore();
    }

    drawCursorAndRipples(ctx, layout, state, width);
    ctx.restore();
  }

  if (state.inIntro) {
    drawIntroCard(ctx, width, height, options, state);
  } else {
    if (state.urlChange) {
      drawUrlChangeToast(ctx, width, layout, options.frame, state.urlChange);
    }
    if (state.caption) {
      drawCaption(ctx, width, height, state.caption.text, state.caption.opacity);
    }
  }

  ctx.restore();
}
