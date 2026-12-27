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
- [x] `server import` grava `duration_ms` e `Songs` a devolve
- [x] Reimportar o mesmo arquivo não duplica a música (`sha256 UNIQUE`)
- [x] Arquivo que não é MP3 é ignorado pelo import, com aviso
- [x] `GET /` lista as músicas do catálogo (título, artista, duração)
- [x] Clicar numa música toca no `<audio>`, que fica fora da região trocada pelo htmx
- [x] htmx servido embutido pelo binário (`embed`), sem CDN
- [x] Flag `-keylog <arquivo>` grava os segredos TLS (`tls.Config.KeyLogWriter`)
- [x] Com `QLOGDIR` definido, cada conexão QUIC gera um arquivo qlog

## v0.2 — contas e playlists

Decisões da fase: catálogo, player e áudio exigem login (sem sessão → `303 /login`);
`golang.org/x/crypto` vira dependência direta; tabelas novas no mesmo
`CREATE TABLE IF NOT EXISTS`, sem migrações; CSRF coberto por `SameSite=Lax` e
mutações só por POST/PUT/DELETE; pacote `internal/auth` (hash, rate limit,
semáforo), sessões no `store`.

### Tracer bullet

- [x] `POST /register` → `POST /login` (cookie) → `GET /` sobre HTTP/3 lista o catálogo; sem cookie → `303 /login`

### auth

- [x] `Hash`/`Verify` argon2id: senha certa passa, errada falha, formato PHC esperado
- [x] `NeedsRehash` quando os parâmetros salvos estão abaixo dos atuais
- [x] Hash malformado → erro, não panic
- [x] Semáforo: no máximo N hashes simultâneos
- [x] Rate limit por chave (IP, usuário): estoura → negado; passada a janela, liberado
- [x] `Limiter` esquece as chaves com o bucket já cheio (o mapa não cresce sem limite)

### store

- [x] `CreateUser` com username duplicado → `ErrUsernameTaken`
- [x] Sessão: criar, achar o usuário pelo token, expirada → `ErrNotFound`, apagar no logout
- [x] `SetAdmin(username, bool)`; usuário inexistente → `ErrNotFound`

### HTTP

- [x] Cadastro com sucesso loga e redireciona; username repetido ou senha curta (< 15 caracteres) → erro no formulário
- [x] Login errado → mesma mensagem para usuário inexistente e senha errada
- [x] Login refaz o hash quando os parâmetros mudaram
- [x] Cookie `HttpOnly`, `Secure`, `SameSite=Lax`; logout invalida a sessão
- [x] `/login` e `/register` acima do limite → `429` (10/min por IP, 5/min por usuário)
- [x] `/admin/*`: não-admin → `404`, admin → `200` (rota mínima, só o middleware)

### CLI

- [x] `server admin grant|revoke <username>` altera `is_admin`; usuário inexistente → erro e saída ≠ 0

### Playlists

- [x] Criar e listar: cada usuário vê só as próprias playlists
- [x] Renomear só as próprias playlists
- [x] Apagar a playlist apaga suas faixas
- [x] Página `/playlists`: criar uma playlist e ver as próprias
- [x] Criar playlist sem nome → erro no formulário
- [x] `GET /playlists/{id}` mostra as faixas; playlist de outro usuário → `404` (não vaza que existe)
- [x] Adicionar uma música do catálogo à playlist
- [x] Remover uma faixa
- [x] Mover uma faixa (rota)
- [x] Arrastar uma faixa na página da playlist (SortableJS)
- [x] Renomear a playlist
- [x] Apagar a playlist
- [x] Adicionar música vai para o fim (só na própria playlist)
- [x] Remover música fecha o buraco nas posições
- [x] Reordenar (mover da posição i para j) mantém as posições contíguas
- [x] `DeleteSong` tira a música do catálogo e das playlists, sem deixar buracos

### Observabilidade

- [x] Cada requisição, por HTTP/3 ou TCP, gera uma linha de log (método, caminho, protocolo, status, duração, origem)

### Admin

- [x] `PATCH /admin/songs/{id}`: só o admin altera título e artista
- [x] O admin edita título e artista direto no catálogo

### Reprodução em sequência

- [x] Tocar a playlist a partir da faixa k: o player traz a próxima faixa no `hx-get` do `ended`
- [x] `ended` na última faixa para (sem loop)
- [x] No catálogo, `ended` toca a música seguinte da lista e, depois da última, volta à primeira
- [x] Botão de próxima faixa ao lado do tocar, desligado na última da playlist
- [x] Navegar entre páginas não troca o player
- [x] Player próprio: tocar/pausar, posição e volume, que se mantém de uma faixa para outra
- [x] Sessão expirada numa requisição do htmx leva à tela de login (`HX-Redirect`)

## v0.3 — métricas

### Tracer bullet

- [x] `GET /stats` sobre HTTP/3 mostra o RTT da própria conexão (`ConnContext` → `ConnectionStats()`)

### /stats

- [x] Por TCP, a página avisa que a conexão caiu no fallback
- [x] Mostra RTT mínimo, suavizado, último e desvio; bytes e pacotes enviados, recebidos e perdidos
- [x] O painel se atualiza sozinho (`hx-trigger="every 2s"`)
- [x] Link para `/stats` na barra lateral

### /admin/stats

- [x] Lista as conexões ativas de todos os usuários; não-admin → `404`
- [x] Conexão encerrada sai da lista

### conn_samples

- [x] `store` grava uma amostra e a devolve no histórico
- [x] Amostras além da retenção são apagadas
- [x] `-metrics-interval` amostra as conexões ativas; desligado por padrão
- [x] `/admin/stats` mostra o histórico

## v0.4 — upload

Decisões da fase: `songs.uploaded_by` sem código de migração (o banco existente foi
migrado à mão); limites padrão de 20 MiB por arquivo (`-max-upload`) e 500 MiB por
usuário (`-quota`).

### Tracer bullet

- [x] `POST /songs` (multipart, logado) sobre HTTP/3 grava o MP3; ele aparece em `GET /` e toca

### Validação (`internal/upload`)

- [x] Conteúdo que não é MP3 → `422`, nada gravado
- [x] Corpo acima do limite por arquivo → `413`
- [x] Requisição sem o arquivo → erro no formulário
- [x] O arquivo temporário é apagado, com sucesso ou com erro

### Metadados

- [x] Título e artista: campos do formulário > tags ID3 > nome do arquivo
- [x] A leitura de metadados é a mesma no `import` e no upload

### Deduplicação e cota

- [x] Reenviar um áudio existente devolve a música existente, sem duplicar
- [x] `songs.uploaded_by` registra quem enviou; o `import` deixa `NULL`
- [x] Cota por usuário estourada → `413`, nada gravado
- [x] Duplicata não conta na cota, mesmo com ela cheia
- [x] Dois envios simultâneos não furam a cota (checagem dentro da transação)

### Interface e CLI

- [x] Formulário no catálogo; a resposta htmx acrescenta a linha sem interromper o player
- [x] O erro do upload aparece no formulário
- [x] Um envio que falhou permite corrigir título e artista antes de tentar de novo
- [x] Flags `-max-upload` e `-quota`
- [x] e2e: enviar um arquivo com uma música tocando não a interrompe
