# Pacote da Chrome Web Store

Tudo o que a ficha da extensão precisa, pronto para enviar.

| Arquivo | Para quê |
|---|---|
| `listing.md` | Textos de cada campo: descrição, categoria, finalidade única, justificativas das permissões e uso de dados |
| `privacy.md` | Política de privacidade (URL pública no GitHub) |
| `screenshots/` | Cinco capturas 1280x800 com dados de exemplo |
| `promo/` | Bloco promocional 440x280 e o grande 1400x560 |
| `demo/gerar.py` | Gera os logs e o histórico de limites de exemplo usados nas capturas |
| `shots/` | Molduras HTML que montam as capturas e os blocos promocionais |

## Como publicar

1. Criar a conta de desenvolvedor em https://chrome.google.com/webstore/devconsole
   (taxa única de US$ 5) e confirmar o e-mail de contato.
2. Baixar `tokenscope-chrome.zip` da release mais recente em
   https://github.com/raylison100/tokenscope/releases. O CI monta esse zip a partir
   de `extension/` a cada tag.
3. No painel, **Novo item** e enviar o zip.
4. Preencher as abas **Ficha da loja**, **Privacidade** e **Distribuição** com o que
   está em `listing.md`, e subir as imagens de `screenshots/` e `promo/`.
5. **Enviar para revisão.** A primeira revisão costuma levar de alguns dias a duas
   semanas.

## Nova versão

Subir a versão em `extension/manifest.json` (o CI exige que bata com a tag), criar a
tag, baixar o zip da release e enviar em **Pacote > Enviar novo pacote**.

## Refazer as capturas

1. Gerar os logs de exemplo, subir um serviço separado na porta 7799 e, com ele já
   no ar (o banco é criado na primeira leitura), gravar o histórico de limites:

   ```bash
   python3 store/demo/gerar.py /tmp/tsdemo
   go build -o /tmp/ts-demo .
   /tmp/ts-demo serve -addr 127.0.0.1:7799 -data /tmp/tsdemo/data -only-roots -root demo=/tmp/tsdemo/projects &
   python3 store/demo/gerar.py /tmp/tsdemo --limites
   ```

2. Abrir `shots/tela.html` no Chrome sem janela, 1280x800, com os parâmetros
   `t` (título), `s` (subtítulo), `img` ou `src` (tela do painel) e, se for o caso,
   `widget` ou `popup`. Usar `--force-dark-mode` e `--force-prefers-reduced-motion`.
3. Os blocos promocionais saem de `shots/promo.html?size=small` (880x560 com
   `--force-device-scale-factor=0.5`) e `?size=large` (1400x560).

Nenhuma imagem pode ter dado real: só os projetos e sessões inventados pelo `gerar.py`.
