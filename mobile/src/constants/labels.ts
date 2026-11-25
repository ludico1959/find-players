import type { Schemas } from '@/api/client';

// Textos em português para os valores que a API usa.

export const GENDER_OPTIONS = [
  { value: 'masculino', label: 'Masculino' },
  { value: 'feminino', label: 'Feminino' },
] as const satisfies readonly { value: Schemas['Gender']; label: string }[];

export const EVENT_GENDER_OPTIONS = [
  { value: 'masculino', label: 'Masculino' },
  { value: 'feminino', label: 'Feminino' },
  { value: 'misto', label: 'Misto' },
  { value: 'livre', label: 'Livre' },
] as const satisfies readonly { value: Schemas['EventGender']; label: string }[];

export const CATEGORY_OPTIONS = (['A', 'B', 'C', 'D', 'E'] as const).map((c) => ({
  value: c,
  label: c,
})) satisfies { value: Schemas['Category']; label: string }[];

export function genderLabel(g: Schemas['EventGender']) {
  return EVENT_GENDER_OPTIONS.find((o) => o.value === g)?.label ?? g;
}
