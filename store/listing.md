# Ficha da Chrome Web Store

Textos para colar no painel do desenvolvedor. Cada seção corresponde a um campo.

## Aba "Ficha da loja"

**Nome** (vem do manifest): Tokenscope

**Resumo** (vem do `description` do manifest, até 132 caracteres):

> Quanto o Claude Code gastou hoje e onde agir, a um clique. Lê os dados do tokenscope instalado na sua máquina.

**Categoria:** Ferramentas para desenvolvedores

**Idioma:** Português (Brasil)

**Descrição:**

```
Acompanhe o consumo do Claude Code sem sair do navegador.

O Tokenscope mostra quanto o Claude Code gastou hoje, nos últimos 7 e 30 dias, e
quais padrões de uso mais pesam, com o que fazer em cada um. Um clique abre o painel
completo e outro abre um widget flutuante com os limites do seu plano.

O que você vê
- Gasto do dia no ícone da extensão, atualizado a cada 2 minutos
- Hoje, 7 dias e 30 dias no popup
- Onde agir: sessões longas, contexto relido, cache reescrito e ferramentas que
  devolvem resultados grandes, ordenados pelo valor
- Widget flutuante com o limite de 5 horas, o limite semanal e a previsão de quando
  a janela vai estourar no ritmo atual
- Painel completo com custo por dia, horários de pico, projetos, sessões,
  ferramentas, modelos e o histórico dos limites

Tudo fica na sua máquina
A extensão só conversa com o serviço local do tokenscope (127.0.0.1). Nenhum dado
sai do computador, não há conta, rastreamento nem anúncio.

Requisito
A extensão lê os dados do programa tokenscope, gratuito e de código aberto. Instale
pelo plugin, dentro do Claude Code:

  /plugin install tokenscope --marketplace raylison100/tokenscope

Instruções completas: https://github.com/raylison100/tokenscope

Sobre os valores
O custo é estimado pelo preço de tabela da API. Em plano de assinatura ele mostra o
equivalente, não o que é cobrado. Os limites de 5 horas e semanal aparecem para
assinantes Pro e Max que usam o Claude Code no terminal.

O Tokenscope é um projeto independente, sem vínculo com a Anthropic.
```

**Imagens** (em `store/screenshots/` e `store/promo/`):

| Campo | Arquivo | Tamanho |
|---|---|---|
| Ícone da loja | `extension/icons/icon128.png` | 128x128 |
| Capturas de tela (até 5) | `store/screenshots/1-limites.png` a `5-visao-geral.png` | 1280x800 |
| Bloco promocional pequeno | `store/promo/promo-440x280.png` | 440x280 |
| Bloco promocional grande (opcional) | `store/promo/promo-1400x560.png` | 1400x560 |

**Site oficial:** https://github.com/raylison100/tokenscope

**URL de suporte:** https://github.com/raylison100/tokenscope/issues

## Aba "Privacidade"

**Finalidade única:**

```
Mostrar no navegador o consumo do Claude Code (gasto, limites de uso e onde agir)
calculado pelo serviço local tokenscope, que roda na própria máquina do usuário.
```

**Justificativa da permissão `alarms`:**

```
Atualiza a cada 2 minutos o valor gasto no dia que aparece no ícone da extensão,
consultando o serviço local do tokenscope.
```

**Justificativa da permissão de host `http://127.0.0.1:7777/*`:**

```
É o endereço do serviço tokenscope rodando na máquina do próprio usuário. A extensão
lê dali os números de consumo que exibe no popup, no ícone e no widget. Nenhum outro
site é acessado.
```

**Código remoto:** Não, não estou usando código remoto.

**Uso de dados:** não marcar nenhuma categoria. A extensão não coleta dados do
usuário; ela só lê números do serviço local, que ficam na máquina.

Marcar as três declarações:

- Não vendo nem transfiro dados de usuários a terceiros fora dos casos de uso aprovados.
- Não uso nem transfiro dados de usuários para fins não relacionados à finalidade única do item.
- Não uso nem transfiro dados de usuários para determinar a capacidade de crédito ou para fins de empréstimo.

**URL da política de privacidade:**
https://github.com/raylison100/tokenscope/blob/main/store/privacy.md

## Aba "Distribuição"

- Visibilidade: Pública
- Regiões: Todas
- Preço: Gratuito

## Observação para a revisão (campo de notas ao revisor, se houver)

```
A extensão depende do programa tokenscope rodando localmente em 127.0.0.1:7777.
Sem ele, o popup mostra como instalar. Para testar, instale o serviço com um comando:
Windows (PowerShell): irm https://github.com/raylison100/tokenscope/releases/latest/download/install.ps1 | iex
macOS e Linux: curl -fsSL https://github.com/raylison100/tokenscope/releases/latest/download/install.sh | sh
O painel abre em http://127.0.0.1:7777. Sem logs do Claude Code na máquina, os números aparecem zerados.
```
