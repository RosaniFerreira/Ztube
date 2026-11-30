<p align="center"><img src="assets/icon-256.png" width="96" alt="ZTube"></p>

<h1 align="center">ZTube</h1>

<p align="center">Baixe vídeos, áudios, lives e canais do YouTube, da Twitch e do Kick com poucos cliques.<br>Criado por <b>Rosani Ferreira</b>.</p>

---

## O que ele faz

- **Reconhece o link sozinho:** vídeo, live, playlist ou canal do YouTube; VOD, clipe, live ou canal da Twitch; VOD, clipe ou live do Kick.
- **Vídeo ou só áudio:** vídeo MP4 da qualidade máxima até 480p, ou áudio em MP3, WAV, M4A, FLAC e OPUS.
- **Recortar um trecho:** baixa só um pedaço do vídeo, com início e fim.
- **Fatiar em partes:** separa packs de efeitos e músicas em arquivos individuais, pelos capítulos, pela descrição, pelo comentário fixado, pelas pausas de silêncio ou por uma lista de tempos.
- **Lives:** no YouTube, grava desde o início ou a partir de um horário; lives que já acabaram são baixadas como vídeo.
- **Resumo antes de baixar:** miniatura, canal, formato, tempo e pasta.
- **Fila de downloads**, com pausar, continuar, cancelar e histórico.
- **Instala o que precisa sozinho:** a página Requisitos baixa e atualiza as ferramentas direto das páginas oficiais.
- **Se atualiza com um clique**, mostrando antes o que mudou.
- **Tema claro e escuro.**

> **Twitch e Kick estão em beta.** O Kick muda com frequência e pode parar de funcionar por alguns dias até o yt-dlp acompanhar.

## Como usar

1. Baixe o `ZTube.exe` na página de [versões](../../releases).
2. Abra o arquivo. Se aparecer "O Windows protegeu o computador", clique em **Mais informações** e depois em **Executar assim mesmo** (isso acontece com programas novos sem assinatura digital paga).
3. Na primeira vez, o ZTube abre a página **Requisitos**. Clique em **Instalar e atualizar tudo**.
4. Cole o link, escolha o formato, confira o resumo e clique em **Baixar**.

Funciona no Windows 10 e 11 (64 bits). A partir da versão 1.1.0, as atualizações chegam pelo próprio app.

## O que o ZTube não faz

**Ele não entra em contas.** Por isso, conteúdos que só abrem com login (vídeos privados, só para membros, com restrição de idade no YouTube, ou VODs só para inscritos na Twitch e no Kick) não podem ser baixados.

## Ferramentas usadas

O ZTube é uma interface para ferramentas de código aberto:

| Ferramenta | Para que serve | Licença |
|---|---|---|
| [yt-dlp](https://github.com/yt-dlp/yt-dlp) | Faz os downloads | Unlicense (domínio público) |
| [Deno](https://deno.com) | Ajuda o yt-dlp a ler as páginas do YouTube | MIT |
| [FFmpeg](https://ffmpeg.org) | Junta, converte, recorta e fatia os arquivos | LGPL/GPL |
| [WebView2](https://developer.microsoft.com/microsoft-edge/webview2/) | Desenha a interface (vem com o Windows) | Microsoft |

Essas ferramentas **não vêm dentro do ZTube**. Ele baixa cada uma das páginas oficiais, confere se o arquivo chegou intacto (SHA-256) e guarda tudo em `%LOCALAPPDATA%\ZTube\ferramentas`, sem mexer no resto do Windows. As versões novas do próprio ZTube também só vêm desta página e são conferidas antes de substituir o app.

## Privacidade

O ZTube não tem conta, não coleta dados e não envia nada para lugar nenhum. Ele só se conecta aos sites dos vídeos (YouTube, Twitch e Kick) e ao GitHub (para as ferramentas e as atualizações). Configurações e histórico ficam em `%LOCALAPPDATA%\ZTube`.

## Uso responsável

Os termos do YouTube, da Twitch e do Kick restringem baixar vídeos fora dos recursos oficiais. Use o ZTube só para conteúdo que você tem direito de baixar.

## Para desenvolvedores

Feito em Go com [go-webview2](https://github.com/jchv/go-webview2). A interface fica em `ui/index.html`.

```
go build -mod=vendor -trimpath -ldflags "-H windowsgui -s -w" -o ZTube.exe .
```

As dependências estão em `vendor/`, então a compilação não precisa de internet. Ao criar uma tag `v*` (por exemplo `v1.1.0`), o GitHub Actions gera o `ZTube.exe` e publica na página de versões. O número da tag precisa ser igual ao `appVersion` em `main.go`.
