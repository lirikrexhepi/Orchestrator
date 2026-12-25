import { test } from 'node:test';
import assert from 'node:assert/strict';
import { locateFile, viewableFile } from '../src/components/agent-session/filePaths.ts';
import type { AgentStreamBlock } from '../src/components/agent-session/types.ts';

const bash = (command: string, output = '') => ({ type: 'tool_bash', id: command, command, output }) as AgentStreamBlock;

test('recognises files that can be opened beside the chat', () => {
  assert.equal(viewableFile('final_short.mp4'), 'final_short.mp4');
  assert.equal(viewableFile('C:\\My Videos\\cut 1.mp4'), 'C:\\My Videos\\cut 1.mp4');
  for (const code of ['npm test', 'main.go', '.png', 'https://a.dev/x.png', 'ffmpeg -i final_short.mp4']) {
    assert.equal(viewableFile(code), null, code);
  }
});

test('finds the full path of a bare file name from earlier work', () => {
  const blocks = [bash('ffmpeg -i in.wav C:\\out\\old\\final.mp4'), bash('ls', 'C:/work/out/final.mp4  30 MB\nC:/work/out/not_final.mp4')];
  assert.equal(locateFile(blocks, 'final.mp4'), 'C:/work/out/final.mp4');
  assert.equal(locateFile([bash('ls /c/Users/me/out/clip.mp4')], 'clip.mp4'), 'C:\\Users\\me\\out\\clip.mp4');
  assert.equal(locateFile([bash('render C:\\work\\out\\clip.mp4')], './out/clip.mp4'), 'C:\\work\\out\\clip.mp4');
  assert.equal(locateFile([], 'final.mp4'), 'final.mp4');
});
