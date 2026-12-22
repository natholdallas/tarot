import { api } from '@sdk/client/usr'
import type { FriendRequestItem, PublicUser, UserDetail, UserSearchItem } from '@sdk/client/usr'

export const useContactStore = defineStore('contact', () => {
  const friends = ref<PublicUser[]>([])
  const friendsTotal = ref(0)
  const friendsLoading = ref(false)
  let friendsPageLoaded = 0

  const incoming = ref<FriendRequestItem[]>([])
  const outgoing = ref<FriendRequestItem[]>([])
  const requestsLoading = ref(false)

  const searchKeyword = ref('')
  const searchResults = ref<UserSearchItem[]>([])
  const searching = ref(false)

  const relations = ref<Record<number, string>>({})
  const profiles = ref<Record<number, UserDetail>>({})

  const friendsHasMore = computed(() => friends.value.length < friendsTotal.value)

  async function $loadFriends(reset = false) {
    if (friendsLoading.value) return
    if (reset) {
      friendsPageLoaded = 0
      friends.value = []
      friendsTotal.value = 0
    }
    friendsLoading.value = true
    try {
      const next = friendsPageLoaded + 1
      const data = await api.friend.list({ page: next, size: 20 })
      friendsPageLoaded = next
      friendsTotal.value = data.total
      const incomingList = data.content ?? []
      if (next === 1) {
        friends.value = [...incomingList]
      } else {
        const seen = new Set(friends.value.map((f) => f.id))
        friends.value.push(...incomingList.filter((f) => !seen.has(f.id)))
      }
    } finally {
      friendsLoading.value = false
    }
  }

  async function $loadRequests() {
    requestsLoading.value = true
    try {
      const [incomingPage, outgoingPage] = await Promise.all([
        api.friend.listFriendRequests({ direction: 'incoming', page: 1, size: 50 }),
        api.friend.listFriendRequests({ direction: 'outgoing', page: 1, size: 50 }),
      ])
      incoming.value = incomingPage.content ?? []
      outgoing.value = outgoingPage.content ?? []
    } finally {
      requestsLoading.value = false
    }
  }

  async function $refresh() {
    await Promise.all([$loadFriends(true).catch(() => undefined), $loadRequests().catch(() => undefined)])
  }

  async function $search(keyword?: string) {
    if (keyword !== undefined) searchKeyword.value = keyword
    const kw = searchKeyword.value.trim()
    if (!kw) {
      searchResults.value = []
      return
    }
    searching.value = true
    try {
      const data = await api.user.search({ keyword: kw })
      searchResults.value = data.content ?? []
      for (const item of searchResults.value) {
        relations.value = { ...relations.value, [item.id]: item.relation }
      }
    } finally {
      searching.value = false
    }
  }

  async function $loadProfile(userId: number, force = false): Promise<UserDetail> {
    if (!force && profiles.value[userId]) return profiles.value[userId]!
    const detail = await api.user.findUserDetail(userId)
    profiles.value = { ...profiles.value, [userId]: detail }
    relations.value = { ...relations.value, [userId]: detail.relation }
    return detail
  }

  function setRelation(userId: number, relation: string) {
    relations.value = { ...relations.value, [userId]: relation }
    const profile = profiles.value[userId]
    if (profile) {
      profiles.value = { ...profiles.value, [userId]: { ...profile, relation } }
    }
  }

  async function $sendRequest(userId: number, message: string) {
    await api.friend.createFriendRequest({ userId, message })
    setRelation(userId, 'outgoing')
    await $loadRequests().catch(() => undefined)
  }

  async function $acceptRequest(id: number) {
    const target = incoming.value.find((r) => r.id === id)
    await api.friend.acceptFriendRequest(id)
    if (target) setRelation(target.user.id, 'friend')
    incoming.value = incoming.value.filter((r) => r.id !== id)
    await $loadFriends(true).catch(() => undefined)
  }

  async function $rejectRequest(id: number) {
    const target = incoming.value.find((r) => r.id === id)
    await api.friend.rejectFriendRequest(id)
    if (target) setRelation(target.user.id, 'none')
    incoming.value = incoming.value.filter((r) => r.id !== id)
  }

  async function $cancelRequest(id: number) {
    const target = outgoing.value.find((r) => r.id === id)
    await api.friend.cancelFriendRequest(id)
    if (target) setRelation(target.user.id, 'none')
    outgoing.value = outgoing.value.filter((r) => r.id !== id)
  }

  async function $removeFriend(userId: number) {
    await api.friend.remove(userId)
    setRelation(userId, 'none')
    friends.value = friends.value.filter((f) => f.id !== userId)
    friendsTotal.value = Math.max(0, friendsTotal.value - 1)
  }

  function relationOf(userId: number): string {
    return relations.value[userId] ?? 'none'
  }

  function $reset() {
    friends.value = []
    friendsTotal.value = 0
    friendsPageLoaded = 0
    incoming.value = []
    outgoing.value = []
    searchKeyword.value = ''
    searchResults.value = []
    relations.value = {}
    profiles.value = {}
  }

  return {
    friends,
    friendsTotal,
    friendsLoading,
    friendsHasMore,
    incoming,
    outgoing,
    requestsLoading,
    searchKeyword,
    searchResults,
    searching,
    relations,
    profiles,
    $loadFriends,
    $loadRequests,
    $refresh,
    $search,
    $loadProfile,
    $sendRequest,
    $acceptRequest,
    $rejectRequest,
    $cancelRequest,
    $removeFriend,
    relationOf,
    $reset,
  }
})
