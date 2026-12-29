// Scenarios to start from. Cameras, services and chats are left to the user.
import type { Component } from 'svelte';
import type { Flow } from '../../core/types.ts';
import { t } from '../i18n.svelte.ts';
import { build, emptyFlow, type Tree } from './graph.ts';
import { defaultsOf } from './blocks.ts';
import Moon from '@lucide/svelte/icons/moon';
import School from '@lucide/svelte/icons/school';
import Smartphone from '@lucide/svelte/icons/smartphone';
import Car from '@lucide/svelte/icons/car';
import Flame from '@lucide/svelte/icons/flame';
import Dog from '@lucide/svelte/icons/dog';
import Workflow from '@lucide/svelte/icons/workflow';

export const FLOW_ICONS: Record<string, Component<any>> = { moon: Moon, school: School, phone: Smartphone, car: Car, flame: Flame, dog: Dog, workflow: Workflow };
export const flowIcon = (f: Pick<Flow, 'icon'>) => FLOW_ICONS[f.icon ?? ''] ?? Workflow;

export interface Template {
  id: string;
  icon: string;
  name: string;
  who: string;
  make: () => Flow;
}
const END: Tree = ['end'];
// Tokens stay as they are: they are filled in when the scenario runs.
const K = { camera: '{camera}', time: '{time}', answer: '{answer}', plate: '{plate}' };

export function templates(): Template[] {
  const T = (id: string, icon: string, name: string, who: string, start: Parameters<typeof build>[2], tree: Tree): Template => ({ id, icon, name, who, make: () => build(name, icon, start, tree, defaultsOf) });
  return [
    T('stranger', 'moon', t('Stranger at night'), t('Homes'), { from: '22:00', to: '06:00' },
      ['see', { class: 'person', hold: 3 }, ['face', {}, {
        known: END,
        stranger: ['snap', { object: true }, ['ask', { question: t('Is this person climbing the gate, forcing a lock or peering into the house?') }, {
          yes: [['speak', { text: t('This area has cameras. The owner has been told.') }, END], ['zalo', { text: t('A stranger at {camera}, {time}. {answer}', K) }, END]],
          no: END,
          unsure: ['notice', { text: t('Please look at {camera}, {time}', K) }, END],
        }]],
        unsure: ['notice', { text: t('Somebody at {camera}, face not clear', K) }, END],
      }]]),
    T('class', 'school', t('Classroom: remind when copying'), t('Schools'), { from: '07:00', to: '11:30', rest: 300 },
      ['clock', { every: 60 }, ['snap', {}, ['ask', { question: t('Is a pupil in the picture looking at notes or at another pupil’s work?') }, {
        yes: ['speak', { text: t('Please, everyone, keep to your own work.') }, ['zalo', { text: t('{camera}, {time}: maybe copying, please check the picture. {answer}', K) }, END]],
        no: END,
        unsure: ['mark', { label: t('For the teacher to check') }, END],
      }]]]),
    T('phone', 'phone', t('Phone during working hours'), t('Shops and offices'), { from: '08:00', to: '17:30', rest: 1800 },
      ['see', { class: 'phone', hold: 30 }, ['snap', {}, [['tele', { text: t('Phone in use at {camera}, {time}', K) }, END], ['mark', { label: t('Using a phone') }, END]]]]),
    T('car', 'car', t('Unknown vehicle at the gate'), t('Companies and apartment blocks'), { rest: 0, busy: 'both' },
      ['plate', {}, ['list', {}, { yes: END, no: ['snap', {}, ['zalo', { text: t('Unknown vehicle {plate} at {camera}, {time}', K) }, END]] }]]),
    T('fire', 'flame', t('Smoke or fire'), t('Warehouses and kitchens'), { rest: 0 },
      ['clock', { every: 60 }, ['snap', {}, ['ask', { question: t('Is there smoke or an open fire?') }, {
        yes: [['speak', { text: t('Possible fire. Please check now.'), volume: 100 }, END], ['tele', { text: t('Possible fire at {camera}! {answer}', K) }, END]],
        no: END,
        unsure: ['notice', { text: t('The AI is not sure, look at {camera}', K), loud: true }, END],
      }]]]),
    T('pet', 'dog', t('Dog on the sofa'), t('Homes'), { rest: 300 },
      ['see', { class: 'dog', hold: 3 }, ['speak', { text: t('Get down!') }, ['mark', { label: t('Dog on the sofa') }, END]]]),
  ];
}
export const blankFlow = () => emptyFlow(t('New scenario'), 'workflow', defaultsOf('start'));
