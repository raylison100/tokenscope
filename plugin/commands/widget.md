---
description: Abre o widget flutuante do tokenscope, ou liga e desliga a abertura automática
argument-hint: "[on | off]"
allowed-tools: Bash
---

!`TOKENSCOPE_NO_WIDGET=1 CLAUDE_PLUGIN_ROOT="${CLAUDE_PLUGIN_ROOT}" CLAUDE_PLUGIN_DATA="${CLAUDE_PLUGIN_DATA}" bash "${CLAUDE_PLUGIN_ROOT}/scripts/ensure.sh" >/dev/null 2>&1; "${CLAUDE_PLUGIN_DATA}/tokenscope" widget $ARGUMENTS && echo "WIDGET_OK"`

Se a linha acima mostra WIDGET_OK, responda ao usuário numa frase só, conforme o que foi pedido em "$ARGUMENTS":

- vazio: se a saída diz que o widget já está aberto, diga isso; senão, o widget abriu numa janela pequena; para deixá-lo por cima das outras janelas, clique no alfinete no canto do widget.
- off: o widget não abre mais sozinho; ele ainda abre com /tokenscope:widget.
- on: o widget volta a abrir sozinho ao iniciar o Claude Code e ao abrir o Chrome, sempre que estiver fechado.

Se mostra erro, explique o erro em português e sugira fechar e abrir o Claude Code para o plugin baixar o tokenscope de novo.
