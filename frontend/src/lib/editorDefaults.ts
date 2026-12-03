import type { EditorDefaultsDTO } from '../api/types';

export type MsKind = keyof EditorDefaultsDTO;

export const BUILTIN_DEFAULTS: Readonly<EditorDefaultsDTO> = { wait_ms: 100, key_delay_ms: 50, other_ms: 5000 };

const RANGE: Record<MsKind, readonly [number, number]> = { wait_ms: [1, 600_000], key_delay_ms: [0, 5000], other_ms: [0, 600_000] };

export function validMs(kind: MsKind, v: unknown): v is number {
  return typeof v === 'number' && Number.isInteger(v) && v >= RANGE[kind][0] && v <= RANGE[kind][1];
}

export function resolveDefaults(...layers: (Partial<Record<MsKind, unknown>> | null | undefined)[]): EditorDefaultsDTO {
  const out = { ...BUILTIN_DEFAULTS };
  for (const layer of layers) {
    if (!layer) continue;
    for (const k of Object.keys(out) as MsKind[]) if (validMs(k, layer[k])) out[k] = layer[k];
  }
  return out;
}
