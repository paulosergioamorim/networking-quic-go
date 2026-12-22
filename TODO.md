# Lista de testes

Lista de comportamentos a testar, no estilo do TDD do Kent Beck: cada item vira um
ciclo red → green → refactor. Risque o que passou, acrescente o que aparecer no
caminho e reordene à vontade. Fases e decisões: `SCOPE.md`.

## v0.1 — tocar

- [x] Tracer bullet: `GET /songs/{id}/audio` sobre HTTP/3 entrega os bytes do blob
- [x] `Range: bytes=4-7` → `206` com `Content-Range` e só o trecho pedido
- [x] Id inexistente ou não numérico → `404`
- [x] `AddSong` com menos bytes que `size` → erro, e a música não fica gravada
- [x] `Open` reabre um banco existente e encontra os dados de antes
- [x] `main`: servidor HTTP/3 com fallback TCP (HTTP/2); a resposta TCP anuncia h3 no `Alt-Svc`
- [x] `server import <dir>` cadastra cada MP3 do diretório (título e artista das tags ID3, senão do nome do arquivo)
- [x] `mp3.Duration`: CBR MPEG-1, tag ID3v2 no início, padding, MPEG-2 e 2.5
- [x] `mp3.Duration`: entrada que não é MP3 → `mp3.ErrNotMP3`
- [x] `mp3.Duration`: tag ID3v1 no fim do arquivo não é tomada por frame
- [x] `mp3.Duration`: último frame truncado não invalida o arquivo
- [ ] `server import` grava `duration_ms` e `Songs` a devolve
- [ ] Reimportar o mesmo arquivo não duplica a música (`sha256 UNIQUE`)
- [ ] Arquivo que não é MP3 é ignorado pelo import, com aviso
- [ ] `GET /` lista as músicas do catálogo (título, artista, duração)
- [ ] Clicar numa música toca no `<audio>`, que fica fora da região trocada pelo htmx
- [ ] htmx servido embutido pelo binário (`embed`), sem CDN
- [ ] Flag `-keylog <arquivo>` grava os segredos TLS (`tls.Config.KeyLogWriter`)
- [ ] Com `QLOGDIR` definido, cada conexão QUIC gera um arquivo qlog

## Próximas fases

As listas da v0.2 (contas e playlists), v0.3 (upload) e v0.4 (métricas) são
escritas ao começar cada fase, a partir do `SCOPE.md`.
