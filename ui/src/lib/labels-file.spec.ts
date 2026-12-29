import { expect, it } from 'vitest';
import { parseLabels } from './labels-file.ts';

it('reads class names from text and data.yaml', () => {
  for (const [src, want] of [
    ['helmet\r\nno helmet\n\n', ['helmet', 'no helmet']],
    ['\uFEFFxe máy\nô tô', ['xe máy', 'ô tô']],
    ['train: a\nnc: 2\nnames: [\'a, b\', "c"]\n', ['a, b', 'c']],
    ["names: ['a',\n  'b']\nnc: 2", ['a', 'b']],
    ['names:\n  0: person\n  1: "red car" \n# x\nnc: 2', ['person', 'red car']],
    ['names:\n  10: k\n  2: c', ['c', 'k']],
    ['nc: 2\nnames:\n- a # first\n- b\ntrain: x', ['a', 'b']],
    ["names: {0: 'a', 1: b}", ['a', 'b']],
    ["names: [driver's bag, x]", ["driver's bag", 'x']],
    ['', []],
  ] as [string, string[]][]) expect(parseLabels(src), src).toEqual(want);
});
