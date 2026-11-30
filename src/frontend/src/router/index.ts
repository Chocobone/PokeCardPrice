import { createRouter, createWebHistory, type RouteRecordRaw } from 'vue-router'

import HomeView from '@/views/HomeView.vue'

declare module 'vue-router' {
  interface RouteMeta {
    /** 브라우저 탭 제목. 없으면 서비스 이름만 쓴다. */
    title?: string
  }
}

export const SITE_NAME = 'Card-Market'

const routes: RouteRecordRaw[] = [
  { path: '/', name: 'home', component: HomeView },
  {
    path: '/search',
    name: 'search',
    component: () => import('@/views/SearchView.vue'),
    meta: { title: '검색' },
  },
  {
    // 카드 상세 (#13). 탭 제목은 카드를 받은 뒤 화면이 카드 이름으로 바꾼다.
    path: '/cards/:id',
    name: 'card',
    component: () => import('@/views/CardDetailView.vue'),
    meta: { title: '카드 상세' },
  },
  {
    path: '/collection',
    name: 'collection',
    component: () => import('@/views/CollectionView.vue'),
    meta: { title: '내 컬렉션' },
  },
  {
    path: '/:pathMatch(.*)*',
    name: 'not-found',
    component: () => import('@/views/NotFoundView.vue'),
    meta: { title: '페이지를 찾을 수 없습니다' },
  },
]

const router = createRouter({
  // 배포 시 서버가 모든 경로에 index.html 을 돌려줘야 한다 (#16).
  history: createWebHistory(import.meta.env.BASE_URL),
  routes,
  scrollBehavior(_to, _from, saved) {
    return saved ?? { top: 0 }
  },
})

router.afterEach((to) => {
  document.title = to.meta.title ? `${to.meta.title} · ${SITE_NAME}` : SITE_NAME
})

export default router
