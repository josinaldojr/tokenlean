<script>
  let n = 0;

  function inc() {
    n += 1;
  }
</script>

<button on:click={inc}>{n}</button>

<style>
  button { color: blue; }
</style>
