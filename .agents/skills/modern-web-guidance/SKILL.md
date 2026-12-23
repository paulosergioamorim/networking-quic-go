---
name: modern-web-guidance
description: Guias de boas práticas web para o cliente htmx deste projeto. Use antes de criar ou alterar templates HTML, CSS, JavaScript de navegador ou cabeçalhos de segurança das respostas. Não se aplica a Go sem efeito no navegador, SQLite ou QUIC.
---

# Modern Web Guidance (cópia local)

Leia o guia do assunto em `guides/` antes de escrever o código. Os guias são arquivos
locais: não rode `npx modern-web-guidance` nem busque guias pela rede.

| Ao mexer em | Leia |
|---|---|
| Qualquer elemento interativo, teclado, foco, ARIA | `guides/accessibility.md` |
| CSP, cookies, XSS, scripts externos | `guides/security.md` |
| Login, cadastro, upload, playlists | `guides/forms.md` |
| Validação de campo | `guides/validate-input-after-interaction.md` |
| Erro de formulário para leitor de tela | `guides/accessible-error-announcement.md` |
| Tabelas em tela estreita | `guides/responsive-table.md` |
| Consultas periódicas (estatísticas) | `guides/efficient-background-processing.md` |
| Lista longa de músicas | `guides/defer-rendering-heavy-content.md` |
| `app.css` | `guides/css.md` e `guides/css-layout.md` |

Os guias citam outros guias pelo nome. Os que não estão na tabela não foram copiados.

As regras de `AGENTS.md` prevalecem sobre os guias, em especial a de não adicionar
dependência (polyfill incluído) sem aprovação.

## Origem

Copiado do plugin `modern-web-guidance` 1.0.3 de
<https://github.com/GoogleChrome/modern-web-guidance>, sob Apache 2.0 (`LICENSE`).
Alterações: só estes guias, sem as chamadas à CLI (que enviava telemetria), e este
`SKILL.md` no lugar do original.
