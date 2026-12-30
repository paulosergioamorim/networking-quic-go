# AGENTS.md

Mini Spotify em Go sobre HTTP/3 (quic-go), cliente htmx e um único arquivo SQLite.
Arquitetura, decisões e fases: `SCOPE.md`. Leia antes de propor design ou começar uma fase.

## Ciclo de trabalho

Cada mudança é um ciclo TDD **red → green → refactor** sobre **um** comportamento:

1. **Red**: escreva o teste do comportamento e rode-o. Ele precisa falhar pelo motivo
   esperado (asserção, não erro de compilação acidental).
2. **Green**: o mínimo de código de produção que deixa o teste verde.
3. **Refactor**: limpe com a suíte verde.
4. **Verifique**: `gofmt -l .` vazio; `go vet ./...`, `go test ./...` e `vxlint ./...`.
5. **Valide**: mostre ao usuário o que mudou e a saída dos testes, e aguarde o aval
   antes do próximo ciclo.

Cada ciclo validado vira um commit pequeno, de um comportamento só, com mensagem que
diz qual comportamento passou a existir. Sem `Co-Authored-By` nem outra atribuição a IA.

Comece cada fase por uma **tracer bullet**: o caminho mais fino de ponta a ponta
(requisição HTTP/3 → handler → SQLite → resposta) funcionando, e só então engrosse.

## Testes

- Teste comportamento pela interface pública do pacote.
- SQLite real em `t.TempDir()`, nunca mock do banco.
- Handlers com `httptest`; o caminho HTTP/3 com um teste de integração sobre loopback.
- Tabelas de casos quando os casos diferem só nos dados.
- Cada arquivo de teste é `X_test.go`, par de um `X.go`; e2e e fixtures (`servertest`)
  ficam de fora.

## Código

- Enxuto: biblioteca padrão primeiro (`net/http` `ServeMux`, `html/template`,
  `log/slog`). Dependência nova só se listada em `SCOPE.md` ou aprovada pelo usuário.
- Interface só quando existe uma segunda implementação real ou um teste precisa dela.
- Erros embrulhados com contexto: `fmt.Errorf("open blob %d: %w", id, err)`.
- Identificadores e comentários em inglês; documentação em português.

## Pacotes

Cada funcionalidade é um pacote em `internal/`, com os arquivos de que precisar:

- `domain.go`: tipos e erros do domínio.
- `http.go`: `Routes`, que registra os handlers no mux, middlewares e dados dos
  templates. Só ele conhece HTTP.
- `service.go`: `Service`, com as regras. Um método do repositório sem regra é promovido
  por embedding, sem wrapper.
- `persistence.go`: SQL e conversão de linhas. Uma regra que precisa valer dentro da
  transação (cota, ordem das faixas) fica aqui.

Handlers são `web.HandlerFunc`: devolvem o erro que não sabem tratar. Quem depende de
quem e quem escreve em cada tabela: `SCOPE.md`.

## Templates

Formate os templates HTML à mão ao escrevê-los, sem formatador automático:

- Indente com tab, um nível por elemento aninhado; `<head>` e `<body>` ficam na margem.
- `{{if}}`, `{{range}}`, `{{with}}` e `{{else}}` ficam em linha própria quando envolvem
  elementos, e o conteúdo deles ganha um nível. Dentro de um texto ou atributo, ficam
  na mesma linha.
- Não altere o interior das ações do Go nem os marcadores de corte (`{{-` e `-}}`).
- Elementos inline vizinhos (`<span>`, `<button>`, `<input>` e seu rótulo) ficam na
  mesma linha quando a quebra criaria um espaço visível.

## Comentários

O código se explica por nomes e estrutura. Um comentário registra o que o código não
consegue dizer: o porquê de uma escolha, uma invariante, um gotcha, a RFC por trás de
um número. Se um comentário apenas reformula a linha abaixo, renomeie em vez de comentar.
