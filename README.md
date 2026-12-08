# tokenscope

Painel local do consumo de tokens do Claude Code: quanto, onde, quando e com o quê.

O Claude Code já grava cada resposta do modelo em
`~/.claude/projects/<pasta>/<sessão>.jsonl`, com os tokens de entrada, saída, escrita e
leitura de cache, o modelo, a pasta, a branch, se foi subagente e as ferramentas chamadas.
O tokenscope lê esses arquivos de forma incremental, guarda num SQLite e serve um painel
em `http://127.0.0.1:7777`. Nada sai da máquina.

## O que o painel mostra

O painel cabe numa tela, separado em abas:

- **Visão geral**: totais do período, mapa de calor de quando você mais gasta (dia da semana
  x hora) e o custo por dia, dividido entre leitura de cache, escrita de cache, entrada e saída;
- **Onde agir**: os pontos que mais pesam no período, cada um com o valor e o que fazer, e o
  custo pelo tamanho do contexto enviado em cada resposta;
- **Projetos e sessões**: custo por pasta (clique para filtrar) e as sessões mais caras; ao
  abrir uma sessão, as respostas mais caras, as ferramentas que mais encheram o contexto e o
  crescimento do contexto;
- **Ferramentas**: ferramentas, servidores MCP e skills pelo volume que devolveram ao contexto;
- **Modelos e agentes**: modelo, conversa principal x subagentes, esforço e onde o Claude rodou.

O painel se atualiza sozinho a cada 30 segundos. O ícone de sol e lua troca entre os temas
Drácula e Light.

O custo é calculado pelo preço de tabela da API. Em plano de assinatura ele mostra o
equivalente, não o que é cobrado.

## Instalação

Windows (PowerShell):

```powershell
irm https://github.com/raylison100/tokenscope/releases/latest/download/install.ps1 | iex
```

Linux e macOS:

```sh
curl -fsSL https://github.com/raylison100/tokenscope/releases/latest/download/install.sh | sh
```

Depois abra `http://localhost:7777`.

O script baixa o binário da sua plataforma e roda `tokenscope install`, que copia o binário
para uma pasta do usuário e registra o início automático. Também dá para baixar o binário
na página de releases e rodar `tokenscope install` à mão.

| Sistema | Onde fica | Como inicia |
|---|---|---|
| Windows | `%LOCALAPPDATA%\Programs\tokenscope` | chave `Run` do usuário, em segundo plano |
| Linux | `~/.local/bin` | serviço `systemd --user` |
| macOS | `~/.local/bin` | `LaunchAgent` |

**Windows com WSL:** instale a versão de Windows. Ela lê os logs do Windows (app desktop) e
os de todas as distros WSL (`\\wsl.localhost\<distro>\home\*\.claude`) num painel só.

Para tirar: `tokenscope uninstall`. O banco fica em `%APPDATA%\tokenscope`
(Windows), `~/.config/tokenscope` (Linux) ou `~/Library/Application Support/tokenscope` (macOS).

## Perguntar ao Claude (MCP)

O tokenscope também é um servidor MCP, para o próprio Claude Code analisar o seu consumo e
propor mudanças. Registre uma vez:

```
claude mcp add --scope user tokenscope -- tokenscope mcp
```

No Windows, use o caminho completo que o `tokenscope install` mostra no fim. Depois peça,
por exemplo: "use o tokenscope e me diga onde estou gastando mais e o que mudar".

Ferramentas expostas:

| Ferramenta | O que devolve |
|---|---|
| `where_to_act` | os pontos que mais pesam no período, com valor e ação sugerida |
| `top_spenders` | ranking por projeto, sessão, modelo, ferramenta, servidor MCP, skill, dia, hora e outros |
| `session_detail` | onde uma sessão gastou: respostas mais caras, ferramentas e crescimento do contexto |
| `usage_summary` | totais e divisão do custo no período |

Todas aceitam `days` (padrão 30; 0 para tudo), `project` e `source`. O servidor MCP lê o
mesmo banco do painel e relê os logs antes de responder.

## Comandos

```
tokenscope            lê os logs a cada minuto e serve o painel
tokenscope scan       lê os logs uma vez e sai
tokenscope roots      mostra as pastas encontradas
tokenscope open       abre o painel no navegador
tokenscope mcp        servidor MCP por stdio, para o Claude Code
```

Opções: `-addr` (padrão `127.0.0.1:7777`), `-interval`, `-data`, `-root rotulo=caminho`
(pasta extra, pode repetir).

## Preços

A tabela padrão está em `pricing.go`. Para corrigir ou acrescentar modelo sem recompilar,
crie `prices.json` na pasta de dados:

```json
{ "claude-opus-5-5": { "input": 4, "output": 20, "cache_read": 0.2 } }
```

Valores em dólar por milhão de tokens. Escrita de cache vale 1,25x a entrada (5 minutos) ou
2x (1 hora); leitura, 0,1x quando não informada. Ao reiniciar, todo o histórico é recalculado.

## Como os números são contados

- Uma resposta do modelo aparece em várias linhas do log (uma por bloco). A contagem
  usa o par `message.id` + `requestId`, então cada resposta entra uma vez.
- Tokens por ferramenta são estimados pelo tamanho do resultado (caracteres / 4); imagem
  conta como 1.500 tokens.
- A mesma pasta vista do Windows (`\\wsl.localhost\...`) e do WSL (`/home/...`) vira um
  projeto só.

## Compilar

```
go build -o tokenscope .
```

Go 1.26 ou mais novo, sem CGO.
