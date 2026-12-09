---
description: Abre o painel do tokenscope no navegador
allowed-tools: Bash
---

!`TOKENSCOPE_NO_WIDGET=1 CLAUDE_PLUGIN_ROOT="${CLAUDE_PLUGIN_ROOT}" CLAUDE_PLUGIN_DATA="${CLAUDE_PLUGIN_DATA}" bash "${CLAUDE_PLUGIN_ROOT}/scripts/ensure.sh" >/dev/null 2>&1; "${CLAUDE_PLUGIN_DATA}/tokenscope" open && echo "PAINEL_ABERTO http://127.0.0.1:7777"`

Se a linha acima mostra PAINEL_ABERTO, diga ao usuário, numa frase, que o painel abriu no navegador em http://127.0.0.1:7777. Se mostra erro, explique o erro em português e sugira fechar e abrir o Claude Code para o plugin baixar o tokenscope de novo.
