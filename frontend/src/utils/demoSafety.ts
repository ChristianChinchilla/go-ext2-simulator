import type { DemoExample } from '../data/demos';

const normalizeText = (text: string): string =>
  text
    .replace(/\r\n/g, '\n')
    .split('\n')
    .map((line) => line.trim())
    .filter((line) => line.length > 0 && !line.startsWith('#'))
    .join('\n');

export const hasWorkspaceResources = (disksCount: number, reportsCount: number): boolean =>
  disksCount > 0 || reportsCount > 0;

export const matchesPreloadedDemoScript = (
  editorText: string,
  demos: DemoExample[]
): DemoExample | null => {
  const normalizedEditor = normalizeText(editorText);
  if (!normalizedEditor) return null;

  for (const demo of demos) {
    if (normalizeText(demo.script) === normalizedEditor) {
      return demo;
    }
  }
  return null;
};
