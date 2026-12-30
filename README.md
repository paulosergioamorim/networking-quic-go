# networking-quic-go

Um mini Spotify em Go sobre **HTTP/3 (QUIC)**. Cada usuário envia músicas para um
catálogo global, monta playlists privadas e as ouve no navegador.

É a reescrita de
[networking_audio_streaming](https://github.com/paulosergioamorim/networking_audio_streaming),
feito em C com TCP, epoll e um protocolo binário próprio. O objetivo é estudar o QUIC na
prática: transporte sobre UDP, TLS 1.3 obrigatório, descoberta via `Alt-Svc` e métricas
de conexão (RTT, perdas).

## Arquitetura

```
 navegador ──HTTP/2 (TCP)──┐   1ª requisição: a resposta traz Alt-Svc: h3=":8443"
           ──HTTP/3 (UDP)──┤   seguintes: QUIC na mesma porta
                           ▼
                  ┌──────────────────┐
                  │  cmd/server      │  um binário só
                  │  server.Serve    │  HTTP/3 em UDP + HTTP/1.1/2 em TCP
                  │  server.New      │  rotas (net/http ServeMux)
                  └────────┬─────────┘
                           │  blob I/O incremental
                  ┌────────▼─────────┐
                  │  music.db        │  um arquivo SQLite: metadados e os próprios MP3
                  └──────────────────┘
```

- **Um binário, um arquivo.** O servidor serve a interface e o áudio. Músicas e
  metadados ficam num único arquivo SQLite.
- **HTTP/3 com fallback TCP.** Navegadores só falam QUIC via HTTP/3 e só descobrem o
  endpoint pelo header `Alt-Svc` de uma resposta TCP. Por isso o servidor escuta nos dois
  transportes, na mesma porta.
- **Streaming com `Range`.** O `<audio>` pede trechos (`Range: bytes=N-`), e o
  `http.ServeContent` responde `206` lendo o blob do SQLite como um `io.ReadSeeker`. Assim
  o seek não exige baixar o arquivo inteiro.
- **MP3 sem decodificar.** O pacote `internal/mp3` percorre os cabeçalhos dos frames para
  validar o arquivo e calcular a duração.
- **Deduplicação por conteúdo.** O SHA-256 do áudio é `UNIQUE`: importar de novo a mesma
  música devolve a que já existe.

### Pacotes

| Pacote | Papel |
|---|---|
| `cmd/server` | Linha de comando: `server` (serve), `server import <dir>` e `server admin` |
| `internal/server` | Montagem das rotas, estáticos e `Serve` (HTTP/3 + TCP com `Alt-Svc`) |
| `internal/admin` | Estatísticas de todas as conexões e edição do catálogo, só para admins (`domain.go`, `http.go`, `service.go`) |
| `internal/player` | Áudio e a escolha da próxima música (`http.go`, `service.go`) |
| `internal/accounts` | Cadastro, login, sessões e papel de admin; mesmos arquivos de `connections` |
| `internal/connections` | Conexões QUIC ativas, `/stats` e histórico de amostras (`domain.go`, `http.go`, `service.go`, `persistence.go`) |
| `internal/playlists` | Playlists privadas e a ordem das faixas; mesmos arquivos de `connections` |
| `internal/songs` | Catálogo: listagem, áudio, cota, deduplicação e remoção; mesmos arquivos de `connections` |
| `internal/web` | Templates comuns, renderização, sidebar, usuário da requisição e resposta aos erros dos handlers |
| `internal/apperr` | Erros comuns às funcionalidades (`ErrNotFound`) |
| `internal/database` | SQLite: abertura, schema, transações e acesso de baixo nível para blob I/O |
| `internal/store` | Resto da divisão anterior: abre o banco e o empresta às funcionalidades |
| `internal/uploads` | Envio pela web e importação de diretório: tags ID3, duração e limites (`domain.go`, `http.go`, `service.go`) |
| `internal/mp3` | Leitura de frames MP3: validação e duração (layout do formato em `doc.go`) |

## Tecnologias

| Tecnologia | Uso |
|---|---|
| Go (biblioteca padrão: `net/http`, `html/template`, `embed`, `log/slog`) | Servidor, rotas, templates |
| [quic-go](https://github.com/quic-go/quic-go) (`http3`) | QUIC e HTTP/3 |
| [ncruces/go-sqlite3](https://github.com/ncruces/go-sqlite3) | SQLite sem cgo, com blob I/O incremental |
| [dhowden/tag](https://github.com/dhowden/tag) | Leitura de tags ID3 (título, artista) |
| [htmx](https://htmx.org) 2.0.11 (embutido no binário) | Interface web sem framework JS: o player é trocado por fragmentos HTML |
| [mkcert](https://github.com/FiloSottile/mkcert) | Certificado local confiável (exigido pelo QUIC no navegador) |

## Executar localmente

### Requisitos

- Go **1.27** ou mais recente
- `mkcert`, para gerar um certificado que o navegador aceite. O QUIC recusa certificados
  autoassinados, mesmo em `localhost`.

### 1. Certificado

```sh
# Arch: sudo pacman -S mkcert nss   (nss: para o Firefox confiar no certificado)
mkcert -install
mkcert -cert-file cert.pem -key-file key.pem localhost 127.0.0.1 ::1
```

Os arquivos `cert.pem` e `key.pem` ficam na raiz do projeto, onde o servidor os procura
por padrão. O `.gitignore` já os exclui.

> **Navegador em Flatpak ou Snap** (Zen, Firefox Snap etc.): o `mkcert -install` só
> registra a CA no sistema e nos perfis em `~/.mozilla/firefox`. Com o navegador fechado,
> importe-a no perfil dele:
>
> ```sh
> certutil -A -d "sql:<diretório do perfil>" -t "C,," -n "mkcert development CA" \
>   -i "$(mkcert -CAROOT)/rootCA.pem"
> ```
>
> No Zen em Flatpak, o perfil fica em `~/.var/app/app.zen_browser.zen/.zen/<perfil>`.
> Sem isso, o navegador até abre a página por HTTP/2 se você aceitar o aviso de
> segurança, mas nunca usa HTTP/3: o QUIC não aceita exceções de certificado.

> **Firefox:** mesmo confiando no certificado, ele não usa HTTP/3 quando a autoridade foi
> instalada localmente, como a do `mkcert`. Em `about:config`, mude
> `network.http.http3.disable_when_third_party_roots_found` para `false` e reinicie o
> navegador. A mudança vale para qualquer autoridade instalada no perfil; se preferir,
> use um perfil só para desenvolvimento.

### 2. Importar músicas

```sh
go run ./cmd/server import ~/Music
```

O comando cadastra cada `.mp3` do diretório, sem entrar em subpastas:

- título e artista vêm das tags ID3; sem tag, o título vira o nome do arquivo;
- a duração é calculada a partir dos frames;
- arquivos que não são MP3 são pulados com um aviso;
- músicas já cadastradas aparecem como `existing` no resumo.

```
INFO import done added=12 existing=0 skipped=1
```

### 3. Servidor

```sh
go run ./cmd/server
```

| Flag | Padrão | Descrição |
|---|---|---|
| `-addr` | `:8443` | Endereço TCP e UDP |
| `-db` | `music.db` | Arquivo SQLite (também aceito por `import`) |
| `-cert` | `cert.pem` | Certificado TLS |
| `-key` | `key.pem` | Chave privada TLS |
| `-keylog` | (desligado) | Grava os segredos TLS neste arquivo, para o Wireshark decifrar o tráfego. **Só em desenvolvimento**: com o arquivo, qualquer um decifra as conexões |
| `-metrics-interval` | (desligado) | Grava as métricas de cada conexão QUIC com usuário logado neste intervalo (ex.: `10s`), na tabela `conn_samples` |
| `-metrics-retention` | `24h` | Com a amostragem ligada, apaga as amostras mais antigas que isto (`0`: guarda todas) |
| `-max-upload` | `20971520` (20 MiB) | Maior upload aceito, em bytes. Conta o corpo inteiro da requisição |
| `-quota` | `524288000` (500 MiB) | Bytes de áudio que cada usuário pode enviar. `server import` não conta |

Ctrl-C encerra o servidor de forma limpa.

### Administradores

Só a linha de comando concede o papel de admin, a um usuário já cadastrado:

```sh
go run ./cmd/server admin grant <usuario>
go run ./cmd/server admin revoke <usuario>
```

Para usar outro banco, passe `-db arquivo.db` antes de `grant` ou `revoke`.

### Inspecionar o tráfego QUIC no Wireshark

O QUIC cifra até os cabeçalhos dos pacotes. Para enxergar os frames, grave as chaves e
indique o arquivo ao Wireshark, em Preferências → Protocols → TLS → "(Pre)-Master-Secret
log filename":

```sh
go run ./cmd/server -keylog /tmp/keys.log
# em outro terminal:
tshark -i lo -f "udp port 8443" -w /tmp/quic.pcapng
tshark -r /tmp/quic.pcapng -o tls.keylog_file:/tmp/keys.log -O http3 -Y http3
```

### Rastrear conexões com qlog

Com `QLOGDIR` definido, o quic-go grava um arquivo por conexão (`<id>_server.sqlog`) com
os eventos internos do QUIC: pacotes enviados, recebidos e perdidos, estimativas de RTT,
janela de congestionamento e frames HTTP/3.

```sh
QLOGDIR=/tmp/qlog go run ./cmd/server
```

Abra o arquivo no [qvis](https://qvis.quictools.info) para ver o diagrama de sequência,
o gráfico de congestionamento e a multiplexação dos streams.

### 4. Cliente web

- **Catálogo:** <https://localhost:8443/>
- **Tocar:** o botão ▶ de cada música pede `/player?song={id}` e o htmx troca o `<audio>` do
  rodapé, que fica fora da região trocada pela navegação. O áudio vem de
  `/songs/{id}/audio`, com seek por requisições `Range`.

Para confirmar que o navegador está em **HTTP/3**, abra o DevTools, vá na aba Network e
ative a coluna **Protocol**. A primeira requisição sai como `h2` (é nela que chega o
`Alt-Svc`) e, depois de recarregar, as seguintes saem como `h3`. Se continuar em `h2`,
verifique se o certificado é do `mkcert`.

Pelo terminal, um `curl` com suporte a HTTP/3 também serve:

```sh
curl --http3-only -s -o /dev/null -w '%{http_version}\n' https://localhost:8443/
```

## Desenvolvimento

O projeto segue TDD (red → green → refactor), com um commit por comportamento. As regras
estão em [`AGENTS.md`](AGENTS.md).

```sh
gofmt -l .        # deve sair vazio
go vet ./...
go test ./...     # SQLite real em diretório temporário; HTTP/3 testado em loopback
```

Os testes de navegador ficam fora dessa suíte, mas o CI os roda num job próprio. Na primeira vez, instale o Chromium do
Playwright, sabendo que a instalação remove de `~/.cache/ms-playwright` as versões que
nenhum projeto registrado usa:

```sh
go run github.com/mxschmitt/playwright-go/cmd/playwright@v0.6401.0 install chromium
go test -tags e2e ./e2e
```

### Teste de estresse

Roda o [k6](https://k6.io) em Docker contra um servidor já no ar, com um usuário
cadastrado e ao menos uma música. A taxa de requisições sobe até 2000 por segundo, e o
teste aborta se o p95 passar de 1 s ou os erros passarem de 5%.

```sh
export BENCH_USER=ana BENCH_PASSWORD='...'
make stress                   # catálogo
make stress TARGET=audio      # trechos de 256 KiB do áudio
make stress K6_ARGS='--vus 1 --iterations 5'   # só confere se o script roda
```

`BASE` muda o endereço (padrão `https://localhost:8443`) e `SONG`, o id da música. O k6
fala HTTP/2, não HTTP/3, então o teste mede a aplicação, não o QUIC.

> O schema não tem migrações. Se um `.db` antigo der incompatibilidade com o schema atual,
adotar manualmente uma estratégia de migração.
