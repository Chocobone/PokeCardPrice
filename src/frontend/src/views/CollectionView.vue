<script setup lang="ts">
import StateView from '@/components/common/StateView.vue'
import { useCollectionStore } from '@/stores/collection'

// 내 컬렉션 화면 (/collection). 목록·요약은 #14 2단계에서 만든다.
const store = useCollectionStore()
</script>

<template>
  <section>
    <h1>내 컬렉션</h1>
    <StateView
      v-if="store.availability === 'off'"
      kind="empty"
      message="이 서버에서는 컬렉션을 쓸 수 없습니다."
    />
    <StateView
      v-else
      kind="empty"
      message="화면을 준비하고 있습니다."
    />
  </section>
</template>
