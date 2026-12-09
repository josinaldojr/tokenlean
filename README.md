# tokenlean (`tl`)

CLI em Go que fica entre o agente e o shell para gastar menos tokens.

| Recurso | O que faz |
|---|---|
| Compressão | Remove ANSI/duplicatas, limita linhas, reduz testes a falhas + resumo, reescreve `git status`→`-sb`, `git log`→`--oneline -n 20` |
| tsc/eslint/docker | `tsc` ganha `--pretty false` e erros agrupados por arquivo (máx 6/arquivo, 40 total, top códigos); eslint idem (warnings só contados se há erros); `docker build` sem logs de steps, `pull/push` sem barras de progresso, `logs` só o final. Detecção também por conteúdo, então `npm run build/lint` funciona |
| Outline sob demanda | `tl outline arq` lista símbolos com faixa de linhas (Go via AST; TS/JS, Python, Rust, Java, C#, Kotlin, PHP, Ruby, C/C++, Swift, Shell, PowerShell, SQL, YAML/TOML/JSON, Markdown via heurística); `tl read arq --symbol Nome` ou `--lines a-b` devolve só o trecho; arquivo grande sem flags vira outline + dica |
| Audit | `tl audit [--last N|--all|--everything]` lê os transcripts do Claude Code (`~/.claude/projects`), soma o uso real da API e simula a economia do `tl` sobre as saídas reais de ferramentas |
| Guarda de Read | Hook `PreToolUse` em `Read`: arquivo grande (> 250 linhas, `TL_READ_MAX_LINES`) lido inteiro é negado uma vez e a própria negação traz o outline. Read com `offset`/`limit` passa (necessário antes de Edit); repetir o mesmo Read em 10 min também passa. `TL_NO_READ_GUARD=1` desliga |
| Contexto fixo | `tl context [--project]` mede o contexto real do 1º turno de cada sessão (transcripts), quanto % de tudo que o modelo processou ele representa, inventaria CLAUDE.md/regras/skills/agentes/memória/MCP/plugins e cruza com o uso (skills nunca invocadas), com sugestões em tokens-turno |
| Teste A/B | `scripts/ab-context.ps1` roda `claude -p` com cada componente desligado (MCP, Chrome, skills, config do usuário, ferramentas) e mede o 1º turno real; roteiro em `docs/AB-TEST.md` |
| Antes x depois | `tl snapshot` salva um ponto de referência; `tl compare [--since data|foto]` divide os transcripts pela hora de início das sessões e compara métricas por turno (contexto, resultados de ferramentas, Read, % via tl, contexto fixo) + o que o próprio tl mediu desde o corte |
| Dedup | Mesma saída em < 10 min vira uma linha (`--fresh` força) |
| Tee | Se truncou, salva a saída completa em `~/.tokenlean/tee/` e informa o caminho |
| Métricas | `tl stats` (tokens estimados = bytes/4) |
| Hook | `tl hook` reescreve comandos simples do Bash para `tl run --` |

## Instalar
    go build -o tl.exe .      # coloque no PATH
    # ou, sem clonar: go install github.com/josinaldojr/tokenlean@latest   (gera "tokenlean.exe"; renomeie para tl.exe)
    # skill: copie skill/tokenlean para ~/.claude/skills/
    # hook: mescle hooks/settings.example.json em ~/.claude/settings.json

## Próximos passos
Mais linguagens no outline (Java, C#), medição real de tokens por sessão, filtros para dotnet build e pip/npm install.

## Licença

[MIT](LICENSE)
