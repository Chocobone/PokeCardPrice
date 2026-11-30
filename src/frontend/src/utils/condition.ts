// 상태 등급 표시 이름 (#14 Q7). 좋은 순.
import type { Condition } from '@/api/types'

export const CONDITIONS: { value: Condition; label: string }[] = [
  { value: 'near_mint', label: '거의 새것 (NM)' },
  { value: 'lightly_played', label: '약간 사용감 (LP)' },
  { value: 'moderately_played', label: '사용감 있음 (MP)' },
  { value: 'heavily_played', label: '많은 사용감 (HP)' },
  { value: 'damaged', label: '손상 (D)' },
]

/** 상태 등급 표시 이름. 모르는 값은 코드 그대로. */
export function conditionLabel(code: string): string {
  return CONDITIONS.find((c) => c.value === code)?.label ?? code
}
