// Cloud AI services: what there is to choose from, ready-made questions, and
// how many pictures a question sends.
import { t } from './i18n.svelte.ts';
import type { AICloudCheck, AICloudKind, AICloudService } from '../core/types.ts';

export const MARKET_URL = 'https://github.com/vnvr-app/vnvr-market/';
export const MAX_CHECKS = 4;
export const MAX_SERVICES = 8;
export const EVERY = [10, 30, 60, 300, 900, 3600] as const;

export interface ServiceKind {
  kind: AICloudKind;
  name: string;
  host: string;
  /** Where the account's key is made. */
  keyUrl?: string;
  model?: string;
}

/** Claude's models, cheapest first: the choice is the user's, it sets the cost. */
export const CLAUDE_MODELS = [
  { id: 'claude-haiku-5-5', name: 'Haiku 5.5' },
  { id: 'claude-sonnet-5-6', name: 'Sonnet 5.6' },
  { id: 'claude-opus-5-6', name: 'Opus 5.6' },
] as const;

export const SERVICE_KINDS: ServiceKind[] = [
  { kind: 'claude', name: 'Claude', host: 'api.anthropic.com', keyUrl: 'https://platform.claude.com/settings/keys' },
  { kind: 'gemini', name: 'Google Gemini', host: 'generativelanguage.googleapis.com', keyUrl: 'https://aistudio.google.com/apikey', model: 'gemini-flash-latest' },
  { kind: 'gdecision', name: 'Gemini Decisions', host: 'generativelanguage.googleapis.com', keyUrl: 'https://aistudio.google.com/apikey', model: 'gemini-decision-2' },
  { kind: 'openai', name: 'OpenAI', host: 'api.openai.com', keyUrl: 'https://platform.openai.com/api-keys', model: 'gpt-5.4-mini' },
  { kind: 'openrouter', name: 'OpenRouter', host: 'openrouter.ai', keyUrl: 'https://openrouter.ai/settings/keys' },
  { kind: 'gvision', name: 'Google Cloud Vision', host: 'vision.googleapis.com', keyUrl: 'https://console.cloud.google.com/apis/library/vision.googleapis.com' },
  { kind: 'custom', name: '', host: '' },
];

export const kindInfo = (k: AICloudKind): ServiceKind => SERVICE_KINDS.find((x) => x.kind === k) ?? SERVICE_KINDS[SERVICE_KINDS.length - 1]!;

export function kindName(k: AICloudKind): string {
  return kindInfo(k).name || t('OpenAI-compatible server');
}

export function kindHint(k: AICloudKind): string {
  switch (k) {
    case 'claude':
    case 'gemini':
      return t('Answers questions about a picture');
    case 'openai':
      return t('Answers questions about a picture');
    case 'gdecision':
      return t('Yes or no with a confidence, low cost');
    case 'openrouter':
      return t('Many models with one key');
    case 'gvision':
      return t('Finds objects by name, no questions');
    default:
      return t('Your own server, Ollama, LM Studio…');
  }
}

/** Where pictures go, for warnings. */
export function serviceHost(s: Pick<AICloudService, 'kind' | 'url'>): string {
  if (s.kind !== 'custom') return kindInfo(s.kind).host;
  try {
    return new URL(s.url ?? '').host;
  } catch {
    return s.url ?? '';
  }
}

/** https anywhere, http only on this computer or the local network (as the core checks). */
export function serviceUrlOk(raw: string): boolean {
  let u: URL;
  try {
    u = new URL(raw.trim());
  } catch {
    return false;
  }
  if (u.username || u.password || u.search || u.hash) return false;
  if (u.protocol === 'https:') return true;
  const h = u.hostname;
  return u.protocol === 'http:' && (h === 'localhost' || h === '[::1]' || /^(127|10)\.\d+\.\d+\.\d+$/.test(h) || /^192\.168\.\d+\.\d+$/.test(h) || /^172\.(1[6-9]|2\d|3[01])\.\d+\.\d+$/.test(h));
}

/** Pictures a check sends on an average day. */
export function perDay(c: Pick<AICloudCheck, 'every' | 'schedule'>): number {
  const on = c.schedule ? [...c.schedule].filter((x) => x === 'a').length / c.schedule.length : 1;
  return Math.round((86400 / c.every) * on);
}

export function everyLabel(s: number): string {
  if (s < 60) return t('Every {n} seconds', { n: s });
  if (s === 60) return t('Every minute');
  if (s < 3600) return t('Every {n} minutes', { n: Math.round(s / 60) });
  if (s === 3600) return t('Every hour');
  return t('Every {n} minutes', { n: Math.round(s / 60) });
}

export interface Preset {
  id: string;
  name: string;
  question: string;
}

/** Questions to start from. */
export function presets(k: AICloudKind | undefined): Preset[] {
  if (k === 'gvision')
    return [
      { id: 'pets', name: t('Dog or cat'), question: 'Dog, Cat' },
      { id: 'phone', name: t('Phone', { context: 'object' }), question: 'Mobile phone' },
      { id: 'bag', name: t('Bag left behind'), question: 'Backpack, Handbag, Luggage & bags' },
    ];
  return [
    { id: 'phone', name: t('Using a phone'), question: t('Is someone holding or looking at a phone?') },
    { id: 'helmet', name: t('No safety helmet'), question: t('Is someone here without a safety helmet on their head?') },
    { id: 'sleep', name: t('Asleep at work'), question: t('Is someone asleep, with their head on the desk or lying down?') },
    { id: 'fire', name: t('Smoke or fire'), question: t('Is there smoke or an open fire?') },
    { id: 'fall', name: t('Person on the ground'), question: t('Is someone lying on the ground?') },
    { id: 'door', name: t('Door left open'), question: t('Is the door open?') },
  ];
}

/** Models to start from; any other the provider has can be typed in. */
export function modelIdeas(k: AICloudKind): { id: string; name: string; hint?: string }[] {
  if (k === 'claude') return CLAUDE_MODELS.map((m) => ({ ...m, hint: claudeHint(m.id) }));
  const own = kindInfo(k).model;
  return own ? [{ id: own, name: own }] : [];
}

/** What a Claude model is good for. */
export function claudeHint(id: string): string {
  return id.includes('haiku') ? t('Lowest cost, fast') : id.includes('opus') ? t('Sees the most, costs the most') : t('In between');
}

export function answerLabel(a: string | undefined): string {
  switch (a) {
    case 'yes':
      return t('Yes', { context: 'answer' });
    case 'no':
      return t('No', { context: 'answer' });
    case 'unsure':
      return t('Not sure');
    default:
      return t('Not asked yet');
  }
}

/** An id not used by the camera's other checks. */
export function newCheckId(have: AICloudCheck[]): string {
  let i = 1;
  while (have.some((c) => c.id === `c${i}`)) i++;
  return `c${i}`;
}
