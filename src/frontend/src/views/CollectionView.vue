<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'

import CollectionRow from '@/components/collection/CollectionRow.vue'
import CollectionSummary from '@/components/collection/CollectionSummary.vue'
import PageNav from '@/components/common/PageNav.vue'
import StateView from '@/components/common/StateView.vue'
import { useCollectionStore } from '@/stores/collection'
import { SOURCE_ATTRIBUTION, sourceLabel } from '@/utils/format'

// 내 컬렉션 화면 (/collection?page=). 쪽은 URL 이 기준이다.
const MAX_PAGE = 10_000

const route = useRoute()
const router = useRouter()
const store = useCollectionStore()

// 다른 창에서 바꾼 내용이 보이도록, 들어올 때마다 다시 받는다.
store.invalidate()

/** URL 의 쪽. 잘못된 값이면 null. */
const urlPage = computed<number | null>(() => {
  const raw = route.query.page
  if (raw === undefined) return 1
  if (typeof raw !== 'string' || !/^[1-9]\d{0,4}$/.test(raw)) return null
  const n = Number(raw)
  return n > 1 && n <= MAX_PAGE ? n : null
})

/** 쪽만 바꾼 주소. 다른 쿼리는 그대로 둔다. */
function pageLocation(page: number) {
  return { name: 'collection', query: { ...route.query, page: page > 1 ? String(page) : undefined } }
}

watch(
  [urlPage, () => store.version],
  ([page]) => {
    // 화면을 떠나는 중에는 주소가 다른 화면의 것일 수 있다.
    if (route.name !== 'collection') return
    if (page === null) void router.replace(pageLocation(1))
    else void store.loadList(page)
  },
  { immediate: true },
)

const list = computed(() => store.list)
const totalPages = computed(() => (list.value ? Math.max(1, Math.ceil(list.value.total / list.value.size)) : 1))
const empty = computed(() => list.value?.total === 0 && !store.listLoading)
/** 이 쪽에 보일 항목이 있는지 (마지막 쪽을 넘으면 없다) */
const hasItems = computed(() => !!list.value && list.value.items.length > 0)
const sources = computed(() => [...new Set((list.value?.items ?? []).flatMap((i) => i.unitPrice?.source ?? []))])

// 마지막 쪽을 넘으면 마지막 쪽으로 보낸다 (마지막 항목을 지운 경우 포함).
watch(list, (l) => {
  if (l && l.total > 0 && l.page === urlPage.value && l.page > totalPages.value) {
    void router.replace(pageLocation(totalPages.value))
  }
})

// 바꾼 결과 알림. 목록을 다시 받은 뒤, 지워지거나 옮겨져 초점을 잃었으면 그 줄(없으면 제목)로 되돌린다.
const MESSAGE_MS = 5000
const message = ref('')
let messageTimer: ReturnType<typeof setTimeout> | undefined
let focusId: number | null = null

function onChanged(text: string, id: number) {
  message.value = text
  clearTimeout(messageTimer)
  messageTimer = setTimeout(() => (message.value = ''), MESSAGE_MS)
  focusId = id
}

onBeforeUnmount(() => clearTimeout(messageTimer))

watch(
  list,
  (l) => {
    if (!l || focusId === null) return
    const id = focusId
    focusId = null
    if (document.activeElement && document.activeElement !== document.body) return
    const target =
      document.getElementById(`collection-edit-${id}`) ??
      document.getElementById('collection-list-title') ??
      document.getElementById('collection-title')
    target?.focus({ preventScroll: true })
  },
  { flush: 'post' },
)

function goPage(page: number) {
  message.value = ''
  void router.push(pageLocation(page))
}

function retry() {
  if (urlPage.value !== null) void store.loadList(urlPage.value)
}
</script>

<template>
  <section class="collection">
    <h1
      id="collection-title"
      tabindex="-1"
    >
      내 컬렉션
    </h1>
    <StateView
      v-if="store.availability === 'off'"
      kind="empty"
      message="이 서버에서는 컬렉션을 쓸 수 없습니다."
    />
    <template v-else>
      <p class="notice">
        시연용 공용 컬렉션입니다. 접속한 누구나 보고 바꿀 수 있습니다.
      </p>
      <p
        class="message"
        role="status"
        :class="{ shown: message }"
      >
        {{ message }}
      </p>
      <StateView
        v-if="empty"
        kind="empty"
        message="아직 보유 카드가 없습니다."
      >
        <p class="tips">
          카드를 검색해 카드 상세 화면에서 추가할 수 있습니다.
        </p>
        <RouterLink to="/">
          카드 찾기
        </RouterLink>
      </StateView>
      <template v-else>
        <CollectionSummary />
        <StateView
          v-if="store.listError"
          kind="error"
          :message="store.listError"
          retryable
          @retry="retry"
        />
        <div
          v-else-if="list && hasItems"
          :class="{ stale: store.listLoading }"
          :aria-busy="store.listLoading"
        >
          <h2
            id="collection-list-title"
            tabindex="-1"
          >
            보유 카드 <span class="count">{{ list.total.toLocaleString('ko-KR') }}종</span>
          </h2>
          <ul class="rows">
            <CollectionRow
              v-for="item in list.items"
              :key="item.id"
              :item="item"
              @changed="onChanged"
            />
          </ul>
          <PageNav
            :page="list.page"
            :total-pages="totalPages"
            @go="goPage"
          />
          <p
            v-if="sources.length"
            class="attribution muted"
          >
            가격 출처: {{ sources.map((s) => SOURCE_ATTRIBUTION[s] ?? sourceLabel(s)).join(' · ') }}.
            금액은 보유한 변형의 최신가를 원화로 환산한 참고값이며 상태 등급에 따른 할인은 반영하지 않습니다.
          </p>
        </div>
        <StateView
          v-else
          kind="loading"
          message="보유 카드를 불러오는 중…"
        />
      </template>
    </template>
  </section>
</template>

<style scoped>
.collection {
  display: flex;
  flex-direction: column;
  gap: var(--space-5);
}

h1 {
  margin: 0;
}

h2 {
  font-size: var(--font-lg);
}

/* 초점을 되돌리는 제목. 키보드로 누르는 곳이 아니므로 테두리를 그리지 않는다. */
h1:focus,
h2:focus {
  outline: none;
}

/* 스크롤 위치와 관계없이 보이도록 화면 아래에 띄운다. */
.message {
  /* 비어 있을 때도 여백(gap)을 차지하지 않게 흐름에서 뺀다. */
  position: fixed;
  margin: 0;
}

.message.shown {
  left: 50%;
  bottom: var(--space-4);
  z-index: 6;
  width: max-content;
  max-width: calc(100vw - 2 * var(--gutter));
  transform: translateX(-50%);
  padding: var(--space-2) var(--space-4);
  border: 1px solid var(--color-border);
  border-radius: var(--radius-sm);
  background: var(--color-surface);
  box-shadow: var(--shadow-sm);
  overflow-wrap: anywhere;
}

.notice {
  margin: 0;
  padding: var(--space-2) var(--space-3);
  border: 1px solid var(--color-border);
  border-radius: var(--radius-sm);
  background: var(--color-surface-muted);
  font-size: var(--font-sm);
}

.count {
  margin-left: var(--space-1);
  font-size: var(--font-md);
  font-weight: 400;
  color: var(--color-text-muted);
}

.rows {
  margin: 0;
  padding: 0;
  list-style: none;
  border: 1px solid var(--color-border);
  border-radius: var(--radius-md);
  background: var(--color-surface);
}

.tips {
  font-size: var(--font-sm);
}

.attribution {
  margin: var(--space-4) 0 0;
  font-size: var(--font-sm);
}

/* 쪽을 바꾸거나 다시 받는 동안 이전 결과를 흐리게 보여 준다 */
.stale {
  opacity: 0.55;
  transition: opacity 0.15s;
}
</style>
