// 내 컬렉션 상태. 목록은 현재 쪽 하나, 요약은 기간별로 보관한다.
// 바꾸면(추가·수정·삭제) 보관한 값을 무효로 하고 version 을 올린다. 화면은 version 을 보고 다시 부른다.
import { defineStore } from 'pinia'
import { ref } from 'vue'

import { ApiError, errorMessage, isAbortError } from '@/api/client'
import * as api from '@/api/collection'
import type {
  CollectionEntry,
  CollectionItem,
  CollectionPatch,
  CollectionSummary,
  NewCollectionItem,
  Page,
  Period,
} from '@/api/types'

export const COLLECTION_PAGE_SIZE = 24

/** 서버가 컬렉션을 제공하는지. off 는 DEMO_USER 가 꺼진 서버(404)이다. */
export type Availability = 'unknown' | 'on' | 'off'

export const useCollectionStore = defineStore('collection', () => {
  const availability = ref<Availability>('unknown')
  const list = ref<Page<CollectionItem> | null>(null)
  const listLoading = ref(false)
  const listError = ref<string | null>(null)
  const summaries = ref<Partial<Record<Period, CollectionSummary>>>({})
  const summaryLoading = ref(false)
  const summaryError = ref<string | null>(null)
  const version = ref(0)
  /** 진행 중인 변경 요청의 키 */
  const busy = ref<Record<string, boolean>>({})

  let probed = false
  let listController: AbortController | null = null
  let summaryController: AbortController | null = null

  /** 조회 결과로 제공 여부를 정한다. 404 만 off 이고, 그 밖의 오류는 화면에서 보이도록 on 으로 둔다. */
  function noteFailure(e: unknown) {
    if (e instanceof ApiError && e.status === 404) availability.value = 'off'
    else if (availability.value === 'unknown') availability.value = 'on'
  }

  /** 앱을 열 때 한 번, 컬렉션을 쓸 수 있는 서버인지 확인한다. */
  async function probe() {
    if (probed || availability.value !== 'unknown') return
    probed = true
    try {
      await api.listCollection({ page: 1, size: 1 })
      availability.value = 'on'
    } catch (e) {
      noteFailure(e)
    }
  }

  /** 목록 한 쪽을 부른다. 이전 요청은 취소하고, 늦게 온 응답은 버린다. */
  async function loadList(page: number) {
    listController?.abort()
    const c = (listController = new AbortController())
    listLoading.value = true
    listError.value = null
    try {
      const res = await api.listCollection({ page, size: COLLECTION_PAGE_SIZE }, c.signal)
      if (listController !== c) return
      list.value = res
      availability.value = 'on'
    } catch (e) {
      if (isAbortError(e) || listController !== c) return
      noteFailure(e)
      list.value = null
      listError.value = errorMessage(e)
    } finally {
      if (listController === c) listLoading.value = false
    }
  }

  /** 기간 요약을 부른다. 보관한 값이 있으면 건너뛴다. */
  async function loadSummary(period: Period) {
    summaryController?.abort()
    summaryController = null
    summaryLoading.value = false
    summaryError.value = null
    if (summaries.value[period]) return
    const c = (summaryController = new AbortController())
    summaryLoading.value = true
    try {
      const res = await api.getCollectionSummary(period, c.signal)
      if (summaryController === c) summaries.value[period] = res
    } catch (e) {
      if (isAbortError(e) || summaryController !== c) return
      noteFailure(e)
      summaryError.value = errorMessage(e)
    } finally {
      if (summaryController === c) summaryLoading.value = false
    }
  }

  /** 보관한 값을 무효로 한다. 바꾸기 전에 보낸 조회의 응답도 버린다. 목록은 다시 받을 때까지 남긴다. */
  function invalidate() {
    listController?.abort()
    listController = null
    listLoading.value = false
    summaryController?.abort()
    summaryController = null
    summaryLoading.value = false
    summaries.value = {}
    version.value++
  }

  /** 같은 대상의 변경 요청이 진행 중이면 보내지 않고 null 을 준다. 오류는 그대로 던진다. */
  async function mutate<T>(key: string, send: () => Promise<T>): Promise<T | null> {
    if (busy.value[key]) return null
    busy.value[key] = true
    try {
      const res = await send()
      invalidate()
      return res
    } finally {
      delete busy.value[key]
    }
  }

  const addKey = (cardId: number) => `add:${cardId}`
  const itemKey = (id: number) => `item:${id}`

  function add(item: NewCollectionItem): Promise<{ entry: CollectionEntry; merged: boolean } | null> {
    return mutate(addKey(item.cardId), () => api.addToCollection(item))
  }

  function update(id: number, patch: CollectionPatch): Promise<CollectionEntry | null> {
    return mutate(itemKey(id), () => api.updateCollectionItem(id, patch))
  }

  function remove(id: number): Promise<true | null> {
    return mutate(itemKey(id), async () => {
      await api.deleteCollectionItem(id)
      return true as const
    })
  }

  return {
    availability,
    list,
    listLoading,
    listError,
    summaries,
    summaryLoading,
    summaryError,
    version,
    busy,
    addKey,
    itemKey,
    probe,
    loadList,
    loadSummary,
    invalidate,
    add,
    update,
    remove,
  }
})
