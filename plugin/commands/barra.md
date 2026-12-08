---
description: Mostra o gasto de hoje e da sessão na barra de status do Claude Code
allowed-tools: Read, Edit, Write
---

Configure a barra de status do Claude Code para mostrar o gasto do tokenscope.

O comando da barra é este, exatamente:

```
"${CLAUDE_PLUGIN_DATA}/tokenscope" statusline
```

Passos:

1. Leia o arquivo de configuração do usuário do Claude Code (`~/.claude/settings.json`; no Windows, `%USERPROFILE%\.claude\settings.json`). Se não existir, crie com `{}`.
2. Se já houver uma chave `statusLine` com outro comando, mostre o comando atual ao usuário e pergunte se pode substituir. Não substitua sem um sim.
3. Grave a chave `statusLine` preservando todo o resto do arquivo:
   ```json
   "statusLine": { "type": "command", "command": "<o comando acima, com as aspas escapadas no JSON>", "padding": 0, "refreshInterval": 30 }
   ```
4. Diga ao usuário, em português, que a barra passa a mostrar o gasto de hoje, o da sessão e o uso do contexto, e que aparece na próxima resposta. Para tirar, basta apagar a chave `statusLine`.
