# Política de privacidade da extensão Tokenscope

Última atualização: 8 de dezembro de 2026.

A extensão Tokenscope mostra no navegador o consumo do Claude Code calculado pelo
programa tokenscope, que roda na sua própria máquina.

## O que a extensão acessa

- **Apenas o endereço `http://127.0.0.1:7777`**, onde o serviço local do tokenscope
  responde. Esse endereço é o seu próprio computador: as requisições não saem da
  máquina.
- Os dados lidos são números de consumo já calculados pelo serviço local: custo
  estimado, tokens, limites de uso, nomes de projetos e de sessões do Claude Code.

## O que a extensão não faz

- Não coleta, não guarda em servidor e não envia dado nenhum para fora da sua máquina.
- Não lê páginas que você visita, histórico, abas, cookies ou formulários.
- Não usa análise de uso, rastreamento, anúncios nem serviços de terceiros.
- Não vende nem compartilha dados com ninguém.
- Não carrega código remoto: todo o código está dentro do pacote da extensão.

## Armazenamento

A extensão não grava dados próprios. Os números exibidos vêm do serviço local a cada
consulta e ficam só na memória enquanto o popup está aberto.

## Contato

Dúvidas ou problemas: abra uma issue em
https://github.com/raylison100/tokenscope/issues.
