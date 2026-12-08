# tokenscope

Painel local do consumo de tokens do Claude Code: quanto, onde, quando e com o quê.

O Claude Code já grava cada resposta do modelo em
`~/.claude/projects/<pasta>/<sessão>.jsonl`, com os tokens de entrada, saída, escrita e
leitura de cache, o modelo, a pasta, a branch, se foi subagente e as ferramentas chamadas.
O tokenscope lê esses arquivos de forma incremental, guarda num SQLite e serve um painel
em `http://127.0.0.1:7777`. Nada sai da máquina.

## O que o painel mostra

- custo estimado por dia, dividido entre leitura de cache, escrita de cache, entrada e saída;
- projetos, modelos, conversa principal x subagentes, onde rodou (CLI, app, VS Code, SDK);
- ferramentas e servidores MCP que mais despejam texto no contexto;
- skills mais chamadas;
- mapa de calor por dia da semana e hora;
- sessões mais caras, com o primeiro pedido e o pico de contexto.

O custo é calculado pelo preço de tabela da API. Em plano de assinatura ele mostra o
equivalente, não o que é cobrado.

## Instalação

Baixe o binário da sua plataforma na página de releases e rode:

```
tokenscope install
```

Isso copia o binário para uma pasta do usuário e registra o início automático:

| Sistema | Onde fica | Como inicia |
|---|---|---|
| Windows | `%LOCALAPPDATA%\Programs\tokenscope` | chave `Run` do usuário, em segundo plano |
| Linux | `~/.local/bin` | serviço `systemd --user` |
| macOS | `~/.local/bin` | `LaunchAgent` |

**Windows com WSL:** instale a versão de Windows. Ela lê os logs do Windows (app desktop) e
os de todas as distros WSL (`\\wsl.localhost\<distro>\home\*\.claude`) num painel só.

Para tirar: `tokenscope uninstall`. O banco fica em `%APPDATA%\tokenscope`
(Windows), `~/.config/tokenscope` (Linux) ou `~/Library/Application Support/tokenscope` (macOS).

## Comandos

```
tokenscope            lê os logs a cada minuto e serve o painel
tokenscope scan       lê os logs uma vez e sai
tokenscope roots      mostra as pastas encontradas
tokenscope open       abre o painel no navegador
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

Go 1.24 ou mais novo, sem CGO.
