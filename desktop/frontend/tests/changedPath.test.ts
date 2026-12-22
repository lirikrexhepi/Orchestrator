import { test } from 'node:test';
import assert from 'node:assert/strict';
import { formatChangedPath } from '../src/components/agent-session/changedPath.ts';

test('file inside the workspace shows a project-relative path', () => {
  const out = formatChangedPath('C:\\Users\\PC\\Projects\\app\\src\\ui\\Button.tsx', 'C:\\Users\\PC\\Projects\\app');
  assert.deepEqual(out, { dir: 'src/ui/', base: 'Button.tsx', full: 'C:\\Users\\PC\\Projects\\app\\src\\ui\\Button.tsx' });
});

test('workspace match ignores drive-letter case and slash style', () => {
  const out = formatChangedPath('c:/Users/PC/Projects/app/main.go', 'C:\\Users\\PC\\Projects\\app\\');
  assert.equal(out.dir, '');
  assert.equal(out.base, 'main.go');
});

test('workspace match does not accept a sibling with the same prefix', () => {
  const out = formatChangedPath('C:\\Users\\PC\\Projects\\app-two\\main.go', 'C:\\Users\\PC\\Projects\\app');
  assert.equal(out.dir, '');
  assert.equal(out.base, 'main.go');
});

test('claude memory files collapse to a tilde path', () => {
  const full = 'C:\\Users\\PC\\.claude\\projects\\C--Users-PC-Projects-project-home-configurator\\memory\\feedback-orchestrator-browser-first.md';
  const out = formatChangedPath(full, 'C:\\Users\\PC\\Projects\\other');
  assert.equal(out.dir, '~/.claude/…/memory/');
  assert.equal(out.base, 'feedback-orchestrator-browser-first.md');
  assert.equal(out.full, full);
});

test('top-level agent config files keep a short tilde path', () => {
  const out = formatChangedPath('/home/dev/.claude/settings.json', '/work/app');
  assert.equal(out.dir, '~/.claude/');
  assert.equal(out.base, 'settings.json');
});

test('other agent directories collapse the same way', () => {
  const out = formatChangedPath('C:/Users/PC/.gemini/antigravity/brain/abc/plan.md', undefined);
  assert.equal(out.dir, '~/.gemini/…/abc/');
  assert.equal(out.base, 'plan.md');
});

test('unknown files outside the workspace show only the file name', () => {
  const out = formatChangedPath('D:\\scratch\\deep\\notes.txt', 'C:\\Users\\PC\\Projects\\app');
  assert.equal(out.dir, '');
  assert.equal(out.base, 'notes.txt');
  assert.equal(out.full, 'D:\\scratch\\deep\\notes.txt');
});

test('relative paths are kept as given', () => {
  const out = formatChangedPath('src/a.ts', 'C:\\Users\\PC\\Projects\\app');
  assert.equal(out.dir, 'src/');
  assert.equal(out.base, 'a.ts');
});

test('already-slugged claude project directory paths collapse cleanly', () => {
  const raw = 'C--Users-PC-Projects-project-home-configurator/memory/feedback-orchestrator-browser-first.md';
  const out = formatChangedPath(raw, 'C:\\Users\\PC\\Projects\\other');
  assert.equal(out.dir, '…/memory/');
  assert.equal(out.base, 'feedback-orchestrator-browser-first.md');
  assert.equal(out.full, raw);
});

test('already-slugged top-level file collapses the slugged directory', () => {
  const raw = 'C--Users-PC-Projects-app/notes.md';
  const out = formatChangedPath(raw, undefined);
  assert.equal(out.dir, '…/');
  assert.equal(out.base, 'notes.md');
  assert.equal(out.full, raw);
});
