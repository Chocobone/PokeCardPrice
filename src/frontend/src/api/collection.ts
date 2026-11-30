// 내 컬렉션 API (#10). 목업 전환은 cards.ts 와 같다.
import { apiGet, apiSend } from './client'
import type {
  CollectionEntry,
  CollectionItem,
  CollectionParams,
  CollectionPatch,
  CollectionSummary,
  NewCollectionItem,
  Page,
  Period,
} from './types'

// 다른 모듈의 상수를 가져오면 운영 빌드에서 목업 코드가 빠지지 않으므로 여기서 직접 정한다.
const USE_MOCK = import.meta.env.VITE_API_MOCK === 'true'

export async function listCollection(params: CollectionParams, signal?: AbortSignal): Promise<Page<CollectionItem>> {
  if (USE_MOCK) {
    const mock = await import('./mock/collection')
    return mock.listCollection(params, signal)
  }
  return apiGet<Page<CollectionItem>>('/me/collection', { params: { page: params.page, size: params.size }, signal })
}

export async function getCollectionSummary(period: Period, signal?: AbortSignal): Promise<CollectionSummary> {
  if (USE_MOCK) {
    const mock = await import('./mock/collection')
    return mock.getCollectionSummary(period, signal)
  }
  return apiGet<CollectionSummary>('/me/collection/summary', { params: { period }, signal })
}

/** 추가한다. 같은 변형·상태가 있으면 수량이 합산되고 merged 가 true 이다. */
export async function addToCollection(item: NewCollectionItem): Promise<{ entry: CollectionEntry; merged: boolean }> {
  if (USE_MOCK) {
    const mock = await import('./mock/collection')
    return mock.addToCollection(item)
  }
  const { status, data } = await apiSend<CollectionEntry>('POST', '/me/collection', item)
  return { entry: data, merged: status !== 201 }
}

export async function updateCollectionItem(id: number, patch: CollectionPatch): Promise<CollectionEntry> {
  if (USE_MOCK) {
    const mock = await import('./mock/collection')
    return mock.updateCollectionItem(id, patch)
  }
  return (await apiSend<CollectionEntry>('PATCH', `/me/collection/${id}`, patch)).data
}

export async function deleteCollectionItem(id: number): Promise<void> {
  if (USE_MOCK) {
    const mock = await import('./mock/collection')
    return mock.deleteCollectionItem(id)
  }
  await apiSend<undefined>('DELETE', `/me/collection/${id}`)
}
