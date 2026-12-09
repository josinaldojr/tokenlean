# tokenlean (`tl`)

[![CI](https://github.com/josinaldojr/tokenlean/actions/workflows/ci.yml/badge.svg)](https://github.com/josinaldojr/tokenlean/actions/workflows/ci.yml)

CLI em Go para reduzir os tokens que um agente de código (pensado para o Claude Code) gasta: comprime a saída de
comandos, lê arquivos por trecho em vez de inteiros e mede o consumo real a partir dos transcripts.

## Uso rápido
```
tl run -- go test ./...                  # saída compacta (só falhas + resumo)
tl outline caminho/arquivo.go            # mapa de símbolos com faixa de linhas
tl read caminho/arquivo.go --symbol Foo  # só o trecho de Foo
tl audit --last 3                        # uso real e economia possível nas últimas sessões
tl doctor                                # a instalação está saudável?
```

## Recursos

| Recurso | O que faz |
|---|---|
| Compressão | Remove ANSI/duplicatas, limita linhas, reduz testes a falhas + resumo, reescreve `git status`→`-sb`, `git log`→`--oneline -n 20` |
| tsc/eslint/docker | `tsc` ganha `--pretty false` e erros agrupados por arquivo (máx 6/arquivo, 40 total, top códigos); eslint idem (warnings só contados se há erros); `docker build` sem logs de steps, `pull/push` sem barras de progresso, `logs` só o final. Detecção também por conteúdo, então `npm run build/lint` funciona |
| Outline sob demanda | `tl outline arq` lista símbolos com faixa de linhas (Go via AST; heurística para TS/JS/Vue/Svelte, Python, Rust, Java, C#, Kotlin, Scala, Groovy/Gradle, Dart, Swift, Objective-C, PHP, Ruby, Lua, Elixir, Julia, Perl, Haskell, Zig, R, Solidity, C/C++, Shell, PowerShell, SQL, CSS/SCSS/Less, Protobuf, GraphQL, Terraform, Dockerfile, Makefile, YAML/TOML/JSON e Markdown); `tl read arq --symbol Nome` ou `--lines a-b` devolve só o trecho; arquivo grande sem flags vira outline + dica |
| Dedup | Mesma saída em menos de 10 min vira uma linha (`--fresh` força) |
| Tee | Se truncou, salva a saída completa em `~/.tokenlean/tee/` e informa o caminho |
| Métricas | `tl stats` (tokens estimados = bytes/4) |
| Hook de Bash | `tl hook` reescreve comandos simples do Bash para `tl run --` |
| Guarda de Read | Hook `PreToolUse` em `Read`: arquivo grande (mais de 250 linhas, `TL_READ_MAX_LINES`) lido inteiro é negado uma vez e a própria negação traz o outline. Read com `offset`/`limit` passa (necessário antes de Edit); repetir o mesmo Read em 10 min também passa. `TL_NO_READ_GUARD=1` desliga |
| Audit | `tl audit [--last N\|--all\|--everything]` lê os transcripts do Claude Code (`~/.claude/projects`), soma o uso real da API e simula a economia do `tl` sobre as saídas reais de ferramentas |
| Contexto fixo | `tl context [--project]` mede o contexto real do 1º turno de cada sessão, quanto % de tudo que o modelo processou ele representa, inventaria CLAUDE.md/regras/skills/agentes/memória/MCP/plugins e cruza com o uso (skills nunca invocadas), com sugestões em tokens-turno |
| Antes x depois | `tl snapshot` salva um ponto de referência; `tl compare [--since data\|foto]` divide os transcripts pela hora de início das sessões e compara métricas por turno + o que o próprio `tl` mediu desde o corte |
| Doctor | `tl doctor` verifica PATH, versão instalada x código, hooks, skill, uso registrado e se o bloqueio de Read já disparou em sessões reais |
| Teste A/B | `scripts/ab-context.ps1` roda `claude -p` com cada componente desligado (MCP, Chrome, skills, config do usuário, ferramentas) e mede o 1º turno real; roteiro em [`docs/AB-TEST.md`](docs/AB-TEST.md) |

## Instalar

**Windows (recomendado)**, com Go instalado:

    git clone https://github.com/josinaldojr/tokenlean.git
    cd tokenlean
    .\install.ps1

O instalador roda os testes, compila, copia `tl.exe` para `~\.local\bin` (precisa estar no PATH), copia a skill para
`~\.claude\skills\tokenlean` e registra os hooks `Bash` e `Read` em `~\.claude\settings.json` (com backup, sem tocar
no resto). Rode de novo após qualquer mudança. `.\install.ps1 -Uninstall` desfaz. Abra uma sessão nova do Claude Code
depois de instalar e confira com `tl doctor`.

**Só o binário:**

    go install github.com/josinaldojr/tokenlean/cmd/tl@latest

Skill e hooks, nesse caso, são manuais: copie `skill/tokenlean` para `~/.claude/skills/` e mescle
`hooks/settings.example.json` em `~/.claude/settings.json`.

## Backend AST opcional (protótipo)

Por padrão o outline é heurístico fora do Go. Compilando com a tag `treesitter`, Java, C#, TypeScript/TSX e Python passam a usar gramáticas [tree-sitter](https://tree-sitter.github.io/) por meio do runtime em Go puro [`gotreesitter`](https://github.com/odvcencio/gotreesitter), sem cgo e sem compilador C:

```bash
go build -tags treesitter -o tl ./cmd/tl     # compila para qualquer GOOS/GOARCH
TL_OUTLINE=heuristic tl outline Arquivo.java  # força o motor heurístico mesmo com a tag
```

Nas fixtures, o AST produz as mesmas faixas de linhas da heurística e corrige o que ela erra: métodos de Java sem modificador, membros de interface em TypeScript e a faixa de funções aninhadas em Python. Em contrapartida o binário passa de ~5 MB para ~20 MB (as gramáticas vão embutidas). Linguagens fora dessa lista continuam heurísticas. Os testes do AST rodam com `go test -tags treesitter ./internal/outline` (goldens `*.ast.golden`, código quebrado e CRLF).

## Testes e benchmark

A suíte tem vários níveis, todos determinísticos (sem relógio nem aleatoriedade sem semente):

| Nível | O que cobre |
| --- | --- |
| Unitário | filtros, outline, auditoria, store, doctor |
| Golden | `internal/outline/testdata/`: ~40 arquivos realistas (chaves em strings/comentários, assinaturas em várias linhas, anotações, genéricos, classes aninhadas) com o outline esperado em `*.golden`; regenere com `UPDATE_GOLDEN=1 go test ./internal/outline` e revise o diff |
| Propriedades e fuzz | `FuzzParse` e fixtures mutiladas/embaralhadas: nunca dá pânico, faixas válidas, ordem estável, CRLF equivale a LF; filtros nunca expandem a saída e a ordem de relatórios com empates não varia |
| E2E | `cmd/tl/e2e_test.go` compila o binário e o roda com `HOME` isolado: código de saída, `--raw`, dedup, outline/read, hooks de Bash e Read, `stats` |
| Benchmark | `tl bench`: 15 cenários sintéticos (go test, pytest, cargo, tsc, eslint, docker, git diff, logs, leitura por símbolo) medem tokens cru × lean **e a retenção** das informações críticas (nomes de testes que falharam, mensagens, códigos de erro, caminhos). Falha se perder qualquer uma ou ficar abaixo do ganho mínimo |

```text
$ tl bench
...
TOTAL      36205     4416   87.8%   68/68   15/15 scenarios ok
```

O benchmark mede compressão e retenção em cenários reproduzíveis; o consumo de uma sessão real continua sendo medido por `tl audit` e `tl compare`.

Os testes rodam em Linux e Windows a cada push (CI). O uso diário foi validado no Windows; o `install.ps1` é só para Windows.

## Privacidade
Tudo roda localmente e nada é enviado para fora. `tl audit`, `tl context` e `tl compare` leem os transcripts do Claude
Code em `~/.claude/projects`; métricas, fotos e saídas completas ficam em `~/.tokenlean`. A saída desses comandos
mostra nomes de comandos e de projetos: revise antes de colar em issues públicas.

## Limitações
- Tokens são estimados (bytes/4); só os totais da API nos transcripts são exatos.
- Os hooks seguem o formato do Claude Code testado (2.1.x). Um Bash reescrito pelo hook pode aparecer no transcript
  como o comando original, então `% via tl` em `tl audit` pode subestimar o uso; `tl stats` mostra o que o `tl` mediu.
- Fora do Go, o outline é heurístico (regex, indentação e contagem de chaves): declarações geradas por macros, assinaturas muito atípicas e métodos definidos fora da classe (C++ `A::f`) podem não aparecer. Nada disso quebra a leitura: `tl read --lines` sempre funciona.

## Licença
[MIT](LICENSE)
