<script setup lang="ts">
withDefaults(
  defineProps<{
    label?: string
    autocomplete?: string
    rules?: Array<(value: string) => true | string>
  }>(),
  { autocomplete: 'current-password', label: '', rules: () => [] },
)

const model = defineModel<string>({ default: '' })
const show = ref(false)
</script>

<template>
  <VTextField
    v-model="model"
    :type="show ? 'text' : 'password'"
    :label="label"
    :autocomplete="autocomplete"
    :clearable="false"
    maxlength="72"
    :rules="rules"
    :append-inner-icon="show ? 'mdi-eye-off' : 'mdi-eye'"
    hide-details="auto"
    @click:append-inner="show = !show"
  />
</template>
