# Escopo

Mini Spotify em Go: cada usuário envia músicas para um catálogo global, monta
playlists privadas e as ouve no navegador. Reescrita do projeto
[networking_audio_streaming](https://github.com/paulosergioamorim/networking_audio_streaming)
(C, TCP, epoll, protocolo binário próprio), agora sobre QUIC.

## Arquitetura

- **Um binário, um arquivo.** O servidor Go serve a interface e o áudio; usuários,
  sessões, playlists, métricas e os próprios MP3 vivem num único arquivo SQLite.
- **Transporte: HTTP/3 sobre QUIC** (`github.com/quic-go/quic-go/http3`). Navegadores
  só falam QUIC via HTTP/3, então o protocolo binário do projeto em C vira rotas HTTP.
  - Fallback TCP (HTTP/2) obrigatório: o navegador descobre o HTTP/3 pelo header
    `Alt-Svc` de uma resposta TCP. `http3.ListenAndServeTLS` escuta nos dois.
  - TLS confiável é obrigatório para QUIC no navegador (autoassinado é recusado).
    Em desenvolvimento: `mkcert`.
- **Cliente: web com htmx**, servido pelo próprio Go (`html/template` + `embed`,
  htmx embutido, sem CDN).
  - Arrastar faixas da playlist: **SortableJS** (MIT), embutido como o htmx.
- **Testes e2e:** `github.com/mxschmitt/playwright-go`, atrás da build tag `e2e`, para
  o comportamento que só existe no navegador.
- **Streaming: `<audio>` + Range requests.** `http.ServeContent` sobre um blob
  SQLite aberto como `io.ReadSeeker` trata `Range`, `206` e `If-Range`; seek sai de graça.
- **SQLite sem cgo: `github.com/ncruces/go-sqlite3`.** Escolhido pelo blob I/O
  incremental (ler e escrever blobs sem carregá-los inteiros na memória).
  `PRAGMA journal_mode=WAL`, `foreign_keys=ON`, `busy_timeout`.
- **Pacotes por funcionalidade.** Cada uma reúne suas rotas, regras, SQL e templates em
  `internal/<nome>` e só ela escreve nas próprias tabelas:

  | Pacote | Tabelas | Depende de |
  |---|---|---|
  | `connections` | `conn_samples` | — |
  | `accounts` | `users`, `sessions` | `connections` |
  | `songs` | `songs`, `song_data` | — |
  | `playlists` | `playlists`, `playlist_songs` | `songs` |
  | `uploads` | — | `songs` |
  | `player` | — | `songs`, `playlists` |
  | `admin` | — | `accounts`, `connections`, `songs` |

  - `internal/server` monta todas. O que `songs` precisa de `playlists` (tirar das
    playlists a música removida, listar as playlists no menu) chega por funções que ele
    passa, para não haver ciclo.
  - A única leitura de tabela alheia é o `JOIN` de `playlists` com `songs`.
  - O schema inteiro fica em `internal/database`.

## Modelo de dados (esboço)

```sql
users(id, username UNIQUE, password_hash, is_admin DEFAULT 0, created_at)
sessions(token PK, user_id, expires_at)
songs(id, title, artist, duration_ms, mime, size, sha256 UNIQUE, uploaded_by, created_at)
song_data(song_id PK, data BLOB)  -- separado para que listagens não toquem no áudio
playlists(id, user_id, name, created_at)
playlist_songs(playlist_id, position, song_id, PRIMARY KEY(playlist_id, position))
conn_samples(conn_id, user_id, ts, min_rtt_us, srtt_us, rttvar_us,
             bytes_sent, bytes_received, packets_sent, packets_lost, ...)
```

## Decisões

### Autenticação
- Senhas com **argon2id** (`golang.org/x/crypto/argon2`), salt de 16 bytes,
  hash de 32 bytes, formato PHC em `users.password_hash`:
  `$argon2id$v=19$m=19456,t=2,p=1$<salt>$<hash>`.
- Parâmetros mínimos OWASP (m=19 MiB, t=2, p=1); configuráveis. Rehash no login
  quando os parâmetros salvos estiverem abaixo dos atuais.
- Comparação com `subtle.ConstantTimeCompare`.
- Semáforo limita hashes simultâneos (cada um aloca `m` MiB); rate limit por IP e
  usuário em `/login` e `/register`.
- Senha com no mínimo 15 caracteres (code points), o mínimo do NIST SP 800-63B
  para senha como único fator. Sem regras de composição.
- Sessão por cookie (`HttpOnly`, `Secure`, `SameSite=Lax`).

### Admin
- `users.is_admin`, alterado somente pela linha de comando:
  `server admin grant|revoke <username>`. Não há promoção pela web.
- `/admin/*` protegido por middleware; não-admin recebe `404`.
- `PATCH /admin/songs/{id}` corrige título e artista; só os campos enviados mudam.

### Catálogo e upload
- Qualquer usuário logado envia músicas; o catálogo é global.
- Deduplicação por `sha256`: reenviar uma música existente devolve a existente e
  não conta na cota.
- Quem enviou uma música pode removê-la (`DELETE /songs/{id}`): ela sai do catálogo e
  de todas as playlists e libera a cota. Para os demais, `404`; músicas importadas
  pela linha de comando não têm dono.
- Fluxo de `POST /songs`:
  1. `http.MaxBytesReader` + `r.MultipartReader()`.
  2. `ReadForm(0)`: o arquivo vai para um temporário em `os.TempDir()` (`TMPDIR`) e os
     campos de texto ficam na memória, limitados a 10 MB → `413`.
  3. Validação pelo conteúdo: magic bytes (`ID3` ou frame sync), leitura dos frames
     MP3 para obter a duração (arquivo corrompido → `422`).
  4. Metadados: campos do formulário > tags ID3 (`github.com/dhowden/tag`) > nome do arquivo.
  5. Cota por usuário (`SUM(size) WHERE uploaded_by = ?`) → `413` se excedida.
  6. Numa transação: `INSERT songs`, `INSERT song_data ... zeroblob(size)`, cópia
     incremental do temporário para o blob.
  7. Resposta: fragmento htmx com a linha da música (ou o erro).
- Na página Envios, um envio que falhou mostra título e artista para corrigir antes de
  tentar de novo.
- Limites (tamanho por arquivo, cota por usuário) são flags do servidor.
- Pacotes: `internal/uploads` recebe e inspeciona; quem grava é `internal/songs`.

### Listagem
- Catálogo e faixas de playlist vêm de 50 em 50, com paginação por cursor (keyset).
- O catálogo ordena por título (padrão) ou por artista e título, sem diferenciar
  maiúsculas em ASCII; os índices `songs_by_title` e `songs_by_artist` atendem as duas.
- As faixas de playlist seguem a ordem manual; o cursor é a posição, coberta pela
  chave primária.

### Playlists
- Privadas: só o dono vê e edita.
- Reprodução em sequência, nas playlists e no catálogo: `hx-trigger="ended"` no `<audio>`
  busca a próxima faixa. A playlist para na última; o catálogo volta à primeira.
- O player fica fora da região trocada pelo htmx, para a música não parar ao navegar.

### Métricas de rede
- `http3.Server.ConnContext` guarda o `*quic.Conn` no contexto; handlers leem
  `(*quic.Conn).ConnectionStats()`: `MinRTT`, `LatestRTT`, `SmoothedRTT`,
  `MeanDeviation`, bytes e pacotes enviados, recebidos e perdidos.
- **`/stats`** (todo usuário): métricas ao vivo da própria conexão, painel htmx
  com `hx-trigger="every 2s"`. Se `r.Proto != "HTTP/3.0"`, indica fallback TCP.
- **`/admin/stats`** (admin): conexões ativas de todos e histórico de `conn_samples`.
  - Registro de conexões ativas: entra no `ConnContext`, sai em `conn.Context().Done()`.
  - Amostragem periódica para `conn_samples`, desligada por padrão (`-metrics-interval`).
    Só conexões com usuário logado. Os contadores são acumulados desde o início da conexão.
  - Retenção por tempo: `-metrics-retention`, padrão 24 h.
  - O histórico é uma tabela das amostras mais recentes, sem gráfico.
- **Depuração fora da interface**, disponível desde a v0.1:
  - qlog: `Tracer: qlog.DefaultConnectionTracer` + `QLOGDIR`, visualização no qvis.
  - Wireshark: flag `-keylog <arquivo>` liga `tls.Config.KeyLogWriter`. Só desenvolvimento.

## Fases

| Fase | Entrega |
|---|---|
| **v0.1 — tocar** | Servidor HTTP/3 + fallback TCP; `server import <dir>`; página do catálogo; `GET /songs/{id}/audio` via `ServeContent`; flags `-keylog` e suporte a `QLOGDIR` |
| **v0.2 — contas e playlists** | Cadastro e login (argon2id), sessões, `server admin grant/revoke`, CRUD de playlists privadas, reordenação, reprodução em sequência |
| **v0.3 — métricas** | `/stats`, `/admin/stats`, `conn_samples` com retenção |
| **v0.4 — upload** | Upload pela web, validação, deduplicação, cota por usuário |

## Fora do escopo

Transcodificação, bitrate adaptativo (HLS/DASH), playlists públicas ou
compartilhadas, métricas de reprodução no navegador, recomendações, moderação de
conteúdo, DRM, WebTransport, múltiplos servidores.
