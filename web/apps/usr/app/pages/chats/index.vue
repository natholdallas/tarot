<script setup lang="ts">
definePageMeta({
  name: 'chats',
})
</script>

<template>
  <div class="flex h-full min-h-0">
    <div class="flex h-full min-h-0 w-full flex-col border-r md:w-[360px] md:shrink-0">
      <ConversationList />
    </div>
    <div class="hidden min-h-0 flex-1 flex-col items-center justify-center gap-3 p-8 text-center md:flex">
      <div class="grid size-14 place-items-center rounded-2xl bg-primary/10 font-heading text-2xl text-primary">
        {{ ($t('app.name') || 'Tarot').slice(0, 1).toUpperCase() }}
      </div>
      <div class="space-y-1">
        <h2 class="font-heading text-xl font-semibold">{{ $t('chats.empty.title') }}</h2>
        <p class="max-w-xs text-sm text-muted-foreground">{{ $t('chats.empty.desc') }}</p>
      </div>
      <UiButton variant="outline" @click="navigateTo({ name: 'contacts' })">
        {{ $t('chats.empty.action') }}
      </UiButton>
    </div>
  </div>
</template>
