# Roteiro A/B: quanto cada componente custa no contexto fixo

## Por quê
O contexto do 1º turno de uma sessão (prompt do sistema, schemas de ferramentas, skills, MCPs, memória) é relido a
cada turno, e por isso pode ser uma parcela grande de todo o contexto processado (`tl context` mostra a sua).
Este teste isola **quanto pesa cada componente** (MCPs, integração com Chrome, skills, config do usuário/plugins,
ferramentas nativas), um por vez.

## Como funciona
`scripts/ab-context.ps1` roda `claude -p` com um prompt trivial ("responda: ok") uma vez por variante, em uma pasta
neutra (sem CLAUDE.md nem `.mcp.json`), e lê o uso real da API (`input + cache_creation + cache_read`) do JSON de saída.
Como é um único turno sem ferramentas, o número **é** o contexto fixo daquela configuração.

| Variante | Flag(s) | Responde a |
|---|---|---|
| `baseline` | (nenhuma) | seu ambiente normal |
| `sem-mcp` | `--strict-mcp-config` | peso dos MCPs (veja a limitação sobre `-p` abaixo) |
| `sem-chrome` | `--no-chrome` | peso da integração com o Chrome (idem) |
| `sem-skills` | `--disable-slash-commands` | peso das descrições de skills |
| `sem-config-usuario` | `--setting-sources project,local` | peso do que vem do `~/.claude/settings.json` (plugins, hooks, env) |
| `sem-ferramentas` | `--tools ""` | peso dos schemas das ferramentas nativas (e da ferramenta `Skill`) |
| `minimo` | as quatro primeiras combinadas | o que sobra sem nada opcional |
| `piso-sistema` | `minimo` + `--tools ""` | custo irredutível do prompt do sistema |

As repetições são intercaladas (rodada 1 de todas as variantes, depois a rodada 2…) e o resultado é a **mediana**.

## Passo a passo
```powershell
cd <pasta-do-repositório>
.\scripts\ab-context.ps1 -DryRun                          # 1. confira os comandos (não gasta nada)
.\scripts\ab-context.ps1 -Only baseline,sem-skills -Reps 1   # 2. teste curto (2 chamadas)
.\scripts\ab-context.ps1                                  # 3. rodada completa (8 variantes × 2 repetições = 16 chamadas)
.\scripts\ab-context.ps1 -Cwd <pasta-de-um-projeto>       # 4. opcional: peso de um projeto real
```
Precisa de PowerShell 7 (`pwsh`). O script pede confirmação antes de gastar tokens (`-Yes` pula).

**Custo:** cada chamada processa o contexto fixo inteiro (dezenas de milhares de tokens). Como cada variante tem um
prefixo diferente, a primeira chamada de cada uma escreve cache e a segunda lê. O JSON de cada chamada traz
`total_cost_usd`, que fica salvo no resultado.

## Lendo o resultado
O script imprime, por variante: tokens, Δ vs baseline, Δ% e **Δ × turnos por sessão** (use `-TurnsPerSession` com o
valor das suas sessões; `tl audit` mostra os turnos medidos). Os resultados completos ficam em
`~/.tokenlean/ab-context-<data>.json`.

Regras de decisão sugeridas:

- **`sem-skills` com Δ relevante:** desligue as skills que você não usa (as sincronizadas da conta se desligam nas
  configurações da conta, não por arquivo local).
- **`sem-config-usuario`:** inclui plugins (ex.: LSP); habilite-os só nos projetos que precisam.
- **`sem-ferramentas` e `piso-sistema`:** não são para cortar; mostram o que é irredutível e, por subtração, o que
  você ainda controla.
- **MCPs e Chrome:** meça no modo interativo (próxima seção).
- **Economia projetada** ≈ Δ × turnos por sessão × sessões por mês. Compare com o total de tokens-turno de
  `tl context`.

Os Δ **não são perfeitamente aditivos** (`minimo` pode diferir da soma), por isso há a variante combinada.
Diferenças menores que o ruído impresso pelo script não são significativas.

## O que o modo `-p` não mede
Na versão testada (Claude Code 2.1.x), `claude -p` **não carrega servidores MCP**: o evento `init` do
`--output-format stream-json --verbose` traz `mcp_servers` vazio. Logo `sem-mcp` e `sem-chrome` não mudam nada em `-p`,
e o baseline `-p` costuma ficar **abaixo** do 1º turno das sessões interativas (o script avisa quando a diferença passa
de 30%). Não conclua nada sobre MCPs a partir de `-p`.

### Medindo MCPs e Chrome no modo interativo (manual)
Cada sessão é curta: abra, envie `ok`, saia com `/exit`. Depois rode `tl context --project` na mesma pasta
(o 1º turno aparece nos transcripts):

```powershell
claude                                                            # A: normal
claude --strict-mcp-config --no-chrome                            # B: sem MCP e sem Chrome
claude --strict-mcp-config --no-chrome --disable-slash-commands   # C: B + sem skills
```
A − B é o peso de MCPs + Chrome; B − C, o das skills no modo interativo.

## Limitações
- `-p` pode diferir do modo interativo (ver acima).
- `--strict-mcp-config` talvez não afete conectores vinculados à conta; o próprio resultado mostra se afetou.
- A pasta neutra não tem CLAUDE.md nem `.mcp.json`; use `-Cwd` para medir um projeto específico.
- Chamadas em que o modelo usou ferramenta (`num_turns > 1`) ou deram erro são descartadas.
- Resultados valem para o modelo padrão e a versão do Claude Code usados (`claude --version`); refaça após atualizar.

## Registre os seus resultados (não versionados)
Copie para um arquivo seu, fora do repositório:

| Variante | Tokens no 1º turno | Δ vs baseline |
|---|---:|---:|
| baseline | | – |
| sem-mcp | | |
| sem-chrome | | |
| sem-skills | | |
| sem-config-usuario | | |
| sem-ferramentas | | |
| minimo | | |
| piso-sistema | | |
