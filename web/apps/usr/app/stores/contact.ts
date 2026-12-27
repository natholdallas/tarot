import { api } from '@sdk/client/usr'
import type { FriendRequestItem, PublicUser, UserDetail, UserSearchItem } from '@sdk/client/usr'

export const useContactStore = defineStore('contact', () => {
  const friends = ref<PublicUser[]>([])
  const friendsTotal = ref(0)
  const friendsLoading = ref(false)
  let friendsPageLoaded = 0

  const incoming = ref<FriendRequestItem[]>([])
  const outgoing = ref<FriendRequestItem[]>([])
  const incomingTotal = ref(0)
  const requestsLoading = ref(false)

  const searchKeyword = ref('')
  const searchResults = ref<UserSearchItem[]>([])
  const searching = ref(false)
  let searchSeq = 0

  const relations = ref<Record<number, string>>({})
  const profiles = ref<Record<number, UserDetail>>({})
  const profileRevision = ref(0)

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

  async function loadAllRequests(direction: 'incoming' | 'outgoing') {
    const all: FriendRequestItem[] = []
    let page = 1
    for (;;) {
      const data = await api.friend.listFriendRequests({ direction, page, size: 100 })
      const chunk = data.content ?? []
      const total = data.total ?? 0
      all.push(...chunk)
      if (!chunk.length || all.length >= total || page >= 10_000) return { all, total }
      page += 1
    }
  }

  async function $loadRequests() {
    requestsLoading.value = true
    try {
      const [incomingResult, outgoingResult] = await Promise.all([
        loadAllRequests('incoming'),
        loadAllRequests('outgoing'),
      ])
      incoming.value = incomingResult.all
      outgoing.value = outgoingResult.all
      incomingTotal.value = incomingResult.total ?? incomingResult.all.length
    } finally {
      requestsLoading.value = false
    }
  }

  async function $refresh() {
    await Promise.all([$loadFriends(true).catch(() => undefined), $loadRequests().catch(() => undefined)])
  }

  async function $search(tarotNo?: string) {
    if (tarotNo !== undefined) searchKeyword.value = tarotNo
    const seq = ++searchSeq
    const kw = searchKeyword.value.trim()
    if (!kw) {
      searchResults.value = []
      searching.value = false
      return
    }
    searching.value = true
    try {
      const data = await api.user.search({ tarotNo: kw }, { meta: { silent: true } })
      if (seq !== searchSeq) return
      searchResults.value = data.content ?? []
      for (const item of searchResults.value) {
        relations.value = { ...relations.value, [item.id]: item.relation }
      }
    } finally {
      if (seq === searchSeq) searching.value = false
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

  async function $sendRequest(target: Pick<PublicUser, 'id' | 'tarotNo'>, message: string) {
    await api.friend.createFriendRequest({ tarotNo: target.tarotNo, message }, { meta: { silent: true } })
    setRelation(target.id, 'outgoing')
    await $loadRequests().catch(() => undefined)
  }

  async function $acceptRequest(id: number) {
    const target = incoming.value.find((r) => r.id === id)
    await api.friend.acceptFriendRequest(id, { meta: { silent: true } })
    if (target) setRelation(target.user.id, 'friend')
    incoming.value = incoming.value.filter((r) => r.id !== id)
    if (target) incomingTotal.value = Math.max(0, incomingTotal.value - 1)
    await $loadFriends(true).catch(() => undefined)
  }

  async function $rejectRequest(id: number) {
    const target = incoming.value.find((r) => r.id === id)
    await api.friend.rejectFriendRequest(id, { meta: { silent: true } })
    if (target) setRelation(target.user.id, 'none')
    incoming.value = incoming.value.filter((r) => r.id !== id)
    if (target) incomingTotal.value = Math.max(0, incomingTotal.value - 1)
  }

  async function $cancelRequest(id: number) {
    const target = outgoing.value.find((r) => r.id === id)
    await api.friend.cancelFriendRequest(id, { meta: { silent: true } })
    if (target) setRelation(target.user.id, 'none')
    outgoing.value = outgoing.value.filter((r) => r.id !== id)
  }

  async function $removeFriend(userId: number) {
    await api.friend.remove(userId, { meta: { silent: true } })
    setRelation(userId, 'none')
    friends.value = friends.value.filter((f) => f.id !== userId)
    friendsTotal.value = Math.max(0, friendsTotal.value - 1)
  }

  function relationOf(userId: number): string {
    return relations.value[userId] ?? 'none'
  }

  function $applyUserProfile(user: PublicUser) {
    friends.value = friends.value.map((item) => (item.id === user.id ? { ...item, ...user } : item))
    incoming.value = incoming.value.map((req) =>
      req.user.id === user.id ? { ...req, user: { ...req.user, ...user } } : req,
    )
    outgoing.value = outgoing.value.map((req) =>
      req.user.id === user.id ? { ...req, user: { ...req.user, ...user } } : req,
    )
    searchResults.value = searchResults.value.map((item) => (item.id === user.id ? { ...item, ...user } : item))
    const profile = profiles.value[user.id]
    if (profile) {
      profiles.value = { ...profiles.value, [user.id]: { ...profile, ...user } }
    }
    profileRevision.value += 1
  }

  function $reset() {
    searchSeq += 1
    friends.value = []
    friendsTotal.value = 0
    friendsPageLoaded = 0
    incoming.value = []
    outgoing.value = []
    incomingTotal.value = 0
    searchKeyword.value = ''
    searchResults.value = []
    relations.value = {}
    profiles.value = {}
    profileRevision.value = 0
  }

  return {
    friends,
    friendsTotal,
    friendsLoading,
    friendsHasMore,
    incoming,
    outgoing,
    incomingTotal,
    requestsLoading,
    searchKeyword,
    searchResults,
    searching,
    relations,
    profiles,
    profileRevision,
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
    $applyUserProfile,
    $reset,
  }
})
