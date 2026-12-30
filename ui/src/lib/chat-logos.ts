// The logos of the services messages are sent through.
import type { Component } from 'svelte';
import type { IdentityProvider } from '../core/types.ts';
import TelegramLogo from '../components/logos/TelegramLogo.svelte';
import ZaloLogo from '../components/logos/ZaloLogo.svelte';

export const CHAT_LOGOS: Record<IdentityProvider, Component<{ size?: number }>> = { telegram: TelegramLogo, zalo: ZaloLogo, zalochat: ZaloLogo };
