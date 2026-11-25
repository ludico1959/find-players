import { ChipRow, type ChipOption } from './chip-row';

type Props<T extends string> = {
  label: string;
  options: readonly ChipOption<T>[];
  /** null = "Todos" (sem filtro). */
  value: T | null;
  onChange: (value: T | null) => void;
  allLabel?: string;
};

// Filtro do calendário: "Todos" + uma opção por valor.
export function FilterRow<T extends string>({
  label,
  options,
  value,
  onChange,
  allLabel = 'Todos',
}: Props<T>) {
  return (
    <ChipRow<T | null>
      label={label}
      options={[{ value: null, label: allLabel }, ...options]}
      value={value}
      onChange={onChange}
      keyOf={(v) => v ?? '__all'}
    />
  );
}
