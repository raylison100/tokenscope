---
description: Liga a barra de status do tokenscope (gasto, contexto e limites de 5 horas e semanal)
allowed-tools: Read, Edit, Write, Bash
---

!`TOKENSCOPE_NO_WIDGET=1 CLAUDE_PLUGIN_ROOT="${CLAUDE_PLUGIN_ROOT}" CLAUDE_PLUGIN_DATA="${CLAUDE_PLUGIN_DATA}" bash "${CLAUDE_PLUGIN_ROOT}/scripts/ensure.sh" >/dev/null 2>&1; test -x "${CLAUDE_PLUGIN_DATA}/tokenscope" && echo "TOKENSCOPE_OK"`

Se a linha acima não mostra TOKENSCOPE_OK, diga ao usuário que o tokenscope não pôde ser baixado e pare.

Configure a barra de status do Claude Code para mostrar o tokenscope. É por ela que o tokenscope recebe o uso dos limites de 5 horas e semanal do plano, então o widget e a aba Limites do painel dependem dela.

O comando da barra é este, exatamente:

```
"${CLAUDE_PLUGIN_DATA}/tokenscope" statusline
```

Passos:

1. Leia o arquivo de configuração do usuário do Claude Code (`~/.claude/settings.json`; no Windows, `%USERPROFILE%\.claude\settings.json`). Se não existir, crie com `{}`.
2. Se já houver uma chave `statusLine` cujo comando não é o do tokenscope, não descarte: guarde o comando atual para continuar aparecendo junto, rodando
   ```
   "${CLAUDE_PLUGIN_DATA}/tokenscope" chain '<comando atual>'
   ```
   com o comando atual entre aspas simples (se ele tiver aspas simples, escape para o shell). Diga ao usuário que a barra que ele já tinha continua aparecendo, na linha de cima.
3. Grave a chave `statusLine` preservando todo o resto do arquivo:
   ```json
   "statusLine": { "type": "command", "command": "<o comando do tokenscope acima, com as aspas escapadas no JSON>", "padding": 0, "refreshInterval": 30 }
   ```
4. Diga ao usuário, em português e em poucas frases, que a barra passa a mostrar o gasto de hoje, o da sessão, o contexto e os limites de 5 horas e semanal (os limites aparecem para assinantes Pro, Max e Ultra depois da primeira resposta da sessão), e que o widget e a aba Limites do painel passam a acompanhar esses limites. Para tirar, basta apagar a chave `statusLine`; se havia uma barra anterior, devolva o comando dela para a chave.
