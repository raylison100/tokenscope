---
description: Resume o gasto de tokens e diz onde agir
argument-hint: "[dias, padrão 30]"
allowed-tools: mcp__plugin_tokenscope_tokenscope__usage_summary, mcp__plugin_tokenscope_tokenscope__where_to_act, mcp__plugin_tokenscope_tokenscope__top_spenders, mcp__plugin_tokenscope_tokenscope__session_detail
---

Analise o consumo de tokens do Claude Code com as ferramentas do MCP tokenscope.

Período: $ARGUMENTS dias (se vazio, 30).

1. Chame `usage_summary` e `where_to_act` com esse período.
2. Se um ponto citar sessões ou ferramentas específicas, use `top_spenders` ou `session_detail` para trazer o exemplo concreto.
3. Responda em português, curto:
   - o total do período e quanto foi hoje;
   - os três pontos que mais pesam, cada um com o valor e o que mudar no dia a dia;
   - uma única recomendação para começar.

Os valores são o preço de tabela da API; em plano de assinatura, é o equivalente, não o que foi cobrado.
