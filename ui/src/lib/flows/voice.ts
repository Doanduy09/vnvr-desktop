import { t } from '../i18n.svelte.ts';

/** Why the computer's own voice read it and not the chosen one ('' : it did not). */
export function insteadText(why: string): string {
  switch (why) {
    case '':
      return '';
    case 'key':
      return t('The service refused the key, so the voice of this computer read it. Check the key.');
    case 'nokey':
      return t('There is no key for this voice yet, so the voice of this computer read it.');
    default:
      return t('The voice service did not answer, so the voice of this computer read it.');
  }
}
