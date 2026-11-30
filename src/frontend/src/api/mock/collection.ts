// 내 컬렉션 목업. 메모리에만 두므로 새로고침하면 처음 자료로 돌아간다.
// 화면 확인용 규칙: 리버스 홀로는 비교 가격이 없고, 90일은 증감률만, 1년은 증감 전체가 null 이다.
import { ApiError } from '../client'
import type {
  CollectionEntry,
  CollectionItem,
  CollectionParams,
  CollectionPatch,
  CollectionSummary,
  Condition,
  NewCollectionItem,
  Page,
  Period,
  Price,
} from '../types'
import { MOCK_CARDS, type MockCard } from './data'
import { dateBefore, delay, mockStats, PERIOD_DAYS, scenario, variantPrice, variantsOf, withPrice } from './handlers'

const MAX_QUANTITY = 9999
const CONDITIONS: Condition[] = ['near_mint', 'lightly_played', 'moderately_played', 'heavily_played', 'damaged']

interface Row {
  id: number
  cardId: number
  variant: string
  condition: Condition
  quantity: number
  updatedAt: string
}

let nextId = 1
const stamp = () => new Date().toISOString()

// 두 쪽이 나오도록 30종. 앞의 것일수록 최근에 바꾼 것이다.
let rows: Row[] = MOCK_CARDS.slice(0, 22)
  .concat(MOCK_CARDS.filter((c) => c.language === 'ja').slice(0, 4))
  .concat(MOCK_CARDS.filter((c) => c.language === 'ko').slice(0, 4))
  .map((c, i) => ({
    id: nextId++,
    cardId: c.id,
    variant: i % 5 === 2 ? (variantsOf(c).at(-1) ?? 'normal') : 'normal',
    condition: CONDITIONS[i % CONDITIONS.length] ?? 'near_mint',
    quantity: (i % 4) + 1,
    updatedAt: new Date(Date.UTC(2026, 10, 16) - i * 3_600_000).toISOString(),
  }))

const notFound = () => new ApiError(404, 'not_found', '보유 카드를 찾을 수 없습니다')

async function enter(kind: 'collection' | 'summary' | 'mutations', signal?: AbortSignal) {
  await delay(signal)
  mockStats[kind]++
  if (scenario() === 'error') throw new ApiError(500, 'internal', '목업 서버 오류')
  if (scenario() === 'off') throw new ApiError(404, 'not_found', '없는 경로입니다')
}

function cardOf(id: number): MockCard {
  const card = MOCK_CARDS.find((c) => c.id === id)
  if (!card) throw new ApiError(404, 'not_found', '카드를 찾을 수 없습니다')
  return card
}

/** 보이는 항목 (최근에 바꾼 순). */
function visible(): Row[] {
  if (scenario() === 'empty') return []
  return rows
    .filter((r) => scenario() !== 'unpriced' || cardOf(r.cardId).language === 'ko')
    .sort((a, b) => b.updatedAt.localeCompare(a.updatedAt) || b.id - a.id)
}

/** 평가 단가. 원화로 환산되지 않으면 없다. */
function unitPrice(r: Row): Price | null {
  const p = variantPrice(cardOf(r.cardId), r.variant, 0)
  return p?.krw ? p : null
}

const valueOf = (p: Price, r: Row) => Number(p.krw) * r.quantity

const entry = (r: Row): CollectionEntry => ({ ...r })

export async function listCollection(params: CollectionParams, signal?: AbortSignal): Promise<Page<CollectionItem>> {
  await enter('collection', signal)
  const page = params.page ?? 1
  const size = params.size ?? 24
  const all = visible()
  const items = all.slice((page - 1) * size, page * size).map((r): CollectionItem => {
    const unit = unitPrice(r)
    return {
      id: r.id,
      card: withPrice(cardOf(r.cardId)),
      variant: r.variant,
      condition: r.condition,
      quantity: r.quantity,
      unitPrice: unit,
      valueKrw: unit ? String(valueOf(unit, r)) : null,
      updatedAt: r.updatedAt,
    }
  })
  return { items, page, size, total: all.length }
}

export async function getCollectionSummary(period: Period, signal?: AbortSignal): Promise<CollectionSummary> {
  await enter('summary', signal)
  const all = visible()
  const s: CollectionSummary = {
    period,
    compareOn: dateBefore(PERIOD_DAYS[period]),
    itemCount: all.length,
    quantity: 0,
    totalKrw: '0',
    priced: { items: 0, quantity: 0 },
    unpriced: { items: 0, quantity: 0 },
    comparable: { items: 0, quantity: 0 },
    changeKrw: null,
    changeRate: null,
  }
  let total = 0
  let current = 0
  let previous = 0
  for (const r of all) {
    s.quantity += r.quantity
    const unit = unitPrice(r)
    const tally = unit ? s.priced : s.unpriced
    tally.items++
    tally.quantity += r.quantity
    if (!unit) continue
    const value = valueOf(unit, r)
    total += value
    const before = variantPrice(cardOf(r.cardId), r.variant, PERIOD_DAYS[period])
    if (period === '1y' || r.variant === 'reverse_holofoil' || !before?.krw) continue
    s.comparable.items++
    s.comparable.quantity += r.quantity
    current += value
    previous += valueOf(before, r)
  }
  s.totalKrw = String(total)
  if (s.comparable.items > 0) {
    s.changeKrw = String(current - previous)
    if (period !== '90d') s.changeRate = Math.round(((current - previous) / previous) * 1e6) / 1e6
  }
  return s
}

function checkQuantity(n: number) {
  if (!Number.isInteger(n) || n < 1 || n > MAX_QUANTITY) {
    throw new ApiError(400, 'invalid_body', '수량은 1~9999 사이의 정수여야 합니다')
  }
}

export async function addToCollection(item: NewCollectionItem): Promise<{ entry: CollectionEntry; merged: boolean }> {
  await enter('mutations')
  checkQuantity(item.quantity)
  if (!variantsOf(cardOf(item.cardId)).includes(item.variant)) {
    throw new ApiError(404, 'not_found', '카드 또는 변형을 찾을 수 없습니다')
  }
  const same = rows.find((r) => r.cardId === item.cardId && r.variant === item.variant && r.condition === item.condition)
  if (!same) {
    const row: Row = { id: nextId++, ...item, updatedAt: stamp() }
    rows = [...rows, row]
    return { entry: entry(row), merged: false }
  }
  if (same.quantity + item.quantity > MAX_QUANTITY) {
    throw new ApiError(409, 'quantity_limit', '한 항목의 수량은 9999장까지입니다')
  }
  same.quantity += item.quantity
  same.updatedAt = stamp()
  return { entry: entry(same), merged: true }
}

export async function updateCollectionItem(id: number, patch: CollectionPatch): Promise<CollectionEntry> {
  await enter('mutations')
  const row = rows.find((r) => r.id === id)
  if (patch.quantity !== undefined) checkQuantity(patch.quantity)
  if (!row) throw notFound()
  const condition = patch.condition ?? row.condition
  if (rows.some((r) => r.id !== id && r.cardId === row.cardId && r.variant === row.variant && r.condition === condition)) {
    throw new ApiError(409, 'conflict', '같은 카드·상태 등급의 항목이 이미 있습니다')
  }
  Object.assign(row, { condition, quantity: patch.quantity ?? row.quantity, updatedAt: stamp() })
  return entry(row)
}

export async function deleteCollectionItem(id: number): Promise<void> {
  await enter('mutations')
  if (!rows.some((r) => r.id === id)) throw notFound()
  rows = rows.filter((r) => r.id !== id)
}
