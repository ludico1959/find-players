/**
 * Paleta do Find Players ("praia ao meio-dia"): mar, areia e bola.
 * Contraste conferido (WCAG AA, mínimo 4,5:1):
 * - texto branco sobre `primary`: 5,96:1
 * - `text` sobre `background`: 14,9:1
 * - no laranja (`accent`) use SEMPRE texto escuro (`onAccent`, 6,83:1); branco dá só 2,36:1.
 *
 * Por enquanto o app tem só tema claro; `dark` repete o claro para não quebrar
 * componentes que escolhem a cor pelo modo do aparelho.
 */

import '@/global.css';

import { Platform } from 'react-native';

const light = {
  // Base
  text: '#14232B',
  textSecondary: '#5B6B73',
  background: '#FAF6EE', // areia clara
  backgroundElement: '#F2E8D5', // cartões
  backgroundSelected: '#E6D8BC',
  border: '#E0D3B8',

  // Marca
  primary: '#0B6E79', // mar
  onPrimary: '#FFFFFF',
  accent: '#FF8A1F', // bola
  onAccent: '#14232B',

  // Status
  success: '#15803D', // inscrito
  warning: '#C2410C', // lista de espera
  danger: '#B42318', // cancelado, lotado, erros
} as const;

export const Colors = {
  light,
  dark: light,
} as const;

export type ThemeColor = keyof typeof Colors.light & keyof typeof Colors.dark;

export const Fonts = Platform.select({
  ios: {
    /** iOS `UIFontDescriptorSystemDesignDefault` */
    sans: 'system-ui',
    /** iOS `UIFontDescriptorSystemDesignSerif` */
    serif: 'ui-serif',
    /** iOS `UIFontDescriptorSystemDesignRounded` */
    rounded: 'ui-rounded',
    /** iOS `UIFontDescriptorSystemDesignMonospaced` */
    mono: 'ui-monospace',
  },
  default: {
    sans: 'normal',
    serif: 'serif',
    rounded: 'normal',
    mono: 'monospace',
  },
  web: {
    sans: 'var(--font-display)',
    serif: 'var(--font-serif)',
    rounded: 'var(--font-rounded)',
    mono: 'var(--font-mono)',
  },
});

export const Spacing = {
  half: 2,
  one: 4,
  two: 8,
  three: 16,
  four: 24,
  five: 32,
  six: 64,
} as const;

export const BottomTabInset = Platform.select({ ios: 50, android: 80 }) ?? 0;
export const MaxContentWidth = 800;
