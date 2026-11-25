import { Colors } from '@/constants/theme';

// O app tem só o tema claro por enquanto (ver src/constants/theme.ts).
// Manter este gancho permite adicionar o modo escuro depois sem mexer nas telas.
export function useTheme() {
  return Colors.light;
}
