---
name: tokenlean
description: Use when running shell commands during development (git, go/npm/pytest/cargo tests, builds). Routes them through `tl run` so output is compacted, deduplicated and measured, saving context tokens.
---

# tokenlean

Prefix noisy commands with `tl run --`:

- `tl run -- git status` / `git log` / `git diff`
- `tl run -- go test ./...`, `npm test`, `pytest`, `cargo test`
- Any build/lint command with long output

Rules:
1. On failure, read the compact output first. If it says `[tl] saída completa: <path>`, read that file only if the summary is not enough, and only the relevant lines (Grep/offset).
2. If you get `[tl] saída idêntica ...`, nothing changed since the last run: do not re-run to "double check". Use `--fresh` only after you changed code.
3. Use `--raw` only when you need the exact unfiltered output.
4. `tl stats` shows accumulated token savings.
5. Do not wrap commands with pipes/redirects; run them directly.

## Ler arquivos grandes sem gastar contexto

Antes de abrir um arquivo com mais de ~120 linhas:

1. `tl outline <arquivo>` → mapa de símbolos com faixas de linha (Go, TS/JS, Python, Rust, Java, C#, Kotlin, PHP, Ruby, C/C++, Swift, Shell, SQL, YAML, JSON, Markdown).
2. `tl read <arquivo> --symbol Nome` (repetível) ou `--lines 40-90` → só o trecho necessário, com números de linha.
3. `tl read <arquivo>` sem flags já faz o certo: arquivo pequeno vem inteiro, grande vem como outline + dica.
4. `--full` só quando realmente precisar do arquivo todo.

Para editar: leia o trecho com `tl read --symbol`/`--lines` para decidir, e use a ferramenta de edição normalmente. Se ela exigir leitura prévia pelo Read nativo, leia só a faixa com `offset`/`limit`.

Se o hook do Read negar uma leitura ("[tl] ... leitura inteira bloqueada"), a própria mensagem já traz o outline: use-o para escolher `tl read --symbol/--lines` ou um Read com offset/limit. Só repita o Read inteiro se realmente precisar do arquivo todo.
