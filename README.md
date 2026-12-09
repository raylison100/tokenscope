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
- **Limites**: uso da janela de 5 horas e do limite semanal do plano, a previsão de quando a
  janela estoura no ritmo atual, o que consumiu a janela atual (sessões, modelos e ferramentas,
  com o que fazer), quanto tempo cada janela levou para chegar a 100% e o custo do mês e por
  semana;
- **Onde agir**: os pontos que mais pesam no período, cada um com o valor e o que fazer, e o
  custo pelo tamanho do contexto enviado em cada resposta;
- **Projetos e sessões**: custo por pasta (clique para filtrar) e as sessões mais caras; ao
  abrir uma sessão, as respostas mais caras, as ferramentas que mais encheram o contexto e o
  crescimento do contexto;
- **Ferramentas**: ferramentas, servidores MCP e skills pelo volume que devolveram ao contexto. Clicar
  num item abre o detalhe: os comandos que o Bash e o PowerShell rodaram (git log, grep, docker
  compose...), as ferramentas de cada servidor MCP, as sessões e os projetos que mais usaram e as
  maiores chamadas;
- **Modelos e agentes**: modelo, conversa principal x subagentes, esforço e onde o Claude rodou.

O cabeçalho mostra a versão em uso. Quando sai uma versão nova, ela vira um botão "Atualizar" com o
que mudou, o botão "Atualizar agora" (instalação pelo plugin: atualiza o plugin, baixa a versão nova e
troca o serviço sem fechar o Claude Code) e os comandos para quem prefere o terminal; para isso o serviço consulta as versões publicadas no GitHub
no máximo uma vez por hora (desligue com a variável `TOKENSCOPE_NO_UPDATE_CHECK=1`).

O painel se atualiza sozinho a cada 30 segundos. O ícone de sol e lua troca entre os temas
Drácula e Light.

O custo é calculado pelo preço de tabela da API. Em plano de assinatura ele mostra o
equivalente, não o que é cobrado.

## Limites de 5 horas e semanal

O Claude Code entrega à barra de status o percentual usado da janela de 5 horas e do limite
semanal do plano, com o horário em que cada um reinicia. O tokenscope guarda essas leituras e
cruza com os logs para mostrar por que a janela está acabando. Para isso, ligue a barra do
tokenscope uma vez com `/tokenscope:statusline` (se você já tem uma barra própria, ela continua
aparecendo, na linha de cima).

Esses dados só existem para assinantes Pro, Max e Ultra e aparecem depois da primeira resposta
de cada sessão. Não há limite mensal nem limite por modelo nesses dados; o painel mostra o
custo do mês e por semana para comparar.

## Widget flutuante

Uma janela pequena com o limite de 5 horas, o semanal e o gasto de hoje, atualizada a cada
30 segundos. A engrenagem escolhe o que aparece (também a sessão atual e o contexto), o
alfinete deixa o widget por cima das outras janelas e um clique nos limites abre a análise no
painel.

Com o plugin, o widget abre sozinho ao iniciar o Claude Code e a cada mensagem, sempre que
estiver fechado; com a extensão do Chrome, ao abrir o navegador. Para parar com isso,
`/tokenscope:widget off` (e `/tokenscope:widget on` para voltar). O widget usa o
Chrome ou o Edge instalado.

## Instalação

### Em três passos

1. No Claude Code, instale o plugin:
   ```
   /plugin install tokenscope --marketplace raylison100/tokenscope
   ```
2. Feche e abra o Claude Code. O plugin baixa o tokenscope, sobe o serviço e abre o widget.
3. Ligue a barra de status, que é por onde chegam os limites de 5 horas e semanal:
   ```
   /tokenscope:statusline
   ```

Os limites chegam pelo Claude Code do **terminal**: o app desktop não roda a barra de status.
Como os limites são da conta, uma sessão no terminal já mostra o total, incluindo o que você
gastou no app. O gasto, as sessões e o resto do painel vêm dos logs e funcionam com qualquer
um dos dois.

Para atualizar, o Claude Code não baixa versões novas de plugin sozinho:

```
/plugin marketplace update tokenscope
/plugin update tokenscope@tokenscope
```

e feche e abra o Claude Code.

Há três jeitos de usar, detalhados abaixo. Os três leem os mesmos logs e o mesmo banco, então
dá para combinar.

### 1. Plugin do Claude Code (recomendado)

Dentro do Claude Code:

```
/plugin install tokenscope --marketplace raylison100/tokenscope
```

Em versões mais antigas do Claude Code, em dois passos:

```
/plugin marketplace add raylison100/tokenscope
/plugin install tokenscope@tokenscope
```

Na próxima sessão o plugin baixa o tokenscope da sua plataforma, inicia o serviço em segundo
plano, abre o widget e registra o MCP sozinho. Ele traz quatro comandos:

| Comando | O que faz |
|---|---|
| `/tokenscope:usage [dias]` | o Claude resume o gasto e diz os três pontos que mais pesam |
| `/tokenscope:dashboard` | abre o painel completo no navegador |
| `/tokenscope:statusline` | liga a barra de status: gasto de hoje e da sessão, contexto e limites de 5 horas e semanal |
| `/tokenscope:widget [on \| off]` | abre o widget, ou liga e desliga a abertura automática |

No Windows, o plugin usa o Git Bash que o Claude Code já usa.

### 2. Extensão do Chrome

Um ícone na barra do navegador com o gasto de hoje e, ao clicar, os totais de hoje, 7 e 30 dias
e os pontos que mais pesam, com botões para o widget e o painel completo. Ao abrir o Chrome,
ela abre o widget se ele estiver fechado. Ela lê o serviço local, então
precisa do plugin (opção 1) ou do serviço instalado (opção 3).

Enquanto ela não está na Chrome Web Store:

1. baixe `tokenscope-chrome.zip` na [página de releases](https://github.com/raylison100/tokenscope/releases/latest) e descompacte numa pasta;
2. abra `chrome://extensions` e ligue o **Modo do desenvolvedor**;
3. clique em **Carregar sem compactação** e escolha a pasta.

Funciona também no Edge, no Brave e nos outros navegadores baseados no Chromium.

### 3. Serviço instalado direto

Para quem não quer plugin, ou quer o serviço rodando mesmo sem o Claude Code aberto.

Windows (PowerShell):

```powershell
irm https://github.com/raylison100/tokenscope/releases/latest/download/install.ps1 | iex
```

Linux e macOS:

```sh
curl -fsSL https://github.com/raylison100/tokenscope/releases/latest/download/install.sh | sh
```

Depois abra `http://localhost:7777`. Para o widget, rode `tokenscope widget`. Para os limites
de 5 horas e semanal, ponha na chave `statusLine` do `~/.claude/settings.json` o comando
`tokenscope statusline` (no Windows, com o caminho completo que o instalador mostra):

```json
"statusLine": { "type": "command", "command": "tokenscope statusline", "padding": 0, "refreshInterval": 30 }
```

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
propor mudanças. Com o plugin, ele já vem registrado. Com o serviço instalado direto, registre
uma vez:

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
| `tool_detail` | uma ferramenta, comando do terminal, servidor MCP ou skill: comandos que rodou, sessões e projetos que mais usaram e maiores chamadas |
| `session_detail` | onde uma sessão gastou: respostas mais caras, ferramentas e crescimento do contexto |
| `usage_summary` | totais e divisão do custo no período |
| `limit_status` | limites de 5 horas e semanal, previsão de estouro, o que consumiu a janela e o histórico das janelas |

As quatro primeiras aceitam `days` (padrão 30; 0 para tudo), `project` e `source`. O servidor MCP lê o
mesmo banco do painel e relê os logs antes de responder.

## Comandos

```
tokenscope            lê os logs a cada minuto e serve o painel
tokenscope scan       lê os logs uma vez e sai
tokenscope roots      mostra as pastas encontradas
tokenscope open       abre o painel no navegador (inicia o serviço se preciso)
tokenscope start      inicia o serviço em segundo plano, se ainda não estiver rodando
tokenscope statusline linha para a barra de status do Claude Code
tokenscope chain      guarda a barra de status anterior para aparecer junto
tokenscope widget     abre o widget; widget on|off liga e desliga a abertura automática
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
