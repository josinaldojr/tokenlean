<template>
  <div class="app">{{ msg }}</div>
</template>

<script setup lang="ts">
import { ref } from 'vue'

const msg = ref('hi')

function greet(name: string): string {
  return `hello {${name}}`
}

const double = (n: number) => n * 2
</script>

<style scoped>
.app { color: red; }
</style>
