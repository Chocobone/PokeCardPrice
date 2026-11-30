// 보유 수량 입력 (#10 Q4: 1~9,999).
export const MAX_QUANTITY = 9999
export const QUANTITY_ERROR = '수량은 1~9,999 사이의 정수로 입력해 주세요.'

/** 입력한 수량. 1~9,999 의 정수가 아니면 null. */
export function parseQuantity(input: string): number | null {
  const s = input.trim()
  return /^[1-9]\d{0,3}$/.test(s) ? Number(s) : null
}
